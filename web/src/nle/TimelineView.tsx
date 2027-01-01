import * as React from 'react';
import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react';
import type { PlayheadStore } from './preview/playhead.tsx';
import { useI18n } from '../ui/i18n';
import { createFilmstripSession, filmstripPicks, type FilmstripSession } from './filmstrip.ts';
import { isStill } from './timeline/render-clips.ts';
import type { GoClip, GoDocument, GoOverlay, GoTrack } from './types.ts';
import type { NleSelection } from './selection.ts';
import { selectedMovables, type MovableSelectionItem } from './selection.ts';
import { nearestSnap, snapGroupMove, snapInterval } from './snap.ts';
import {
  addTrackOp,
  duplicateClipOp,
  removeClipOp,
  removeOverlayOp,
  splitClipOp,
  clamp,
  clipLabel,
  clipSpeed,
  MIN_CLIP_SECONDS,
  moveClipOp,
  moveOverlayOp,
  moveTrackOp,
  overlayLabel,
  removeTrackOp,
  setTrackOp,
  trimClipOp,
  trimOverlayOp,
  type Op,
} from './ops.ts';

export interface TimelineViewProps {
  doc: GoDocument;
  playheadStore: PlayheadStore;
  selections: NleSelection[];
  onSelect: (selection: NleSelection | null, mode?: 'replace' | 'toggle') => void;
  onSeek: (time: number) => void;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
  disabled?: boolean;
  playing?: boolean;
  snap?: boolean;
  /** Resolves a clip src to the media URL the preview uses (asset: blob, /api/media, images). */
  urlOf?: (src: string) => string | null;
}

/** A clip's thumbnail: a picture cover for stills, or filmstrip frames over its source window. */
interface ClipThumb {
  cover: string | null;
  frames: string[];
}

const NO_THUMB: ClipThumb = { cover: null, frames: [] };

