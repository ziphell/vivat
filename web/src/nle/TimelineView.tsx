import * as React from 'react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { PlayheadStore } from './preview/playhead.tsx';
import type { GoClip, GoDocument, GoOverlay, GoTrack } from './types.ts';
import type { NleSelection } from './selection.ts';
import { nearestSnap, snapInterval } from './snap.ts';
import {
  addTrackOp,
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
  selected: NleSelection | null;
  onSelect: (selection: NleSelection | null) => void;
  onSeek: (time: number) => void;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
  disabled?: boolean;
  playing?: boolean;
  snap?: boolean;
}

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
      style={{ left: `calc(var(--nle-head-w) + ${time * pxPerSecond}px)` }}
      onPointerDown={onPointerDown}
      title="Drag playhead"
    >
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
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
  onSelect: () => void;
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
    onDelta: (delta: number, targetTrack: GoTrack | null, guide: number | null) => void;
    onDone: (delta: number, targetTrack: GoTrack | null) => void;
  },
) {
  event.stopPropagation();
  callbacks.onSelect();
  if (callbacks.disabled || event.button !== 0) return;
  event.preventDefault();
  const target = event.currentTarget as HTMLElement;
  try {
    target.setPointerCapture(event.pointerId);
  } catch {
    /* synthetic events may not carry a pointer id */
  }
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
    try {
      if (target.hasPointerCapture(event.pointerId)) target.releasePointerCapture(event.pointerId);
    } catch {
      /* ignore */
    }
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
    callbacks.onSelect();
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
    if (mode === 'move') {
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
    const dest = mode === 'move' ? callbacks.findDropTrack(ev.clientX, ev.clientY) : null;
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
  callbacks,
  findDropTrack,
}: {
  clip: GoClip;
  track: GoTrack;
  callbacks: BlockCallbacks;
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
}) {
  const [drag, setDrag] = useState<BlockDragState | null>(null);
  const locked = track.locked === true || callbacks.disabled || !clip.id;
  const id = clip.id ?? '';
  const originalAt = clip.at || 0;
  const originalFor = clip.for || 0;
  const speed = clipSpeed(clip);
  const inPoint = clip.in || 0;

  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    if (locked) {
      event.stopPropagation();
      callbacks.onSelect();
      return;
    }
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
        onDelta: (delta, targetTrack) => {
        setDrag({ mode, delta, targetTrackId: targetTrack?.id ?? null });
      },
      onDone: (delta, targetTrack) => {
        setDrag(null);
        const changedTrack = targetTrack !== null && targetTrack.id !== track.id;
        if (Math.abs(delta) < 0.002 && !changedTrack) return;
        if (mode === 'move') {
          const nextAt = Math.max(0, originalAt + delta);
          if (targetTrack && targetTrack.id && targetTrack.id !== track.id) {
            void callbacks.onApply(
              [{ op: 'move_clip', id, at: Math.round(nextAt * 1000) / 1000, trackId: targetTrack.id }],
              'move clip to track',
            );
          } else {
            const op = moveClipOp(clip, nextAt);
            if (op) void callbacks.onApply([op], 'move clip');
          }
        } else {
          const op = trimClipOp(clip, mode === 'head' ? 'head' : 'tail', delta);
          if (op) void callbacks.onApply([op], 'trim clip');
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
  }
  const liveStart = drag && drag.mode !== 'tail' ? Math.max(0, originalAt + drag.delta) : originalAt;
  const liveEnd = drag && drag.mode === 'tail'
    ? originalAt + originalFor + drag.delta
    : drag && drag.mode === 'head'
      ? originalAt + originalFor
      : originalAt + originalFor;
  const liveLabel = drag && drag.mode === 'move'
    ? `${clipLabel(clip)} · ${fmtClock(liveStart)}`
    : drag
      ? `${clipLabel(clip)} · ${fmtClock(liveStart)}–${fmtClock(liveEnd)}`
      : clipLabel(clip);

  return (
    <div
      className={`nle-block nle-clip ${(clip.src || '').match(/\.(png|jpe?g|webp|gif|avif|bmp)$/i) ? 'is-image' : 'is-video'} ${callbacks.selected ? 'selected' : ''} ${locked ? 'locked' : ''} ${drag ? 'dragging' : ''}`}
      style={{ left, width }}
      title={`${clip.id ?? ''} · ${clip.src ?? ''}\nDrag to move · edges to trim · Alt disables snap · Esc cancels`}
      data-clip-id={id}
      onPointerDown={(event) => begin(event, 'move')}
      onClick={(event) => {
        event.stopPropagation();
        callbacks.onSelect();
      }}
    >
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
}: {
  overlay: GoOverlay;
  track: GoTrack;
  callbacks: BlockCallbacks;
  findDropTrack: (clientX: number, clientY: number) => GoTrack | null;
}) {
  const [drag, setDrag] = useState<BlockDragState | null>(null);
  const locked = track.locked === true || callbacks.disabled || !overlay.id;
  const id = overlay.id ?? '';
  const originalAt = overlay.at || 0;
  const originalFor = overlay.for || 0;

  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    if (locked) {
      event.stopPropagation();
      callbacks.onSelect();
      return;
    }
    const minDelta = mode === 'head' ? -originalAt : mode === 'tail' ? -(originalFor - MIN_CLIP_SECONDS) : -originalAt;
    const maxDelta = mode === 'head' ? originalFor - MIN_CLIP_SECONDS : Number.POSITIVE_INFINITY;
    beginBlockDrag(event, mode, { ...callbacks, findDropTrack }, {
      id,
      at: originalAt,
      duration: originalFor,
      minDelta,
      maxDelta,
        onDelta: (delta, targetTrack) => {
        setDrag({ mode, delta, targetTrackId: targetTrack?.id ?? null });
      },
      onDone: (delta, targetTrack) => {
        setDrag(null);
        const changedTrack = targetTrack !== null && targetTrack.id !== track.id;
        if (Math.abs(delta) < 0.002 && !changedTrack) return;
        if (mode === 'move') {
          const nextAt = Math.max(0, originalAt + delta);
          if (targetTrack && targetTrack.id && targetTrack.id !== track.id) {
            const update = moveOverlayOp(overlay, nextAt);
            void callbacks.onApply(
              [
                { op: 'move_overlay', id, trackId: targetTrack.id },
                ...(update ? [update] : []),
              ],
              'move overlay to track',
            );
          } else {
            const op = moveOverlayOp(overlay, nextAt);
            if (op) void callbacks.onApply([op], 'move overlay');
          }
        } else {
          const op = trimOverlayOp(overlay, mode === 'head' ? 'head' : 'tail', delta);
          if (op) void callbacks.onApply([op], 'trim overlay');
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
      title={`${overlay.id ?? ''} · ${overlay.kind}\nDrag to move · edges to trim · Alt disables snap · Esc cancels`}
      data-overlay-id={id}
      onPointerDown={(event) => begin(event, 'move')}
      onClick={(event) => {
        event.stopPropagation();
        callbacks.onSelect();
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
  selected,
  onSelect,
  onSeek,
  onApply,
  disabled,
  playing,
  snap = true,
}: TimelineViewProps) {
  const [pxPerSecond, setPxPerSecond] = useState(72);
  const [addKind, setAddKind] = useState('video');
  const [snapGuide, setSnapGuide] = useState<number | null>(null);
  const [dropTrackId, setDropTrackId] = useState<string | null>(null);
  const rulerRef = useRef<HTMLDivElement>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const pxRef = useRef(pxPerSecond);
  pxRef.current = pxPerSecond;
  const tracks = doc.tracks ?? [];
  const total = Math.max(5, goDuration(doc));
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

  // Keep the playhead in view while playing.
  useEffect(() => {
    if (!playing) return;
    const scroller = scrollRef.current;
    const ruler = rulerRef.current;
    if (!scroller || !ruler) return;
    const follow = () => {
      const box = scroller.getBoundingClientRect();
      const head = ruler.getBoundingClientRect().left + playheadStore.get() * pxRef.current;
      const left = box.left + 150;
      const margin = Math.min(220, Math.max(60, (box.right - left) * 0.12));
      if (head > box.right - margin || head < left) {
        scroller.scrollLeft = Math.max(0, scroller.scrollLeft + head - (left + margin));
      }
    };
    follow();
    return playheadStore.subscribe(follow);
  }, [playing, playheadStore]);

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
    if (hasContent && !window.confirm(`Delete ${trackDisplayLabel(track, tracks)} (${track.id}) and everything on it?`)) return;
    void onApply([removeTrackOp(track.id)], 'remove track');
  };

  return (
    <div className="nle-timeline">
      <div className="nle-tl-toolbar">
        <PlayheadReadout store={playheadStore} />
        <span className="muted">/ {fmtClock(total)}</span>
        <span className="nle-tl-divider" />
        <label className="nle-inline">
          zoom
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
        <span className="nle-tl-divider" />
        <select value={addKind} onChange={(e) => setAddKind(e.target.value)} style={{ width: 'auto' }}>
          <option value="video">video track</option>
          <option value="audio">audio track</option>
          <option value="caption">caption track</option>
          <option value="text">text track</option>
          <option value="graphics">graphics track</option>
        </select>
        <button
          type="button"
          className="sm"
          disabled={disabled}
          onClick={() => void onApply([addTrackOp(addKind)], 'add track')}
        >
          + Add track
        </button>
        <span className="nle-tl-hint muted">
          拖动块移动 · 拖两端裁剪 · 上下拖到兼容轨 · 点/拖标尺定位 · Ctrl+滚轮缩放 · Alt 取消吸附 · Esc 取消拖动
        </span>
      </div>
      <div className="nle-tl-scroll" ref={scrollRef}>
        <div
          className="nle-tl-inner"
          style={{ width: `calc(var(--nle-head-w) + ${laneWidth}px)` }}
          onPointerDown={() => onSelect(null)}
        >
          <div className="nle-tl-ruler-row">
            <div className="nle-tl-corner">Tracks</div>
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
            const trackSelected = selected?.kind === 'track' && selected.id === trackId;
            const isAudio = track.kind === 'audio';
            const isVideo = track.kind === 'video' || track.kind === 'image';
            return (
              <div
                className="nle-tl-row"
                key={trackId}
                data-track-id={trackId}
              >
                <div
                  className={`nle-track-head ${trackSelected ? 'selected' : ''} ${track.hidden ? 'is-hidden' : ''}`}
                  onClick={(event) => {
                    event.stopPropagation();
                    onSelect({ kind: 'track', id: trackId });
                  }}
                >
                  <div className="nle-track-title">
                    <span className={`nle-track-badge kind-${track.kind}`}>{label}</span>
                    <span className="nle-track-kind">{track.kind}</span>
                    {track.language && <span className="badge">{track.language}</span>}
                  </div>
                  <div className="nle-track-actions">
                    <button
                      type="button"
                      className={`sm ${track.hidden ? 'active' : ''}`}
                      title={track.hidden ? 'show track' : 'hide track'}
                      onClick={(e) => { e.stopPropagation(); applyTrackFlag(track, { hidden: !track.hidden }); }}
                    >
                      {track.hidden ? 'H' : 'V'}
                    </button>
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
                      findDropTrack={(x, y) => findClipDropTrack(x, y, track)}
                      callbacks={{
                        pxPerSecond,
                        selected: selected?.kind === 'clip' && selected.id === clip.id,
                        disabled: disabled === true,
                        snapEnabled: snap,
                        snapTargetsFor,
                        onGuide: setSnapGuide,
                        onDropTarget: setDropTrackId,
                        findDropTrack: (x, y) => findClipDropTrack(x, y, track),
                        onSelect: () => clip.id && onSelect({ kind: 'clip', id: clip.id, trackId }),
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
                      callbacks={{
                        pxPerSecond,
                        selected: selected?.kind === 'overlay' && selected.id === overlay.id,
                        disabled: disabled === true,
                        snapEnabled: snap,
                        snapTargetsFor,
                        onGuide: setSnapGuide,
                        onDropTarget: setDropTrackId,
                        findDropTrack: (x, y) => findOverlayDropTrack(x, y, track, overlay.kind),
                        onSelect: () => overlay.id && onSelect({ kind: 'overlay', id: overlay.id, trackId }),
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
    </div>
  );
}

export type { GoClip, GoOverlay };
