// Read-only adapter from vivat's Go Document JSON into the EditDocument
// shape the canvas compositor / preview stage paints.
//
// This is intentionally one-way: the browser never writes EditDocument or
// TLML. Every mutation goes through Go ops/restore; after a write we rebuild
// the preview document from the new Go Document.

import { normalizeDocument, type EditDocument, type EditTrack, type TrackKind } from './timeline/document.ts';
import type {
  GoClip,
  GoDocument,
  GoMask,
  GoOverlay,
  GoTrack,
} from './types.ts';

const obj = (value: unknown): Record<string, any> | undefined =>
  value && typeof value === 'object' && !Array.isArray(value) ? (value as Record<string, any>) : undefined;

const num = (value: unknown): number | undefined => {
  const n = Number(value);
  return Number.isFinite(n) ? n : undefined;
};

const str = (value: unknown): string | undefined => {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed === '' ? undefined : trimmed;
};

function normalizeTrackKind(kind: string): TrackKind {
  switch (kind) {
    case 'audio':
    case 'caption':
    case 'text':
    case 'graphics':
      return kind;
    case 'image':
    case 'video':
    default:
      return 'video';
  }
}

function mapTransform(raw: unknown): Record<string, unknown> | undefined {
  const m = obj(raw);
  if (!m) return undefined;
  const out: Record<string, unknown> = {};
  for (const key of ['x', 'y', 'scale', 'rotation', 'radius'] as const) {
    const value = num(m[key]);
    if (value !== undefined) out[key] = value;
  }
  if (m.flipX === true) out.flipX = true;
  return Object.keys(out).length > 0 ? out : undefined;
}

