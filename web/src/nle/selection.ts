export type NleSelection =
  | { kind: 'clip'; id: string; trackId: string }
  | { kind: 'overlay'; id: string; trackId: string }
  | { kind: 'track'; id: string };

export type SelectedEntity =
  | { type: 'clip'; clip: import('./types.ts').GoClip; track: import('./types.ts').GoTrack }
  | { type: 'overlay'; overlay: import('./types.ts').GoOverlay; track: import('./types.ts').GoTrack }
  | { type: 'track'; track: import('./types.ts').GoTrack };

export function findSelected(
  doc: import('./types.ts').GoDocument | null,
  selection: NleSelection | null,
): SelectedEntity | null {
  if (!doc || !selection) return null;
  for (const track of doc.tracks) {
    const trackId = track.id ?? '';
    if (selection.kind === 'track') {
      if (trackId === selection.id) return { type: 'track', track };
      continue;
    }
    if (selection.kind === 'clip') {
      const clip = (track.clips ?? []).find((candidate) => candidate.id === selection.id);
      if (clip) return { type: 'clip', clip, track };
    } else {
      const overlay = (track.overlays ?? []).find((candidate) => candidate.id === selection.id);
      if (overlay) return { type: 'overlay', overlay, track };
    }
  }
  return null;
}

export function selectionKey(selection: NleSelection): string {
  return selection.kind === 'track' ? `track:${selection.id}` : `${selection.kind}:${selection.id}`;
}

export function sameSelection(a: NleSelection | null, b: NleSelection | null): boolean {
  if (!a || !b) return a === b;
  if (a.kind !== b.kind || a.id !== b.id) return false;
  return a.kind === 'track' || (b.kind !== 'track' && a.trackId === b.trackId);
}

export interface MovableSelectionItem {
  kind: 'clip' | 'overlay';
  id: string;
  at: number;
  duration: number;
  trackId: string;
}

export function selectedMovables(doc: import('./types.ts').GoDocument | null, selections: NleSelection[]): MovableSelectionItem[] {
  if (!doc) return [];
  const out: MovableSelectionItem[] = [];
  for (const selection of selections) {
    if (selection.kind === 'track') continue;
    const track = doc.tracks.find((candidate) =>
      selection.kind === 'clip'
        ? (candidate.clips ?? []).some((clip) => clip.id === selection.id)
        : (candidate.overlays ?? []).some((overlay) => overlay.id === selection.id),
    );
    if (!track || !track.id) continue;
    if (selection.kind === 'clip') {
      const clip = (track.clips ?? []).find((candidate) => candidate.id === selection.id);
      if (clip) out.push({ kind: 'clip', id: selection.id, at: clip.at || 0, duration: clip.for || 0, trackId: track.id });
    } else {
      const overlay = (track.overlays ?? []).find((candidate) => candidate.id === selection.id);
      if (overlay) out.push({ kind: 'overlay', id: selection.id, at: overlay.at || 0, duration: overlay.for || 0, trackId: track.id });
    }
  }
  return out;
}
