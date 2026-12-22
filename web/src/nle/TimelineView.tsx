import * as React from 'react';
import { useCallback, useMemo, useRef, useState } from 'react';
import type { PlayheadStore } from './preview/playhead.tsx';
import type { GoClip, GoDocument, GoOverlay, GoTrack } from './types.ts';
import type { NleSelection } from './selection.ts';
import {
  addTrackOp,
  clipLabel,
  duplicateClipOp,
  moveClipOp,
  moveOverlayOp,
  moveTrackOp,
  overlayLabel,
  removeClipOp,
  removeOverlayOp,
  removeTrackOp,
  setTrackOp,
  splitClipOp,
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

function PlayheadLine({ store, pxPerSecond }: { store: PlayheadStore; pxPerSecond: number }) {
  const time = useSyncExternalStoreShim(store.subscribe, store.get);
  return (
    <div
      className="nle-playhead-line"
      style={{ left: `calc(var(--nle-head-w) + ${time * pxPerSecond}px)` }}
      aria-hidden
    />
  );
}

function PlayheadReadout({ store }: { store: PlayheadStore }) {
  const time = useSyncExternalStoreShim(store.subscribe, store.get);
  return <span className="nle-timecode">{fmtClock(time)}</span>;
}

function useSyncExternalStoreShim<T>(subscribe: (cb: () => void) => () => void, get: () => T): T {
  return React.useSyncExternalStore(subscribe, get);
}

function ClipBlock({
  clip,
  track,
  pxPerSecond,
  selected,
  disabled,
  onSelect,
  onApply,
}: {
  clip: GoClip;
  track: GoTrack;
  pxPerSecond: number;
  selected: boolean;
  disabled: boolean;
  onSelect: () => void;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const [drag, setDrag] = useState<{ mode: 'move' | 'head' | 'tail'; delta: number } | null>(null);
  const locked = track.locked === true || disabled || !clip.id;

  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    event.stopPropagation();
    onSelect();
    if (locked || event.button !== 0) return;
    event.preventDefault();
    const target = event.currentTarget as HTMLElement;
    target.setPointerCapture(event.pointerId);
    const startX = event.clientX;
    const originalAt = clip.at || 0;
    const originalFor = clip.for || 0;
    let delta = 0;
    const move = (ev: PointerEvent) => {
      delta = (ev.clientX - startX) / pxPerSecond;
      if (mode === 'move') {
        delta = Math.max(-originalAt, delta);
      } else if (mode === 'tail') {
        delta = Math.max(-(originalFor - 0.05), delta);
      } else {
        delta = Math.max(-originalAt, Math.min(originalFor - 0.05, delta));
      }
      setDrag({ mode, delta });
    };
    const end = () => {
      target.removeEventListener('pointermove', move);
      target.removeEventListener('pointerup', end);
      target.removeEventListener('pointercancel', end);
      setDrag(null);
      if (Math.abs(delta) < 0.002) return;
      let op: Op | null = null;
      let label = 'move clip';
      if (mode === 'move') {
        op = moveClipOp(clip, originalAt + delta);
        label = 'move clip';
      } else {
        op = trimClipOp(clip, mode === 'head' ? 'head' : 'tail', delta);
        label = 'trim clip';
      }
      if (op) void onApply([op], label);
    };
    target.addEventListener('pointermove', move);
    target.addEventListener('pointerup', end);
    target.addEventListener('pointercancel', end);
  };

  let left = (clip.at || 0) * pxPerSecond;
  let width = Math.max(8, (clip.for || 0) * pxPerSecond);
  if (drag) {
    if (drag.mode === 'move') {
      left += drag.delta * pxPerSecond;
    } else if (drag.mode === 'head') {
      const d = Math.max(-(clip.at || 0), Math.min((clip.for || 0) - 0.05, drag.delta));
      left += d * pxPerSecond;
      width = Math.max(8, width - d * pxPerSecond);
    } else {
      width = Math.max(8, width + drag.delta * pxPerSecond);
    }
  }
  const originalAt = clip.at || 0;
  const liveLabel = drag?.mode === 'move'
    ? `${clipLabel(clip)} · ${fmtClock(Math.max(0, originalAt + drag.delta))}`
    : clipLabel(clip);

  return (
    <div
      className={`nle-block nle-clip ${(clip.src || '').match(/\.(png|jpe?g|webp|gif|avif|bmp)$/i) ? 'is-image' : 'is-video'} ${selected ? 'selected' : ''} ${locked ? 'locked' : ''} ${drag ? 'dragging' : ''}`}
      style={{ left, width }}
      title={`${clip.id ?? ''} · ${clip.src ?? ''}`}
      onPointerDown={(event) => begin(event, 'move')}
      onClick={(event) => {
        event.stopPropagation();
        onSelect();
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
  pxPerSecond,
  selected,
  disabled,
  onSelect,
  onApply,
}: {
  overlay: GoOverlay;
  track: GoTrack;
  pxPerSecond: number;
  selected: boolean;
  disabled: boolean;
  onSelect: () => void;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const [drag, setDrag] = useState<{ mode: 'move' | 'head' | 'tail'; delta: number } | null>(null);
  const locked = track.locked === true || disabled || !overlay.id;
  const begin = (event: React.PointerEvent, mode: 'move' | 'head' | 'tail') => {
    event.stopPropagation();
    onSelect();
    if (locked || event.button !== 0) return;
    event.preventDefault();
    const target = event.currentTarget as HTMLElement;
    target.setPointerCapture(event.pointerId);
    const startX = event.clientX;
    const originalAt = overlay.at || 0;
    const originalFor = overlay.for || 0;
    let delta = 0;
    const move = (ev: PointerEvent) => {
      delta = (ev.clientX - startX) / pxPerSecond;
      if (mode === 'move') delta = Math.max(-originalAt, delta);
      else if (mode === 'tail') delta = Math.max(-(originalFor - 0.05), delta);
      else delta = Math.max(-originalAt, Math.min(originalFor - 0.05, delta));
      setDrag({ mode, delta });
    };
    const end = () => {
      target.removeEventListener('pointermove', move);
      target.removeEventListener('pointerup', end);
      target.removeEventListener('pointercancel', end);
      setDrag(null);
      if (Math.abs(delta) < 0.002) return;
      let op: Op | null = null;
      if (mode === 'move') op = moveOverlayOp(overlay, originalAt + delta);
      else op = trimOverlayOp(overlay, mode === 'head' ? 'head' : 'tail', delta);
      if (op) void onApply([op], mode === 'move' ? 'move overlay' : 'trim overlay');
    };
    target.addEventListener('pointermove', move);
    target.addEventListener('pointerup', end);
    target.addEventListener('pointercancel', end);
  };
  let left = (overlay.at || 0) * pxPerSecond;
  let width = Math.max(10, (overlay.for || 0) * pxPerSecond);
  if (drag) {
    if (drag.mode === 'move') left += drag.delta * pxPerSecond;
    else if (drag.mode === 'head') {
      const d = Math.max(-(overlay.at || 0), Math.min((overlay.for || 0) - 0.05, drag.delta));
      left += d * pxPerSecond;
      width = Math.max(10, width - d * pxPerSecond);
    } else width = Math.max(10, width + drag.delta * pxPerSecond);
  }
  return (
    <div
      className={`nle-block nle-overlay kind-${overlay.kind} ${selected ? 'selected' : ''} ${locked ? 'locked' : ''} ${drag ? 'dragging' : ''}`}
      style={{ left, width }}
      title={`${overlay.id ?? ''} · ${overlay.kind}`}
      onPointerDown={(event) => begin(event, 'move')}
      onClick={(event) => {
        event.stopPropagation();
        onSelect();
      }}
    >
      <span className="nle-block-label">
        {overlay.kind === 'shape' ? '◆ ' : overlay.kind === 'motion' ? '✦ ' : overlay.kind === 'media' ? '▣ ' : 'T '}
        {overlayLabel(overlay)}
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

export function TimelineView({
  doc,
  playheadStore,
  selected,
  onSelect,
  onSeek,
  onApply,
  disabled,
}: TimelineViewProps) {
  const [pxPerSecond, setPxPerSecond] = useState(72);
  const [addKind, setAddKind] = useState('video');
  const rulerRef = useRef<HTMLDivElement>(null);
  const tracks = doc.tracks ?? [];
  const total = Math.max(5, goDuration(doc));
  const laneWidth = Math.max(360, total * pxPerSecond + 120);
  const step = tickStep(pxPerSecond);
  const ticks = useMemo(() => {
    const out: number[] = [];
    for (let t = 0; t <= total + 0.001; t += step) out.push(Math.round(t * 1000) / 1000);
    return out;
  }, [total, step]);

  const beginScrub = useCallback((event: React.PointerEvent) => {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    const ruler = rulerRef.current;
    if (!ruler) return;
    const rect = ruler.getBoundingClientRect();
    const element = event.currentTarget as HTMLElement;
    element.setPointerCapture(event.pointerId);
    const at = (clientX: number) => Math.max(0, Math.min(total, (clientX - rect.left) / pxPerSecond));
    onSeek(at(event.clientX));
    const move = (ev: PointerEvent) => onSeek(at(ev.clientX));
    const end = () => {
      element.removeEventListener('pointermove', move);
      element.removeEventListener('pointerup', end);
      element.removeEventListener('pointercancel', end);
    };
    element.addEventListener('pointermove', move);
    element.addEventListener('pointerup', end);
    element.addEventListener('pointercancel', end);
  }, [onSeek, pxPerSecond, total]);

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
          拖动块移动 · 拖两端裁剪 · 点标尺定位播放头 · Delete 删除 · S 切分
        </span>
      </div>
      <div className="nle-tl-scroll">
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
              onPointerDown={beginScrub}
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
              <div className="nle-tl-row" key={trackId}>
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
                  className={`nle-tl-lane kind-${track.kind} ${track.hidden ? 'is-hidden' : ''}`}
                  style={{ width: laneWidth }}
                >
                  {(track.clips ?? []).map((clip, ci) => (
                    <ClipBlock
                      key={clip.id ?? `clip-${trackId}-${ci}`}
                      clip={clip}
                      track={track}
                      pxPerSecond={pxPerSecond}
                      selected={selected?.kind === 'clip' && selected.id === clip.id}
                      disabled={disabled === true}
                      onSelect={() => clip.id && onSelect({ kind: 'clip', id: clip.id, trackId })}
                      onApply={onApply}
                    />
                  ))}
                  {(track.overlays ?? []).map((overlay, oi) => (
                    <OverlayBlock
                      key={overlay.id ?? `ov-${trackId}-${oi}`}
                      overlay={overlay}
                      track={track}
                      pxPerSecond={pxPerSecond}
                      selected={selected?.kind === 'overlay' && selected.id === overlay.id}
                      disabled={disabled === true}
                      onSelect={() => overlay.id && onSelect({ kind: 'overlay', id: overlay.id, trackId })}
                      onApply={onApply}
                    />
                  ))}
                </div>
              </div>
            );
          })}
          {tracks.length === 0 && (
            <div className="nle-tl-empty muted">No tracks yet — add a video track to start.</div>
          )}
          <PlayheadLine store={playheadStore} pxPerSecond={pxPerSecond} />
        </div>
      </div>
    </div>
  );
}

// Re-export small helpers used by keyboard shortcuts in NlePage.
export { splitClipOp, removeClipOp, removeOverlayOp, duplicateClipOp };
export type { GoClip, GoOverlay };