function mapCrop(raw: unknown): Record<string, unknown> | undefined {
  const m = obj(raw);
  if (!m) return undefined;
  const out: Record<string, unknown> = {};
  for (const key of ['x', 'y', 'w', 'h'] as const) {
    const value = num(m[key]);
    if (value !== undefined) out[key] = value;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

function mapClip(clip: GoClip, index: number): Record<string, unknown> {
  const out: Record<string, unknown> = {
    id: str(clip.id) ?? `clip-${index + 1}`,
    src: clip.src,
    start: num(clip.at) ?? 0,
    in: num(clip.in) ?? 0,
    duration: num(clip.for) ?? 0,
  };
  if (clip.takes?.length) out.takes = clip.takes;
  if (clip.markers?.length) {
    out.markers = clip.markers.map((marker, markerIndex) => ({
      id: str(marker.id) ?? `cm-${index + 1}-${markerIndex + 1}`,
      time: num(marker.time) ?? 0,
      ...(marker.duration && marker.duration > 0 ? { duration: marker.duration } : {}),
      ...(marker.name ? { name: marker.name } : {}),
      ...(marker.comment ? { comment: marker.comment } : {}),
      ...(marker.color ? { color: marker.color } : {}),
    }));
  }
  if (clip.blendMode) out.blendMode = clip.blendMode;
  const generation = obj(clip.generation);
  if (generation) {
    const mapped: Record<string, unknown> = {};
    if (str(generation.model)) mapped.model = str(generation.model);
    if (str(generation.prompt)) mapped.prompt = str(generation.prompt);
    const params = obj(generation.params);
    if (params) mapped.params = params;
    if (Array.isArray(generation.references)) mapped.references = generation.references;
    if (Object.keys(mapped).length > 0) out.generation = mapped;
  }
  if (clip.speed !== undefined && clip.speed !== null) out.speed = clip.speed;
  if (clip.freeze === true) out.freeze = true;
  if (clip.volume !== undefined) out.volume = clip.volume;
  if (clip.muted === true) out.muted = true;
  if (clip.fade) out.fade = { fadeIn: num(clip.fade.fadeIn) ?? 0, fadeOut: num(clip.fade.fadeOut) ?? 0 };
  if (clip.automation?.length) {
    out.automation = clip.automation.map((point) => ({ time: num(point.time) ?? 0, value: num(point.value) ?? 1 }));
  }
  if (clip.ducking) {
    out.ducking = {
      sourceTrackId: clip.ducking.sourceTrackId,
      threshold: clip.ducking.threshold,
      reduction: clip.ducking.reduction,
      attack: clip.ducking.attack,
      release: clip.ducking.release,
      holdTime: clip.ducking.holdTime,
    };
  }
  const transform = mapTransform(clip.transform);
  if (transform) out.transform = transform;
  const crop = mapCrop(clip.crop);
  if (crop) out.crop = crop;
  if (clip.fit === 'cover' || clip.fit === 'contain' || clip.fit === 'fill') out.fit = clip.fit;
  if (clip.opacity !== undefined) out.opacity = clip.opacity;
  const effect = obj(clip.effect);
  if (effect) out.effect = effect;
  const audioEffect = obj(clip.audioEffect);
  if (audioEffect) out.audioEffect = audioEffect;
  const transition = obj(clip.transition);
  if (transition && str(transition.kind)) {
    out.transition = { kind: transition.kind, duration: num(transition.duration) ?? 0.3 };
  }
  const audioTransition = obj(clip.audioTransition);
  if (audioTransition && str(audioTransition.kind)) {
    out.audioTransition = { kind: audioTransition.kind, duration: num(audioTransition.duration) ?? 0.5 };
  }
  if (clip.keyframes?.length) {
    out.keyframes = clip.keyframes.map((frame) => {
      const transformRaw = obj(frame.transform) ?? frame;
      return {
        time: num(frame.time) ?? 0,
        transform: mapTransform(transformRaw) ?? {},
        ...(frame.opacity !== undefined ? { opacity: num(frame.opacity) } : {}),
        ...(str(frame.easing) ? { easing: frame.easing } : {}),
      };
    });
  }
  return out;
}

function mapOverlay(ov: GoOverlay, index: number): Record<string, unknown> {
  const out: Record<string, unknown> = {
    id: str(ov.id) ?? `ov-${index + 1}`,
    kind: ov.kind,
    start: num(ov.at) ?? 0,
    duration: num(ov.for) ?? 0,
  };
  if (ov.text !== undefined) out.text = ov.text;
  if (ov.src) out.src = ov.src;
  if (ov.componentId) out.componentId = ov.componentId;
  if (ov.componentVersion && ov.componentVersion > 0) out.componentVersion = ov.componentVersion;
  const params = obj(ov.params);
  if (params && Object.keys(params).length > 0) out.params = params;
  if (ov.seed !== undefined && ov.seed !== null) out.seed = ov.seed;
  if (ov.in !== undefined && ov.in > 0) out.in = ov.in;
  if (ov.box) out.box = { x: ov.box.x, y: ov.box.y, w: ov.box.w, h: ov.box.h };
  if (ov.preset) out.preset = ov.preset;
  const style = obj(ov.style);
  if (style && Object.keys(style).length > 0) out.style = style;
  if (ov.opacity !== undefined) out.opacity = ov.opacity;
  if (ov.blendMode) out.blendMode = ov.blendMode;
  if (ov.volume !== undefined) out.volume = ov.volume;
  if (ov.muted !== undefined) out.muted = ov.muted;
  const animation = obj(ov.animation);
  if (animation && str(animation.preset)) {
    out.animation = {
      preset: animation.preset,
      ...(animation.inDuration !== undefined ? { inDuration: num(animation.inDuration) } : {}),
      ...(animation.outDuration !== undefined ? { outDuration: num(animation.outDuration) } : {}),
      ...(animation.delay !== undefined ? { delay: num(animation.delay) } : {}),
      ...(animation.easing !== undefined ? { easing: str(animation.easing) } : {}),
      ...(animation.distance !== undefined ? { distance: num(animation.distance) } : {}),
      ...(animation.loop !== undefined ? { loop: str(animation.loop) } : {}),
      ...(animation.loopPeriod !== undefined ? { loopPeriod: num(animation.loopPeriod) } : {}),
    };
  }
  if (Array.isArray(ov.keyframes) && ov.keyframes.length > 0) out.keyframes = ov.keyframes;
  const frame = obj(ov.frame);
  if (frame && num(frame.width) && num(frame.width)! > 0) {
    out.frame = {
      width: num(frame.width),
      color: str(frame.color) ?? '#ffffff',
      ...(frame.radius !== undefined ? { radius: num(frame.radius) } : {}),
    };
  }
  if (ov.shape) out.shape = ov.shape;
  if (ov.fill) out.fill = ov.fill;
  const gradient = obj(ov.gradient);
  if (gradient) out.gradient = gradient;
  const stroke = obj(ov.stroke);
  if (stroke) out.stroke = stroke;
  if (ov.radius !== undefined) out.radius = ov.radius;
  if (ov.rotate !== undefined) out.rotate = ov.rotate;
  return out;
}

function mapTrack(track: GoTrack, index: number): Record<string, unknown> {
  const kind = normalizeTrackKind(track.kind);
  const out: Record<string, unknown> = {
    id: str(track.id) ?? `${kind}-${index + 1}`,
    kind,
    clips: (track.clips ?? []).map(mapClip),
    items: (track.overlays ?? []).map(mapOverlay),
  };
  if (track.language) out.language = track.language;
  const style = obj(track.style);
  if (style && Object.keys(style).length > 0) out.style = style;
  if (track.muted === true) out.muted = true;
  if (track.solo === true) out.solo = true;
  if (track.volume !== undefined) out.volume = track.volume;
  if (track.fade) out.fade = { fadeIn: num(track.fade.fadeIn) ?? 0, fadeOut: num(track.fade.fadeOut) ?? 0 };
  if (track.locked === true) out.locked = true;
  if (track.hidden === true) out.hidden = true;
  return out;
}

function mapMask(mask: GoMask): Record<string, unknown> {
  return {
    id: mask.id,
    clipId: mask.clipId,
    shape: mask.shape,
    x: mask.x,
    y: mask.y,
    width: mask.w,
    height: mask.h,
    ...(mask.points?.length ? { points: mask.points } : {}),
    feather: mask.feather ?? 0,
    expansion: mask.expansion ?? 0,
    combine: mask.combine ?? (mask.inverted === true ? 'subtract' : 'add'),
    inverted: mask.inverted === true,
    opacity: mask.opacity ?? 1,
    ...(mask.keyframes?.length ? { keyframes: mask.keyframes } : {}),
  };
}

/** Convert Go Document JSON into the normalized EditDocument the preview paints. */
export function goDocumentToEditDocument(go: GoDocument, fallbackName = 'timeline'): EditDocument {
  const raw: Record<string, unknown> = {
    schemaVersion: 3,
    revision: num(go.revision) ?? 0,
    name: str(go.name) ?? fallbackName,
    settings: {
      width: num(go.width) || 1920,
      height: num(go.height) || 1080,
      frameRate: num(go.fps) || 30,
      ...(go.masterFade
        ? { masterFade: { fadeIn: num(go.masterFade.fadeIn) ?? 0, fadeOut: num(go.masterFade.fadeOut) ?? 0 } }
        : {}),
    },
    tracks: (go.tracks ?? []).map(mapTrack),
    ...(go.markers?.length
      ? { markers: go.markers.map((marker) => ({ id: marker.id, time: num(marker.at) ?? 0, ...(marker.name ? { name: marker.name } : {}) })) }
      : {}),
    ...(go.masks?.length ? { masks: go.masks.map(mapMask) } : {}),
    ...(go.cover ? { cover: go.cover } : {}),
  };
  return normalizeDocument(raw, fallbackName) as EditDocument;
}

/** Convenience for callers that only need the track list type. */
export type PreviewTrack = EditTrack;
