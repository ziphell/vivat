// Timeline snap arithmetic, aligned with the editor's snap.ts: every gesture snaps
// to the nearest target within a pixel threshold (0, the playhead, and the
// edges of other clips/overlays). Alt suspends snapping for one gesture.

export function nearestSnap(value: number, targets: readonly number[], threshold: number): number | null {
  let best: number | null = null;
  for (const target of targets) {
    const distance = Math.abs(value - target);
    if (distance > threshold) continue;
    if (best === null || distance < Math.abs(value - best)) best = target;
  }
  return best;
}

/** Snap either edge of one timed item; the closer edge wins. */
export function snapInterval(
  start: number,
  duration: number,
  targets: readonly number[],
  threshold: number,
): { start: number; guide: number | null } {
  const head = nearestSnap(start, targets, threshold);
  const tail = nearestSnap(start + duration, targets, threshold);
  if (head !== null && (tail === null || Math.abs(head - start) <= Math.abs(tail - (start + duration)))) {
    return { start: head, guide: head };
  }
  if (tail !== null) return { start: tail - duration, guide: tail };
  return { start, guide: null };
}


export function snapGroupMove(
  members: readonly { at: number; duration: number }[],
  delta: number,
  targets: readonly number[],
  threshold: number,
): { delta: number; guide: number | null } {
  let best: { correction: number; guide: number } | null = null;
  for (const member of members) {
    for (const edge of [member.at + delta, member.at + member.duration + delta]) {
      const line = nearestSnap(edge, targets, threshold);
      if (line === null) continue;
      const correction = line - edge;
      if (best === null || Math.abs(correction) < Math.abs(best.correction)) {
        best = { correction, guide: line };
      }
    }
  }
  return best ? { delta: delta + best.correction, guide: best.guide } : { delta, guide: null };
}
