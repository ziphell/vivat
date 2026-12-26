// Pure gesture → timeline op helpers shared by the NLE timeline view, the
// canvas stage and the inspector. Every mutation is expressed as an op for
// Go's POST /api/timeline/apply; nothing here mutates the document locally.

import type { GoClip, GoOverlay, GoTrack } from './types.ts';

export type Op = Record<string, unknown>;

export const MIN_CLIP_SECONDS = 0.05;

export const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

export function clipSpeed(clip: Pick<GoClip, 'speed'>): number {
  const speed = Number(clip.speed);
  return Number.isFinite(speed) && speed > 0 ? clamp(speed, 0.1, 100) : 1;
}

export function moveClipOp(clip: GoClip, at: number): Op {
  return { op: 'move_clip', id: clip.id, at: Math.max(0, roundTime(at)) };
}

export type TrimEdge = 'head' | 'tail';

/**
 * Trim one edge of a clip by a timeline delta (seconds). Positive grows the
 * clip outward, negative shrinks it. The head edge keeps the source window
 * anchored (in changes with speed, or not at all for a freeze frame).
 */
export function trimClipOp(clip: GoClip, edge: TrimEdge, delta: number): Op | null {
  if (!clip.id) return null;
  const id = clip.id;
  const at = Number(clip.at) || 0;
  const duration = Number(clip.for) || 0;
  const inPoint = Number(clip.in) || 0;
  const speed = clipSpeed(clip);
  if (edge === 'tail') {
    const nextDuration = Math.max(MIN_CLIP_SECONDS, duration + delta);
    if (Math.abs(nextDuration - duration) < 1e-6) return null;
    return { op: 'trim_clip', id, for: roundTime(nextDuration) };
  }
  // Head trim: moving the start right shrinks from the head and advances in;
  // moving it left grows the duration by pulling from available source before in.
  let d = delta;
  if (d < 0) {
    const roomBefore = clip.freeze ? at : Math.min(at, inPoint / speed);
    d = -Math.min(-d, Math.max(0, roomBefore));
  }
  if (d > 0) {
    d = Math.min(d, Math.max(0, duration - MIN_CLIP_SECONDS));
  }
  if (Math.abs(d) < 1e-6) return null;
  const nextAt = Math.max(0, at + d);
  const nextDuration = Math.max(MIN_CLIP_SECONDS, duration - d);
  const nextIn = clip.freeze ? inPoint : Math.max(0, inPoint + d * speed);
  return {
    op: 'trim_clip',
    id,
    at: roundTime(nextAt),
    in: roundTime(nextIn),
    for: roundTime(nextDuration),
  };
}

export function splitClipOp(clip: GoClip, at: number): Op | null {
  if (!clip.id) return null;
  const start = Number(clip.at) || 0;
  const end = start + (Number(clip.for) || 0);
  const time = roundTime(at);
  if (time <= start + 1e-4 || time >= end - 1e-4) return null;
  return { op: 'split_clip', id: clip.id, at: time };
}

export const removeClipOp = (clip: GoClip): Op | null =>
  clip.id ? { op: 'remove_clip', id: clip.id } : null;

export const duplicateClipOp = (clip: GoClip): Op | null =>
  clip.id ? { op: 'duplicate_clip', id: clip.id } : null;

export function updateOverlayOp(overlay: GoOverlay, patch: Record<string, unknown>): Op | null {
  if (!overlay.id) return null;
  return { op: 'update_overlay', id: overlay.id, ...patch };
}

export const moveOverlayOp = (overlay: GoOverlay, at: number): Op | null =>
  overlay.id ? { op: 'update_overlay', id: overlay.id, at: Math.max(0, roundTime(at)) } : null;

