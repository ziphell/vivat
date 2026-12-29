// JSON shapes returned by vivat's Go timeline package (/api/timeline/doc).
// Field names mirror the Go struct tags in internal/timeline/timeline.go.

export type GoTrackKind = 'video' | 'audio' | 'image' | 'caption' | 'text' | 'graphics';

export type GoOverlayKind = 'caption' | 'text' | 'media' | 'motion' | 'shape';

export interface GoBox {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface GoClipMarker {
  id: string;
  time: number;
  duration?: number;
  name?: string;
  comment?: string;
  color?: string;
}

export interface GoFade {
  fadeIn: number;
  fadeOut: number;
}

export interface GoVolumePoint {
  time: number;
  value: number;
}

export interface GoDuckingSettings {
  sourceTrackId: string;
  threshold: number;
  reduction: number;
  attack: number;
  release: number;
  holdTime: number;
}

export interface GoClip {
  id?: string;
  src: string;
  takes?: string[];
  markers?: GoClipMarker[];
  blendMode?: string;
  generation?: Record<string, any>;
  at: number;
  in?: number;
  for: number;
  speed?: number;
  freeze?: boolean;
  volume?: number;
  muted?: boolean;
  fade?: GoFade;
  automation?: GoVolumePoint[];
  ducking?: GoDuckingSettings;
  transform?: Record<string, any>;
  crop?: Record<string, any>;
  fit?: string;
  opacity?: number;
  effect?: Record<string, any>;
  audioEffect?: Record<string, any>;
  transition?: Record<string, any>;
  audioTransition?: Record<string, any>;
  keyframes?: Record<string, any>[];
}

export interface GoOverlay {
  id?: string;
  kind: GoOverlayKind;
  text?: string;
  src?: string;
  at: number;
  for: number;
  in?: number;
  box?: GoBox;
  preset?: string;
  style?: Record<string, any>;
  opacity?: number;
  blendMode?: string;
  volume?: number;
  muted?: boolean;
  animation?: Record<string, any>;
  keyframes?: Record<string, any>[];
  frame?: Record<string, any>;
  componentId?: string;
  componentVersion?: number;
  params?: Record<string, any>;
  seed?: number;
  shape?: string;
  fill?: string;
  gradient?: Record<string, any>;
  stroke?: Record<string, any>;
  radius?: number;
  rotate?: number;
}

export interface GoTrack {
  id?: string;
  kind: GoTrackKind;
  language?: string;
  style?: Record<string, any>;
  muted?: boolean;
  solo?: boolean;
  volume?: number;
  fade?: GoFade;
  locked?: boolean;
  hidden?: boolean;
  clips?: GoClip[];
  overlays?: GoOverlay[];
}

export interface GoMarker {
  id: string;
  at: number;
  name?: string;
}

export interface GoMaskPoint {
  x: number;
  y: number;
}

export interface GoMask {
  id: string;
  clipId: string;
  shape: string;
  x: number;
  y: number;
  w: number;
  h: number;
  points?: GoMaskPoint[];
  feather?: number;
  expansion?: number;
  combine?: string;
  inverted?: boolean;
  opacity: number;
  keyframes?: Record<string, any>[];
}

export interface GoDocument {
  version?: number;
  name?: string;
  width: number;
  height: number;
  fps?: number;
  revision?: number;
  cover?: string;
  masterFade?: GoFade;
  tracks: GoTrack[];
  markers?: GoMarker[];
  masks?: GoMask[];
}

export interface TimelineDocResponse {
  ok: boolean;
  path: string;
  dir: string;
  revision: number;
  warnings?: string[];
  doc: GoDocument;
}

export interface TimelineApplyResponse {
  ok: boolean;
  path: string;
  applied: number;
  notes?: string[];
  previousRevision?: number;
  revision: number;
  dryRun?: boolean;
  written?: boolean;
  changed?: boolean;
  diff?: string;
  warnings?: string[];
  /** The written document (newer daemons); older ones omit it. */
  doc?: GoDocument;
}

export interface TimelineRestoreResponse {
  ok: boolean;
  path: string;
  previousRevision?: number;
  revision: number;
  written: boolean;
  changed: boolean;
  diff?: string;
  /** The written document (newer daemons); older ones omit it. */
  doc?: GoDocument;
}