/** Sound files never yield a filmstrip frame; audio lanes are skipped by track kind as well. */
const AUDIO_SRC = /\.(mp3|wav|m4a|aac|ogg|oga|opus|flac|aiff?|wma)(?:[?#].*)?$/i;

function goDuration(doc: GoDocument): number {
  let end = 0;
  for (const track of doc.tracks ?? []) {
    for (const clip of track.clips ?? []) end = Math.max(end, (clip.at || 0) + (clip.for || 0));
    for (const ov of track.overlays ?? []) end = Math.max(end, (ov.at || 0) + (ov.for || 0));
  }
  return end;
}

function fmtClock(seconds: number): string {
  const value = Math.max(0, seconds);
  const mins = Math.floor(value / 60);
  const secs = Math.floor(value % 60);
  const frac = Math.floor((value - Math.floor(value)) * 10);
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}.${frac}`;
}

function kindLabel(kind: string): string {
  switch (kind) {
    case 'caption': return 'S';
    case 'text': return 'T';
    case 'graphics': return 'G';
    case 'audio': return 'A';
    default: return 'V';
  }
}

function trackDisplayLabel(track: GoTrack, tracks: GoTrack[]): string {
  const prefix = kindLabel(track.kind);
  const sameKind = tracks.filter((candidate) => candidate.kind === track.kind);
  const index = sameKind.indexOf(track) + 1;
  return `${prefix}${index > 0 ? index : 1}`;
}

function tickStep(pxPerSecond: number): number {
  const candidates = [0.1, 0.2, 0.5, 1, 2, 5, 10, 15, 30, 60, 120];
  for (const candidate of candidates) {
    if (candidate * pxPerSecond >= 46) return candidate;
  }
  return candidates[candidates.length - 1]!;
}

function useStoreValue<T>(store: { subscribe: (cb: () => void) => () => void; get: () => T }): T {
  return React.useSyncExternalStore(store.subscribe, store.get);
}

function PlayheadLine({
  store,
  pxPerSecond,
  onPointerDown,
}: {
  store: PlayheadStore;
  pxPerSecond: number;
  onPointerDown: (event: React.PointerEvent) => void;
}) {
  const time = useStoreValue(store);
  return (
    <div
      className="nle-playhead-hit"
      style={{ transform: `translate3d(calc(var(--nle-head-w) + ${time * pxPerSecond}px), 0, 0)` }}
      onPointerDown={onPointerDown}
      title="Drag playhead"
    >
      <div className="nle-playhead-head" />
      <div className="nle-playhead-bar" />
    </div>
  );
}

function PlayheadReadout({ store }: { store: PlayheadStore }) {
  const time = useStoreValue(store);
  return <span className="nle-timecode">{fmtClock(time)}</span>;
}

interface BlockDragState {
  mode: 'move' | 'head' | 'tail';
  delta: number;
  targetTrackId: string | null;
}

interface BlockCallbacks {
  pxPerSecond: number;
  selected: boolean;
  disabled: boolean;
  snapEnabled: boolean;
  snapTargetsFor: (excludeIds: string[]) => number[];
  onGuide: (guide: number | null) => void;
  onDropTarget: (trackId: string | null) => void;
  onSharedDrag: (activeId: string | null, delta: number | null) => void;
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
  onSelect: (toggle?: boolean) => void;
  onLocked?: (message: string) => void;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}

// Shared native pointer drag core: 3px threshold, Esc cancels, Alt suspends
// snapping, and the pointer may move vertically to a compatible track.
function beginBlockDrag(
  event: React.PointerEvent,
  mode: 'move' | 'head' | 'tail',
  callbacks: BlockCallbacks,
  options: {
    id: string;
    at: number;
    duration: number;
    minDelta: number;
    maxDelta: number;
    group: MovableSelectionItem[];
    onDelta: (delta: number, targetTrack: GoTrack | null, guide: number | null) => void;
    onDone: (delta: number, targetTrack: GoTrack | null) => void;
  },
) {
  event.stopPropagation();
  if (callbacks.disabled || event.button !== 0) return;
  event.preventDefault();
  const startX = event.clientX;
  const startY = event.clientY;
  let moved = false;
  let cancelled = false;
  let lastDelta = 0;
  let lastTrack: GoTrack | null = null;
  const threshold = 10 / Math.max(1, callbacks.pxPerSecond);
  const edgeSnap = 3 / Math.max(1, callbacks.pxPerSecond);

  const finish = () => {
    window.removeEventListener('keydown', onKey, true);
    window.removeEventListener('pointermove', onMove);
    window.removeEventListener('pointerup', onEnd);
    window.removeEventListener('pointercancel', onEnd);
    callbacks.onGuide(null);
    callbacks.onDropTarget(null);
  };

  const onKey = (keyEvent: KeyboardEvent) => {
    if (keyEvent.key !== 'Escape') return;
    keyEvent.preventDefault();
    keyEvent.stopPropagation();
    cancelled = true;
    finish();
    options.onDelta(0, null, null);
    callbacks.onSharedDrag(null, null);
    // Reset the block's local drag state by applying a zero delta.
    options.onDone(0, null);
  };

  const onMove = (ev: PointerEvent) => {
    if (cancelled) return;
    const dxPx = ev.clientX - startX;
    if (!moved && Math.abs(dxPx) < 3 && Math.abs(ev.clientY - startY) < 3) return;
    moved = true;
    let delta = dxPx / callbacks.pxPerSecond;
    let guide: number | null = null;
    const suspendSnap = ev.altKey || !callbacks.snapEnabled;
    if (mode === 'move' && options.group.length > 1) {
      const group = options.group;
      const minStart = Math.min(...group.map((member) => member.at));
      let nextDelta = Math.max(-minStart, delta);
      if (!suspendSnap) {
        const snapped = snapGroupMove(
          group.map((member) => ({ at: member.at, duration: member.duration })),
          nextDelta,
          callbacks.snapTargetsFor(group.map((member) => member.id)),
          threshold,
        );
        const clamped = Math.max(-minStart, snapped.delta);
        if (clamped !== snapped.delta) guide = null;
        else guide = snapped.guide;
        nextDelta = clamped;
      }
      delta = nextDelta;
      callbacks.onSharedDrag(options.id, delta);
    } else if (mode === 'move') {
      const rawStart = Math.max(0, options.at + delta);
      let nextStart = rawStart;
      if (!suspendSnap) {
        const snapped = snapInterval(rawStart, options.duration, callbacks.snapTargetsFor([options.id]), threshold);
        if (snapped.guide !== null) {
          nextStart = Math.max(0, snapped.start);
          guide = snapped.guide;
        }
      }
      delta = nextStart - options.at;
      if (nextStart === 0 && guide !== null && Math.abs(guide) > 1e-6) guide = null;
      delta = clamp(delta, -options.at, Number.POSITIVE_INFINITY);
    } else if (mode === 'head') {
      let nextAt = clamp(options.at + delta, options.at + options.minDelta, options.at + options.maxDelta);
      const caught = suspendSnap ? null : nearestSnap(nextAt, callbacks.snapTargetsFor([options.id]), threshold);
      if (caught !== null) {
        nextAt = clamp(caught, options.at + options.minDelta, options.at + options.maxDelta);
        guide = caught;
      }
      delta = nextAt - options.at;
    } else {
      let nextDuration = clamp(options.duration + delta, MIN_CLIP_SECONDS, Number.POSITIVE_INFINITY);
      let nextEnd = options.at + nextDuration;
      const caught = suspendSnap ? null : nearestSnap(nextEnd, callbacks.snapTargetsFor([options.id]), threshold);
      if (caught !== null) {
        nextEnd = Math.max(options.at + MIN_CLIP_SECONDS, caught);
        nextDuration = nextEnd - options.at;
        guide = caught;
      }
      delta = nextDuration - options.duration;
      if (nextEnd - options.at <= MIN_CLIP_SECONDS + 1e-6 && guide !== null && Math.abs(guide - options.at) < edgeSnap) guide = null;
    }
    lastDelta = delta;
    const dest = mode === 'move' && options.group.length === 1 ? callbacks.findDropTrack(ev.clientX, ev.clientY) : null;
    lastTrack = dest && dest.id !== undefined ? dest : null;
    callbacks.onGuide(guide);
    callbacks.onDropTarget(lastTrack?.id ?? null);
    options.onDelta(delta, lastTrack, guide);
  };

  const onEnd = () => {
    if (cancelled) return;
    finish();
    const changedTrack = lastTrack !== null;
    if (!moved || (Math.abs(lastDelta) < 0.002 && !changedTrack)) {
      callbacks.onSharedDrag(null, null);
      options.onDelta(0, null, null);
      options.onDone(0, null);
      return;
    }
    options.onDone(lastDelta, lastTrack);
  };

  window.addEventListener('keydown', onKey, true);
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', onEnd);
  window.addEventListener('pointercancel', onEnd);
}

function ClipBlock({
  clip,
  track,
  thumb,
  callbacks,
  findDropTrack,
  groupMembers,
  sharedDrag,
  onContextMenu,
}: {
  clip: GoClip;
  track: GoTrack;
  thumb: ClipThumb;
  callbacks: BlockCallbacks;
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
  groupMembers: MovableSelectionItem[];
  sharedDrag: { activeId: string; delta: number } | null;
  onContextMenu: (event: React.MouseEvent) => void;
}) {
  const { t } = useI18n();
  const [drag, setDrag] = useState<BlockDragState | null>(null);
  const locked = track.locked === true || callbacks.disabled || !clip.id;
  const id = clip.id ?? '';
  const originalAt = clip.at || 0;
  const originalFor = clip.for || 0;
  const speed = clipSpeed(clip);
  const inPoint = clip.in || 0;

  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    const toggle = event.metaKey || event.ctrlKey || event.shiftKey;
    if (toggle) {
      event.stopPropagation();
      event.preventDefault();
      callbacks.onSelect(true);
      return;
    }
    if (locked) {
      event.stopPropagation();
      if (!callbacks.selected) callbacks.onSelect(false);
      callbacks.onLocked?.(track.locked ? t('轨道已锁定（点轨道头 L 解锁）') : t('当前正在写入，稍后再试'));
      return;
    }
    if (!callbacks.selected) callbacks.onSelect(false);
    const group = mode === 'move' && callbacks.selected && groupMembers.length > 0
      ? groupMembers
      : [{ kind: 'clip' as const, id, at: originalAt, duration: originalFor, trackId: track.id ?? '' }];
    const minDelta = mode === 'head'
      ? -Math.min(originalAt, clip.freeze ? originalAt : inPoint / speed)
      : mode === 'tail'
        ? -(originalFor - MIN_CLIP_SECONDS)
        : -originalAt;
    const maxDelta = mode === 'head' ? originalFor - MIN_CLIP_SECONDS : Number.POSITIVE_INFINITY;
    beginBlockDrag(event, mode, { ...callbacks, findDropTrack }, {
      id,
      at: originalAt,
      duration: originalFor,
      minDelta,
      maxDelta,
      group,
      onDelta: (delta, targetTrack) => {
        setDrag({ mode, delta, targetTrackId: targetTrack?.id ?? null });
      },
      onDone: (delta, targetTrack) => {
        const changedTrack = targetTrack !== null && targetTrack.id !== track.id;
        if (Math.abs(delta) < 0.002 && !changedTrack) {
          setDrag(null);
          callbacks.onSharedDrag(null, null);
          return;
        }
        if (mode === 'move') {
          if (group.length > 1) {
            const ops: Op[] = [];
            for (const member of group) {
              const nextAt = Math.max(0, Math.round((member.at + delta) * 1000) / 1000);
              if (member.kind === 'clip') ops.push({ op: 'move_clip', id: member.id, at: nextAt });
              else ops.push({ op: 'update_overlay', id: member.id, at: nextAt });
            }
            if (ops.length > 0) {
              void callbacks.onApply(ops, 'move selection').then(() => {
                setDrag(null);
                callbacks.onSharedDrag(null, null);
              });
            } else {
              setDrag(null);
              callbacks.onSharedDrag(null, null);
            }
            return;
          }
          const nextAt = Math.max(0, originalAt + delta);
          const targetOp: Op | null = targetTrack && targetTrack.id && targetTrack.id !== track.id
            ? { op: 'move_clip', id, at: Math.round(nextAt * 1000) / 1000, trackId: targetTrack.id }
            : moveClipOp(clip, nextAt);
          if (targetOp) {
            void callbacks.onApply([targetOp], targetTrack && targetTrack.id && targetTrack.id !== track.id ? 'move clip to track' : 'move clip').then(() => {
              setDrag(null);
              callbacks.onSharedDrag(null, null);
            });
          } else {
            setDrag(null);
            callbacks.onSharedDrag(null, null);
          }
        } else {
          const op = trimClipOp(clip, mode === 'head' ? 'head' : 'tail', delta);
          if (op) {
            void callbacks.onApply([op], 'trim clip').then(() => setDrag(null));
          } else {
            setDrag(null);
          }
        }
      },
    });
  };

  let left = originalAt * callbacks.pxPerSecond;
  let width = Math.max(8, originalFor * callbacks.pxPerSecond);
  if (drag) {
    if (drag.mode === 'move') {
      left += drag.delta * callbacks.pxPerSecond;
    } else if (drag.mode === 'head') {
      const d = clamp(drag.delta, -(originalAt), originalFor - MIN_CLIP_SECONDS);
      left += d * callbacks.pxPerSecond;
      width = Math.max(8, width - d * callbacks.pxPerSecond);
    } else {
      width = Math.max(8, width + drag.delta * callbacks.pxPerSecond);
    }
  } else if (callbacks.selected && sharedDrag && sharedDrag.activeId !== id) {
    left += sharedDrag.delta * callbacks.pxPerSecond;
  }
  const liveStart = drag && drag.mode !== 'tail' ? Math.max(0, originalAt + drag.delta) : originalAt;
  const liveEnd = drag && drag.mode === 'tail'
    ? originalAt + originalFor + drag.delta
    : originalAt + originalFor;
  const liveLabel = drag && drag.mode === 'move'
    ? `${clipLabel(clip)} · ${fmtClock(liveStart)}`
    : drag
      ? `${clipLabel(clip)} · ${fmtClock(liveStart)}–${fmtClock(liveEnd)}`
      : clipLabel(clip);

  const hasThumb = thumb.cover !== null || thumb.frames.length > 0;

  return (
    <div
      className={`nle-block nle-clip ${isStill(clip.src || '') ? 'is-image' : 'is-video'} ${hasThumb ? 'has-thumb' : ''} ${callbacks.selected ? 'selected' : ''} ${locked ? 'locked' : ''} ${drag ? 'dragging' : ''}`}
      style={{ left, width }}
      title={`${clip.id ?? ''} · ${clip.src ?? ''}\nDrag to move · edges to trim · Ctrl/Cmd-click multi-select · Alt disables snap · Esc cancels`}
      data-clip-id={id}
      draggable={false}
      onDragStart={(event) => event.preventDefault()}
      onPointerDown={(event) => begin(event, 'move')}
      onContextMenu={(event) => { event.preventDefault(); event.stopPropagation(); onContextMenu(event); }}
      onClick={(event) => {
        event.stopPropagation();
      }}
    >
      {thumb.cover ? (
        <img className="nle-clip-cover" src={thumb.cover} alt="" draggable={false} />
      ) : thumb.frames.length > 0 ? (
        <div className="nle-clip-strip" aria-hidden="true">
          {thumb.frames.map((src, index) => (
            <img key={index} src={src} alt="" draggable={false} />
          ))}
        </div>
      ) : null}
      <span className="nle-block-label">{liveLabel}</span>
      <span className="nle-block-meta">{clip.id}</span>
      {!locked && (
        <>
          <span
            className="nle-trim-handle left"
            title="trim head"
            onPointerDown={(event) => begin(event, 'head')}
          />
          <span
            className="nle-trim-handle right"
            title="trim tail"
            onPointerDown={(event) => begin(event, 'tail')}
          />
        </>
      )}
    </div>
  );
}

function OverlayBlock({
  overlay,
  track,
  callbacks,
  findDropTrack,
  groupMembers,
  sharedDrag,
  onContextMenu,
}: {
  overlay: GoOverlay;
  track: GoTrack;
  callbacks: BlockCallbacks;
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
  groupMembers: MovableSelectionItem[];
  sharedDrag: { activeId: string; delta: number } | null;
  onContextMenu: (event: React.MouseEvent) => void;
}) {
  const { t } = useI18n();
  const [drag, setDrag] = useState<BlockDragState | null>(null);
  const locked = track.locked === true || callbacks.disabled || !overlay.id;
  const id = overlay.id ?? '';
  const originalAt = overlay.at || 0;
  const originalFor = overlay.for || 0;

  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    const toggle = event.metaKey || event.ctrlKey || event.shiftKey;
    if (toggle) {
      event.stopPropagation();
      event.preventDefault();
      callbacks.onSelect(true);
      return;
    }
    if (locked) {
      event.stopPropagation();
      if (!callbacks.selected) callbacks.onSelect(false);
      callbacks.onLocked?.(track.locked ? t('轨道已锁定（点轨道头 L 解锁）') : t('当前正在写入，稍后再试'));
      return;
    }
    if (!callbacks.selected) callbacks.onSelect(false);
    const group = mode === 'move' && callbacks.selected && groupMembers.length > 0
      ? groupMembers
      : [{ kind: 'overlay' as const, id, at: originalAt, duration: originalFor, trackId: track.id ?? '' }];
    const minDelta = mode === 'head' ? -originalAt : mode === 'tail' ? -(originalFor - MIN_CLIP_SECONDS) : -originalAt;
    const maxDelta = mode === 'head' ? originalFor - MIN_CLIP_SECONDS : Number.POSITIVE_INFINITY;
    beginBlockDrag(event, mode, { ...callbacks, findDropTrack }, {
      id,
      at: originalAt,
      duration: originalFor,
      minDelta,
      maxDelta,
      group,
      onDelta: (delta, targetTrack) => {
        setDrag({ mode, delta, targetTrackId: targetTrack?.id ?? null });
      },
      onDone: (delta, targetTrack) => {
        const changedTrack = targetTrack !== null && targetTrack.id !== track.id;
        if (Math.abs(delta) < 0.002 && !changedTrack) {
          setDrag(null);
          callbacks.onSharedDrag(null, null);
          return;
        }
        if (mode === 'move') {
          if (group.length > 1) {
            const ops: Op[] = [];
            for (const member of group) {
              const nextAt = Math.max(0, Math.round((member.at + delta) * 1000) / 1000);
              if (member.kind === 'clip') ops.push({ op: 'move_clip', id: member.id, at: nextAt });
              else ops.push({ op: 'update_overlay', id: member.id, at: nextAt });
            }
            if (ops.length > 0) {
              void callbacks.onApply(ops, 'move selection').then(() => {
                setDrag(null);
                callbacks.onSharedDrag(null, null);
              });
            } else {
              setDrag(null);
              callbacks.onSharedDrag(null, null);
            }
            return;
          }
          const nextAt = Math.max(0, originalAt + delta);
          if (targetTrack && targetTrack.id && targetTrack.id !== track.id) {
            const update: Op = { op: 'update_overlay', id, at: Math.round(nextAt * 1000) / 1000 };
            void callbacks.onApply(
              [{ op: 'move_overlay', id, trackId: targetTrack.id }, update],
              'move overlay to track',
            ).then(() => {
              setDrag(null);
              callbacks.onSharedDrag(null, null);
            });
          } else {
            const op = moveOverlayOp(overlay, nextAt);
            if (op) {
              void callbacks.onApply([op], 'move overlay').then(() => {
                setDrag(null);
                callbacks.onSharedDrag(null, null);
              });
            } else {
              setDrag(null);
              callbacks.onSharedDrag(null, null);
            }
          }
        } else {
          const op = trimOverlayOp(overlay, mode === 'head' ? 'head' : 'tail', delta);
          if (op) {
            void callbacks.onApply([op], 'trim overlay').then(() => setDrag(null));
          } else {
            setDrag(null);
          }
        }
      },
    });
  };

  let left = originalAt * callbacks.pxPerSecond;
  let width = Math.max(10, originalFor * callbacks.pxPerSecond);
  if (drag) {
    if (drag.mode === 'move') left += drag.delta * callbacks.pxPerSecond;
    else if (drag.mode === 'head') {
      const d = clamp(drag.delta, -originalAt, originalFor - MIN_CLIP_SECONDS);
      left += d * callbacks.pxPerSecond;
      width = Math.max(10, width - d * callbacks.pxPerSecond);
    } else {
      width = Math.max(10, width + drag.delta * callbacks.pxPerSecond);
    }
  } else if (callbacks.selected && sharedDrag && sharedDrag.activeId !== id) {
    left += sharedDrag.delta * callbacks.pxPerSecond;
  }
  const liveStart = drag && drag.mode !== 'tail' ? Math.max(0, originalAt + drag.delta) : originalAt;
  const liveEnd = originalAt + originalFor + (drag && drag.mode === 'tail' ? drag.delta : 0);
  const liveLabel = drag
    ? `${overlayLabel(overlay)} · ${fmtClock(liveStart)}${drag.mode === 'move' ? '' : '–' + fmtClock(liveEnd)}`
    : overlayLabel(overlay);

  return (
    <div
      className={`nle-block nle-overlay kind-${overlay.kind} ${callbacks.selected ? 'selected' : ''} ${locked ? 'locked' : ''} ${drag ? 'dragging' : ''}`}
      style={{ left, width }}
      title={`${overlay.id ?? ''} · ${overlay.kind}\nDrag to move · edges to trim · Ctrl/Cmd-click multi-select · Alt disables snap · Esc cancels`}
      data-overlay-id={id}
      draggable={false}
      onDragStart={(event) => event.preventDefault()}
      onPointerDown={(event) => begin(event, 'move')}
      onContextMenu={(event) => { event.preventDefault(); event.stopPropagation(); onContextMenu(event); }}
      onClick={(event) => {
        event.stopPropagation();
      }}
    >
      <span className="nle-block-label">
        {overlay.kind === 'shape' ? '◆ ' : overlay.kind === 'motion' ? '✦ ' : overlay.kind === 'media' ? '▣ ' : 'T '}
        {liveLabel}
      </span>
      <span className="nle-block-meta">{overlay.id}</span>
      {!locked && (
        <>
          <span className="nle-trim-handle left" onPointerDown={(event) => begin(event, 'head')} />
          <span className="nle-trim-handle right" onPointerDown={(event) => begin(event, 'tail')} />
        </>
      )}
    </div>
  );
}

function overlayExpectedTrackKind(kind: string): string {
  if (kind === 'caption') return 'caption';
  if (kind === 'text') return 'text';
  return 'graphics';
}

export function TimelineView({
  doc,
  playheadStore,
  selections,
  onSelect,
  onSeek,
  onApply,
  disabled,
  playing,
  snap = true,
  urlOf,
}: TimelineViewProps) {
  const { t } = useI18n();
  /**
   * Filmstrips belong to this editor mount (Craft's rule): closing the editor drops the frames,
   * blob URLs and cache with it, so reopening after a media file was overwritten extracts it again
   * instead of showing the old pictures for the life of the page. Created in the effect (and the
   * bump makes the clips ask again) so dev StrictMode's mount → cleanup → mount cycle ends with a
   * live session rather than a disposed one.
   */
  const stripSessionRef = useRef<FilmstripSession | null>(null);
  const [, bumpStrips] = useReducer((value: number) => value + 1, 0);
  useEffect(() => {
    const session = createFilmstripSession();
    stripSessionRef.current = session;
    const unsubscribe = session.subscribe(() => bumpStrips());
    bumpStrips();
    return () => {
      unsubscribe();
      session.dispose();
      if (stripSessionRef.current === session) stripSessionRef.current = null;
    };
  }, []);
  /** A clip's cover (stills) or the frames of its source window mapped onto the cached strip. */
  const clipThumb = useCallback((clip: GoClip, track: GoTrack): ClipThumb => {
    const src = (clip.src || '').trim();
    if (!src || !urlOf || track.kind === 'audio' || /^https?:/i.test(src)) return NO_THUMB;
    const url = urlOf(src);
    if (!url) return NO_THUMB;
    if (isStill(src)) return { cover: url, frames: [] };
    if (AUDIO_SRC.test(src)) return NO_THUMB;
    const session = stripSessionRef.current;
    if (!session) return NO_THUMB;
    // Keyed by the resolved URL: it names the timeline and the file, so two timelines cannot share
    // a strip and this mount's cache never outlives the editor.
    const strip = session.get(url, url);
    if (!strip) return NO_THUMB;
    const span = clip.freeze ? 0 : Math.max(0, (clip.for || 0) * clipSpeed(clip));
    const frames = filmstripPicks(strip, Math.max(0, clip.in || 0), span);
    return frames.length > 0 ? { cover: null, frames } : NO_THUMB;
  }, [urlOf]);
  const [pxPerSecond, setPxPerSecond] = useState(72);
  const [addKind, setAddKind] = useState('video');
  const [snapGuide, setSnapGuide] = useState<number | null>(null);
  const [dropTrackId, setDropTrackId] = useState<string | null>(null);
  const [sharedDrag, setSharedDrag] = useState<{ activeId: string; delta: number } | null>(null);
  const [contextMenu, setContextMenu] = useState<{ x: number; y: number; kind: 'clip' | 'overlay'; id: string; trackId: string } | null>(null);
  const [lockHint, setLockHint] = useState('');
  const [trackDrag, setTrackDrag] = useState<{ trackId: string; from: number; to: number } | null>(null);
  const hintTimerRef = useRef<number | null>(null);
  const rulerRef = useRef<HTMLDivElement>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const pxRef = useRef(pxPerSecond);
  pxRef.current = pxPerSecond;
  const tracks = doc.tracks ?? [];
  const movables = useMemo(() => selectedMovables(doc, selections), [doc, selections]);
  // The ruler reaches exactly the cut's own length (hidden tracks included; the preview there is
  // a black frame), the same span the exporter renders. Layout keeps its own minimum width.
  const total = goDuration(doc);
  const laneWidth = Math.max(360, total * pxPerSecond + 120);
  const step = tickStep(pxPerSecond);
  const ticks = useMemo(() => {
    const out: number[] = [];
    for (let t = 0; t <= total + 0.001; t += step) out.push(Math.round(t * 1000) / 1000);
    return out;
  }, [total, step]);

  const snapTargetsFor = useCallback((excludeIds: string[]) => {
    const excluded = new Set(excludeIds);
    const out: number[] = [0, playheadStore.get()];
    for (const track of doc.tracks ?? []) {
      for (const clip of track.clips ?? []) {
        if (clip.id && excluded.has(clip.id)) continue;
        const at = clip.at || 0;
        const end = at + (clip.for || 0);
        out.push(at, end);
      }
      for (const overlay of track.overlays ?? []) {
        if (overlay.id && excluded.has(overlay.id)) continue;
        const at = overlay.at || 0;
        const end = at + (overlay.for || 0);
        out.push(at, end);
      }
    }
    return out;
  }, [doc, playheadStore]);

  const trackFromPoint = useCallback((clientX: number, clientY: number): GoTrack | null => {
    const el = document.elementFromPoint(clientX, clientY) as HTMLElement | null;
    const row = el?.closest('.nle-tl-row') as HTMLElement | null;
    const id = row?.dataset.trackId;
    if (!id) return null;
    return (doc.tracks ?? []).find((track) => track.id === id) ?? null;
  }, [doc]);

  const findClipDropTrack = useCallback((clientX: number, clientY: number, source: GoTrack): GoTrack | null => {
    const dest = trackFromPoint(clientX, clientY);
    if (!dest || !dest.id || dest.id === source.id || dest.locked) return null;
    if (dest.kind === 'caption' || dest.kind === 'text' || dest.kind === 'graphics') return null;
    if (dest.kind !== source.kind) return null;
    return dest;
  }, [trackFromPoint]);

  const findOverlayDropTrack = useCallback((
    clientX: number,
    clientY: number,
    source: GoTrack,
    overlayKind: string,
  ): GoTrack | null => {
    const dest = trackFromPoint(clientX, clientY);
    if (!dest || !dest.id || dest.id === source.id || dest.locked) return null;
    if (dest.kind !== overlayExpectedTrackKind(overlayKind)) return null;
    return dest;
  }, [trackFromPoint]);

  // Scrub the ruler or the playhead itself. Snaps to edges and playhead unless Alt.
  const beginScrub = useCallback((event: React.PointerEvent, mode: 'absolute' | 'relative') => {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    const ruler = rulerRef.current;
    if (!ruler) return;
    const rect = ruler.getBoundingClientRect();
    const px = pxRef.current;
    const element = event.currentTarget as HTMLElement;
    try {
      element.setPointerCapture(event.pointerId);
    } catch {
      /* ignore */
    }
    const startX = event.clientX;
    const startTime = playheadStore.get();
    const at = (clientX: number, altKey: boolean) => {
      const raw = mode === 'relative'
        ? startTime + (clientX - startX) / px
        : (clientX - rect.left) / px;
      let value = clamp(raw, 0, total);
      if (!altKey && snap) {
        const caught = nearestSnap(value, snapTargetsFor([]), 8 / px);
        if (caught !== null) value = clamp(caught, 0, total);
        setSnapGuide(caught);
      } else {
        setSnapGuide(null);
      }
      return value;
    };
    onSeek(mode === 'absolute' ? at(event.clientX, event.altKey) : startTime);
    const move = (ev: PointerEvent) => onSeek(at(ev.clientX, ev.altKey));
    const end = () => {
      element.removeEventListener('pointermove', move);
      element.removeEventListener('pointerup', end);
      element.removeEventListener('pointercancel', end);
      setSnapGuide(null);
    };
    element.addEventListener('pointermove', move);
    element.addEventListener('pointerup', end);
    element.addEventListener('pointercancel', end);
  }, [onSeek, playheadStore, snap, snapTargetsFor, total]);

  // Ctrl/Cmd+wheel zooms around the pointer; Shift+wheel scrolls horizontally.
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const onWheel = (event: WheelEvent) => {
      if (event.ctrlKey || event.metaKey) {
        event.preventDefault();
        const px = pxRef.current;
        const next = clamp(px * (event.deltaY < 0 ? 1.12 : 1 / 1.12), 20, 240);
        if (Math.abs(next - px) < 0.01) return;
        const ruler = rulerRef.current;
        const rect = ruler?.getBoundingClientRect();
        const timeAtCursor = rect ? Math.max(0, (event.clientX - rect.left) / px) : 0;
        const nextScroll = el.scrollLeft + timeAtCursor * (next - px);
        setPxPerSecond(next);
        window.requestAnimationFrame(() => {
          el.scrollLeft = Math.max(0, nextScroll);
        });
      } else if (event.shiftKey) {
        event.preventDefault();
        el.scrollLeft += event.deltaY;
      }
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);

  useEffect(() => {
    if (!contextMenu) return;
    const close = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      if (target?.closest('.nle-context-menu')) return;
      setContextMenu(null);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setContextMenu(null);
    };
    window.addEventListener('pointerdown', close, true);
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('pointerdown', close, true);
      window.removeEventListener('keydown', onKey, true);
    };
  }, [contextMenu]);

  const fitZoom = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const usable = Math.max(200, el.clientWidth - 180);
    const next = clamp(usable / Math.max(total, 0.5), 20, 240);
    setPxPerSecond(Math.round(next));
    window.requestAnimationFrame(() => {
      el.scrollLeft = 0;
    });
  }, [total]);

  // Keep the playhead in view while playing.
  useEffect(() => {
    if (!playing) return;
    const scroller = scrollRef.current;
    const ruler = rulerRef.current;
    if (!scroller || !ruler) return;
    // Measuring every tick forces a synchronous layout on every playback frame; the geometry only
    // changes on resize, so it is read once and then kept up to date by the observer.
    let view: DOMRect | null = null;
    /** Where time 0 sits inside the scroller's content, in px from the scroller's left edge. */
    let origin = 0;
    const measure = () => {
      view = scroller.getBoundingClientRect();
      origin = ruler.getBoundingClientRect().left - view.left + scroller.scrollLeft;
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(scroller);
    const follow = () => {
      if (!view) return;
      const head = view.left + origin - scroller.scrollLeft + playheadStore.get() * pxRef.current;
      const left = view.left + 150;
      const margin = Math.min(220, Math.max(60, (view.right - left) * 0.12));
      if (head > view.right - margin || head < left) {
        scroller.scrollLeft = Math.max(0, scroller.scrollLeft + head - (left + margin));
      }
    };
    follow();
    const unsubscribe = playheadStore.subscribe(follow);
    return () => {
      unsubscribe();
      observer.disconnect();
    };
  }, [playing, playheadStore]);

  const showHint = useCallback((message: string) => {
    setLockHint(message);
    if (hintTimerRef.current) window.clearTimeout(hintTimerRef.current);
    hintTimerRef.current = window.setTimeout(() => setLockHint(''), 2800);
  }, []);

  const trackIdOf = useCallback((track: GoTrack, index: number) => track.id ?? `${track.kind}-${index + 1}`, []);

  const startTrackDrag = useCallback((event: React.PointerEvent, track: GoTrack, index: number) => {
    if (event.button !== 0) return;
    const target = event.target as HTMLElement | null;
    if (target?.closest('button,input,select,textarea')) return;
    event.preventDefault();
    event.stopPropagation();
    onSelect({ kind: 'track', id: trackIdOf(track, index) }, 'replace');
    const startY = event.clientY;
    let moved = false;
    let targetIndex = index;
    const onMove = (ev: PointerEvent) => {
      if (!moved && Math.abs(ev.clientY - startY) < 4) return;
      moved = true;
      const under = document.elementFromPoint(ev.clientX, ev.clientY) as HTMLElement | null;
      const row = under?.closest('.nle-tl-row') as HTMLElement | null;
      const id = row?.dataset.trackId;
      if (!id) return;
      const next = tracks.findIndex((candidate, candidateIndex) => trackIdOf(candidate, candidateIndex) === id);
      if (next >= 0 && next !== targetIndex) {
        targetIndex = next;
        setTrackDrag({ trackId: trackIdOf(track, index), from: index, to: next });
      }
    };
    const cleanup = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onEnd);
      window.removeEventListener('pointercancel', onEnd);
      window.removeEventListener('keydown', onKey, true);
      setTrackDrag(null);
    };
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== 'Escape') return;
      ev.preventDefault();
      moved = false;
      cleanup();
    };
    const onEnd = () => {
      cleanup();
      if (moved && targetIndex !== index && track.id) {
        void onApply([moveTrackOp(track.id, targetIndex)], 'move track');
      }
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onEnd);
    window.addEventListener('pointercancel', onEnd);
    window.addEventListener('keydown', onKey, true);
  }, [onApply, onSelect, trackIdOf, tracks]);

  const applyTrackFlag = (track: GoTrack, patch: Record<string, unknown>) => {
    const op = setTrackOp(track, patch);
    if (op) void onApply([op], 'update track');
  };

  const moveTrack = (track: GoTrack, direction: -1 | 1) => {
    if (!track.id) return;
    const index = tracks.indexOf(track);
    const next = index + direction;
    if (next < 0 || next >= tracks.length) return;
    void onApply([moveTrackOp(track.id, next)], 'move track');
  };

  const deleteTrack = (track: GoTrack) => {
    if (!track.id) return;
    const hasContent = (track.clips?.length ?? 0) > 0 || (track.overlays?.length ?? 0) > 0;
    if (hasContent && !window.confirm(t('删除轨道 {label}（{id}）以及轨道上的全部内容？', { label: trackDisplayLabel(track, tracks), id: track.id }))) return;
    void onApply([removeTrackOp(track.id)], 'remove track');
  };

  return (
    <div className="nle-timeline">
      <div className="nle-tl-toolbar">
        <PlayheadReadout store={playheadStore} />
        <span className="muted">/ {fmtClock(total)}</span>
        <span className="nle-tl-divider" />
        <label className="nle-inline">
          {t('缩放')}
          <input
            type="range"
            min={24}
            max={220}
            step={4}
            value={pxPerSecond}
            onChange={(e) => setPxPerSecond(Number(e.target.value))}
            style={{ width: 110 }}
          />
        </label>
        <button type="button" className="sm ghost" onClick={fitZoom} title={t('让时间线适应宽度')}>{t('适应')}</button>
        <span className="nle-tl-divider" />
        <select value={addKind} onChange={(e) => setAddKind(e.target.value)} style={{ width: 'auto' }}>
          <option value="video">{t('视频轨')}</option>
          <option value="audio">{t('音频轨')}</option>
          <option value="caption">{t('字幕轨')}</option>
          <option value="text">{t('文字轨')}</option>
          <option value="graphics">{t('图形轨')}</option>
        </select>
        <button
          type="button"
          className="sm"
          disabled={disabled}
          onClick={() => void onApply([addTrackOp(addKind)], 'add track')}
        >
          {t('＋ 轨道')}
        </button>
        {lockHint ? (
          <span className="nle-lock-hint" role="status">{lockHint}</span>
        ) : (
          <span className="nle-tl-hint muted">
            {t('拖动块移动 · 拖两端裁剪 · 上下拖到兼容轨 · 拖轨道头排序 · 点/拖标尺定位 · Ctrl+滚轮缩放 · Alt 取消吸附 · Esc 取消拖动')}
          </span>
        )}
      </div>
      <div className="nle-tl-scroll" ref={scrollRef}>
        <div
          className="nle-tl-inner"
          style={{ width: `calc(var(--nle-head-w) + ${laneWidth}px)` }}
          onPointerDown={() => onSelect(null, 'replace')}
        >
          <div className="nle-tl-ruler-row">
            <div className="nle-tl-corner">{t('轨道')}</div>
            <div
              className="nle-tl-ruler"
              ref={rulerRef}
              style={{ width: laneWidth }}
              onPointerDown={(event) => beginScrub(event, 'absolute')}
            >
              {ticks.map((tick) => (
                <div key={tick} className="nle-tick" style={{ left: tick * pxPerSecond }}>
                  <span>{fmtClock(tick)}</span>
                </div>
              ))}
            </div>
          </div>
          {tracks.map((track, trackIndex) => {
            const trackId = track.id ?? `${track.kind}-${trackIndex + 1}`;
            const label = trackDisplayLabel(track, tracks);
            const trackSelected = selections.some((item) => item.kind === 'track' && item.id === trackId);
            const isAudio = track.kind === 'audio';
            const isVideo = track.kind === 'video' || track.kind === 'image';
            return (
              <div
                className={`nle-tl-row ${trackDrag && trackDrag.to === trackIndex && trackDrag.from !== trackIndex ? 'is-track-drop-target' : ''}`}
                key={trackId}
                data-track-id={trackId}
              >
                <div
                  className={`nle-track-head ${trackSelected ? 'selected' : ''} ${track.hidden ? 'is-hidden' : ''} ${trackDrag?.from === trackIndex ? 'is-dragging' : ''}`}
                  onPointerDown={(event) => startTrackDrag(event, track, trackIndex)}
                  onClick={(event) => {
                    event.stopPropagation();
                  }}
                >
                  <div className="nle-track-title">
                    <span className={`nle-track-badge kind-${track.kind}`}>{label}</span>
                    <span className="nle-track-kind">{track.kind}</span>
                    {track.language && <span className="badge">{track.language}</span>}
                  </div>
                  <div className="nle-track-actions">
                    {!isAudio && (
                      <button
                        type="button"
                        className={`sm ${track.hidden ? 'active' : ''}`}
                        title={track.hidden ? 'show track' : 'hide track'}
                        onClick={(e) => { e.stopPropagation(); applyTrackFlag(track, { hidden: !track.hidden }); }}
                      >
                        {track.hidden ? 'H' : 'V'}
                      </button>
                    )}
                    <button
                      type="button"
                      className={`sm ${track.locked ? 'active' : ''}`}
                      title={track.locked ? 'unlock track' : 'lock track'}
                      onClick={(e) => { e.stopPropagation(); applyTrackFlag(track, { locked: !track.locked }); }}
                    >
                      L
                    </button>
                    {(isAudio || isVideo) && (
                      <>
                        <button
                          type="button"
                          className={`sm ${track.muted ? 'active' : ''}`}
                          title="mute track"
                          onClick={(e) => { e.stopPropagation(); applyTrackFlag(track, { muted: !track.muted }); }}
                        >
                          M
                        </button>
                        <button
                          type="button"
                          className={`sm ${track.solo ? 'active' : ''}`}
                          title="solo track"
                          onClick={(e) => { e.stopPropagation(); applyTrackFlag(track, { solo: !track.solo }); }}
                        >
                          S
                        </button>
                      </>
                    )}
                    <button
                      type="button"
                      className="sm"
                      title="move track up"
                      disabled={trackIndex === 0}
                      onClick={(e) => { e.stopPropagation(); moveTrack(track, -1); }}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      className="sm"
                      title="move track down"
                      disabled={trackIndex === tracks.length - 1}
                      onClick={(e) => { e.stopPropagation(); moveTrack(track, 1); }}
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      className="sm danger"
                      title="delete track"
                      onClick={(e) => { e.stopPropagation(); deleteTrack(track); }}
                    >
                      ×
                    </button>
                  </div>
                </div>
                <div
                  className={`nle-tl-lane kind-${track.kind} ${track.hidden ? 'is-hidden' : ''} ${dropTrackId === trackId ? 'is-drop-target' : ''}`}
                  style={{ width: laneWidth }}
                >
                  {(track.clips ?? []).map((clip, ci) => (
                    <ClipBlock
                      key={clip.id ?? `clip-${trackId}-${ci}`}
                      clip={clip}
                      track={track}
                      thumb={clipThumb(clip, track)}
                      findDropTrack={(x, y) => findClipDropTrack(x, y, track)}
                      groupMembers={movables}
                      sharedDrag={sharedDrag}
                      onContextMenu={(event) => setContextMenu({ x: event.clientX, y: event.clientY, kind: 'clip', id: clip.id ?? '', trackId })}
                      callbacks={{
                        pxPerSecond,
                        selected: selections.some((item) => item.kind === 'clip' && item.id === clip.id),
                        disabled: disabled === true,
                        snapEnabled: snap,
                        snapTargetsFor,
                        onGuide: setSnapGuide,
                        onDropTarget: setDropTrackId,
                        onSharedDrag: (activeId, delta) => {
                          setSharedDrag(activeId && delta !== null ? { activeId, delta } : null);
                        },
                        findDropTrack: (x, y) => findClipDropTrack(x, y, track),
                        onLocked: showHint,
                        onSelect: (toggle = false) => {
                          if (!clip.id) return;
                          const sel = { kind: 'clip' as const, id: clip.id, trackId };
                          const already = selections.some((item) => item.kind === 'clip' && item.id === clip.id);
                          if (toggle) onSelect(sel, 'toggle');
                          else if (!already) onSelect(sel, 'replace');
                        },
                        onApply,
                      }}
                    />
                  ))}
                  {(track.overlays ?? []).map((overlay, oi) => (
                    <OverlayBlock
                      key={overlay.id ?? `ov-${trackId}-${oi}`}
                      overlay={overlay}
                      track={track}
                      findDropTrack={(x, y) => findOverlayDropTrack(x, y, track, overlay.kind)}
                      groupMembers={movables}
                      sharedDrag={sharedDrag}
                      onContextMenu={(event) => setContextMenu({ x: event.clientX, y: event.clientY, kind: 'overlay', id: overlay.id ?? '', trackId })}
                      callbacks={{
                        pxPerSecond,
                        selected: selections.some((item) => item.kind === 'overlay' && item.id === overlay.id),
                        disabled: disabled === true,
                        snapEnabled: snap,
                        snapTargetsFor,
                        onGuide: setSnapGuide,
                        onDropTarget: setDropTrackId,
                        onSharedDrag: (activeId, delta) => {
                          setSharedDrag(activeId && delta !== null ? { activeId, delta } : null);
                        },
                        findDropTrack: (x, y) => findOverlayDropTrack(x, y, track, overlay.kind),
                        onLocked: showHint,
                        onSelect: (toggle = false) => {
                          if (!overlay.id) return;
                          const sel = { kind: 'overlay' as const, id: overlay.id, trackId };
                          const already = selections.some((item) => item.kind === 'overlay' && item.id === overlay.id);
                          if (toggle) onSelect(sel, 'toggle');
                          else if (!already) onSelect(sel, 'replace');
                        },
                        onApply,
                      }}
                    />
                  ))}
                </div>
              </div>
            );
          })}
          {tracks.length === 0 && (
            <div className="nle-tl-empty muted">No tracks yet — add a video track to start.</div>
          )}
          {snapGuide !== null && (
            <div
              className="nle-snap-guide"
              style={{ left: `calc(var(--nle-head-w) + ${snapGuide * pxPerSecond}px)` }}
              aria-hidden
            />
          )}
          <PlayheadLine
            store={playheadStore}
            pxPerSecond={pxPerSecond}
            onPointerDown={(event) => beginScrub(event, 'relative')}
          />
        </div>
      </div>
      {contextMenu && (() => {
        const at = playheadStore.get();
        const clip = contextMenu.kind === 'clip'
          ? (doc.tracks ?? []).flatMap((track) => track.clips ?? []).find((item) => item.id === contextMenu.id)
          : undefined;
        const overlay = contextMenu.kind === 'overlay'
          ? (doc.tracks ?? []).flatMap((track) => track.overlays ?? []).find((item) => item.id === contextMenu.id)
          : undefined;
        const start = clip?.at ?? overlay?.at ?? 0;
        const duration = clip?.for ?? overlay?.for ?? 0;
        const end = start + duration;
        const inside = at > start + 0.001 && at < end - 0.001;
        const close = () => setContextMenu(null);
        const trimStart = () => {
          close();
          if (!inside) return;
          const op = clip ? trimClipOp(clip, 'head', at - start) : overlay ? trimOverlayOp(overlay, 'head', at - start) : null;
          if (op) void onApply([op], 'trim to playhead');
        };
        const trimEnd = () => {
          close();
          if (!inside) return;
          const op = clip ? trimClipOp(clip, 'tail', at - end) : overlay ? trimOverlayOp(overlay, 'tail', at - end) : null;
          if (op) void onApply([op], 'trim to playhead');
        };
        const split = () => {
          close();
          const op = clip ? splitClipOp(clip, at) : null;
          if (op) void onApply([op], 'split at playhead');
        };
        const duplicate = () => {
          close();
          const op = clip ? duplicateClipOp(clip) : null;
          if (op) void onApply([op], 'duplicate clip');
        };
        const remove = () => {
          close();
          const op = clip ? removeClipOp(clip) : overlay ? removeOverlayOp(overlay) : null;
          if (op) void onApply([op], clip ? 'remove clip' : 'remove overlay');
        };
        return (
          <div
            className="nle-context-menu"
            style={{ left: Math.min(contextMenu.x, window.innerWidth - 190), top: Math.min(contextMenu.y, window.innerHeight - 220) }}
            onPointerDown={(event) => event.stopPropagation()}
          >
            {clip && (
              <>
                <button type="button" disabled={!inside} onClick={split}>{t('在播放头处分割')}</button>
                <button type="button" disabled={!inside} onClick={trimStart}>{t('入点裁到播放头')}</button>
                <button type="button" disabled={!inside} onClick={trimEnd}>{t('出点裁到播放头')}</button>
                <button type="button" onClick={duplicate}>{t('复制一份')}</button>
              </>
            )}
            {overlay && (
              <>
                <button type="button" disabled={!inside} onClick={trimStart}>{t('入点裁到播放头')}</button>
                <button type="button" disabled={!inside} onClick={trimEnd}>{t('出点裁到播放头')}</button>
              </>
            )}
            <button type="button" className="danger" onClick={remove}>{t('删除')}</button>
          </div>
        );
      })()}
    </div>
  );
}

export type { GoClip, GoOverlay };