export function trimOverlayOp(overlay: GoOverlay, edge: TrimEdge, delta: number): Op | null {
  if (!overlay.id) return null;
  const at = Number(overlay.at) || 0;
  const duration = Number(overlay.for) || 0;
  if (edge === 'tail') {
    const nextDuration = Math.max(MIN_CLIP_SECONDS, duration + delta);
    if (Math.abs(nextDuration - duration) < 1e-6) return null;
    return { op: 'update_overlay', id: overlay.id, for: roundTime(nextDuration) };
  }
  const d = clamp(delta, -at, Math.max(0, duration - MIN_CLIP_SECONDS));
  if (Math.abs(d) < 1e-6) return null;
  return {
    op: 'update_overlay',
    id: overlay.id,
    at: roundTime(Math.max(0, at + d)),
    for: roundTime(Math.max(MIN_CLIP_SECONDS, duration - d)),
  };
}

export const removeOverlayOp = (overlay: GoOverlay): Op | null =>
  overlay.id ? { op: 'remove_overlay', id: overlay.id } : null;

export function setClipOpacityOp(clip: GoClip, opacity: number): Op | null {
  if (!clip.id) return null;
  return { op: 'set_opacity', id: clip.id, opacity: clamp(opacity, 0, 1) };
}

export function setClipSpeedOp(clip: GoClip, speed: number): Op | null {
  if (!clip.id) return null;
  return { op: 'set_speed', id: clip.id, speed: clamp(speed, 0.1, 100), ripple: false };
}

export function setClipTransformOp(clip: GoClip, patch: Record<string, unknown>): Op | null {
  if (!clip.id) return null;
  return { op: 'set_transform', id: clip.id, ...patch };
}

export function setClipAudioOp(clip: GoClip, patch: Record<string, unknown>): Op | null {
  if (!clip.id) return null;
  return { op: 'set_audio', id: clip.id, ...patch };
}

export function setClipAudioEffectOp(clip: GoClip, patch: Record<string, unknown>): Op | null {
  if (!clip.id) return null;
  return { op: 'set_audio_effect', id: clip.id, ...patch };
}

export function clearClipAudioEffectOp(clip: GoClip): Op | null {
  if (!clip.id) return null;
  return { op: 'set_audio_effect', id: clip.id, clear: true };
}

export function setClipFadeOp(clip: GoClip, fadeIn: number, fadeOut: number): Op | null {
  if (!clip.id) return null;
  return { op: 'set_fade', id: clip.id, fadeIn: Math.max(0, fadeIn), fadeOut: Math.max(0, fadeOut) };
}

export function setClipAudioTransitionOp(clip: GoClip, duration: number): Op | null {
  if (!clip.id) return null;
  if (duration <= 0) return { op: 'clear_audio_transition', id: clip.id };
  return { op: 'set_audio_transition', id: clip.id, kind: 'crossfade', duration: Math.max(0.05, duration) };
}

export function setTrackOp(track: GoTrack, patch: Record<string, unknown>): Op | null {
  if (!track.id) return null;
  return { op: 'set_track', trackId: track.id, ...patch };
}

export function setTrackAudioOp(track: GoTrack, patch: Record<string, unknown>): Op | null {
  if (!track.id) return null;
  return { op: 'set_track_audio', trackId: track.id, ...patch };
}

export const addTrackOp = (kind: string): Op => ({ op: 'add_track', kind });

export const moveTrackOp = (trackId: string, index: number): Op => ({ op: 'move_track', trackId, index });

export const removeTrackOp = (trackId: string): Op => ({ op: 'remove_track', trackId });

export function roundTime(value: number): number {
  const n = Number(value);
  if (!Number.isFinite(n)) return 0;
  return Math.round(n * 1000) / 1000;
}

export function clipLabel(clip: GoClip): string {
  const src = clip.src || 'clip';
  const base = src.split(/[\\/]/).pop() || src;
  return base.replace(/\?.*$/, '');
}

export function overlayLabel(ov: GoOverlay): string {
  if (ov.kind === 'shape') return ov.shape || 'shape';
  if (ov.kind === 'motion') return ov.componentId || 'motion';
  if (ov.kind === 'media') return (ov.src || 'media').split(/[\\/]/).pop() || 'media';
  const text = (ov.text || '').trim().replace(/\s+/g, ' ');
  if (text) return text.length > 22 ? `${text.slice(0, 22)}…` : text;
  return ov.kind;
}
