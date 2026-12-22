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
