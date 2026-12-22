import { forwardRef, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState } from 'react';
import './nle.css';
import { get } from '../api';
import { JsonView } from '../components/JsonView';
import { errorText, useToast } from '../components/Toast';
import { AdvancedTimelineTools } from './AdvancedTimelineTools';
import { AgentSidebar } from './AgentSidebar';
import { Inspector } from './Inspector';
import { TimelineView } from './TimelineView';
import { findSelected, sameSelection, type NleSelection } from './selection.ts';
import { useTimelineDoc } from './useTimelineDoc.ts';
import { usePreviewEngine } from './usePreviewEngine.ts';
import { createPlayheadStore, PlayheadPreviewStage, PlayheadTimecode, type PlayheadStore } from './preview/playhead.tsx';
import {
  duplicateClipOp,
  removeClipOp,
  removeOverlayOp,
  splitClipOp,
  type Op,
} from './ops.ts';
import type { GoDocument } from './types.ts';
import type { ProjectContext } from '../project/types.ts';

const enc = (value: string) => encodeURIComponent(value);

export interface TimelineEditorProps {
  timelinePath: string;
  timelineId?: string;
  timelineTitle?: string;
  projectContext?: ProjectContext | null;
  onProjectChanged?: () => void;
  onRevisionChange?: (revision: number) => void;
  hideAgent?: boolean;
  onContextChange?: (context: { timelinePath: string; revision: number; selection: NleSelection | null; playheadStore: PlayheadStore }) => void;
}

export interface TimelineEditorHandle {
  applyOps: (ops: Op[], label?: string) => Promise<boolean>;
  getPlayhead: () => number;
  getDoc: () => GoDocument | null;
  refreshFromAgent: () => void;
}

interface EditorSession {
  playhead: number;
  selections: NleSelection[];
}

// Per-timeline UI state cached outside React so switching project tabs and
// unmounting the active editor keeps playhead + selection (undo/redo stacks are
// cached in useTimelineDoc).
const editorSessionCache = new Map<string, EditorSession>();

export const TimelineEditor = forwardRef<TimelineEditorHandle, TimelineEditorProps>(function TimelineEditor({
  timelinePath,
  timelineId,
  timelineTitle,
  projectContext,
  onProjectChanged,
  onRevisionChange,
  hideAgent,
  onContextChange,
}, ref) {
  const push = useToast();
  const initialSession = editorSessionCache.get(timelinePath);
  const [selections, setSelections] = useState<NleSelection[]>(() => initialSession?.selections ?? []);
  const selection = selections.length > 0 ? selections[selections.length - 1]! : null;
  const [playing, setPlaying] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [checkBusy, setCheckBusy] = useState(false);
  const [checkResult, setCheckResult] = useState<any>(null);
  const [checkOpen, setCheckOpen] = useState(false);
  const pendingBoxesRef = useRef<Map<string, { x: number; y: number; w: number; h: number }>>(new Map());

  const playheadStore = useMemo(() => createPlayheadStore(initialSession?.playhead ?? 0), [timelinePath]);
  const pointerDownRef = useRef(false);
  useEffect(() => {
    const down = () => { pointerDownRef.current = true; };
    const up = () => { pointerDownRef.current = false; };
    window.addEventListener('pointerdown', down, true);
    window.addEventListener('pointerup', up, true);
    window.addEventListener('pointercancel', up, true);
    window.addEventListener('blur', up);
    return () => {
      window.removeEventListener('pointerdown', down, true);
      window.removeEventListener('pointerup', up, true);
      window.removeEventListener('pointercancel', up, true);
      window.removeEventListener('blur', up);
    };
  }, []);
  const isUserInteracting = useCallback(() => {
    if (pointerDownRef.current) return true;
    const el = document.activeElement as HTMLElement | null;
    if (!el) return false;
    const tag = el.tagName;
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
  }, []);
  const state = useTimelineDoc(timelinePath, isUserInteracting);
  const {
    data,
    doc,
    revision,
    loading,
    busy,
    error,
    notice,
    canUndo,
    canRedo,
    refresh,
    applyOps,
    undo,
    redo,
    clearNotice,
  } = state;
  const engine = usePreviewEngine(doc, timelinePath, revision, playheadStore, playing, setPlaying);

  const docRef = useRef<GoDocument | null>(doc);
  docRef.current = doc;
  const selectionsRef = useRef<NleSelection[]>(selections);
  selectionsRef.current = selections;

  // Cache playhead/selection per timeline so project tab switching preserves them.
  useEffect(() => {
    const key = timelinePath;
    const update = () => {
      const current = editorSessionCache.get(key) ?? { playhead: playheadStore.get(), selections: selectionsRef.current };
      current.playhead = playheadStore.get();
      editorSessionCache.set(key, current);
    };
    update();
    return playheadStore.subscribe(update);
  }, [timelinePath, playheadStore]);

  useEffect(() => {
    const current = editorSessionCache.get(timelinePath) ?? { playhead: playheadStore.get(), selections: [] };
    current.selections = selections;
    editorSessionCache.set(timelinePath, current);
  }, [selections, timelinePath, playheadStore]);

  useEffect(() => {
    if (revision > 0) onRevisionChange?.(revision);
  }, [revision, timelinePath, onRevisionChange]);

  useEffect(() => {
    if (!doc || selections.length === 0) return;
    const kept = selections.filter((item) => findSelected(doc, item) !== null);
    if (kept.length !== selections.length) setSelections(kept);
  }, [doc, selections]);

  const handleSelect = useCallback((next: NleSelection | null, mode: 'replace' | 'toggle' = 'replace') => {
    if (!next) {
      setSelections([]);
      return;
    }
    if (mode === 'toggle') {
      setSelections((previous) => {
        const exists = previous.some((item) => sameSelection(item, next));
        if (exists) return previous.filter((item) => !sameSelection(item, next));
        if (next.kind === 'track') return [next];
        return [...previous.filter((item) => item.kind !== 'track'), next];
      });
    } else {
      setSelections([next]);
    }
  }, []);

  const apply = useCallback(async (ops: Op[], _label: string): Promise<boolean> => {
    try {
      const result = await applyOps(ops);
      return result !== null;
    } catch (e) {
      push(errorText(e), 'err');
      return false;
    }
  }, [applyOps, push]);

  const refreshFromAgent = useCallback(() => {
    onProjectChanged?.();
    void refresh({ external: true }).catch((e) => push(errorText(e), 'err'));
  }, [refresh, push, onProjectChanged]);

  useEffect(() => {
    onContextChange?.({ timelinePath, revision, selection, playheadStore });
  }, [onContextChange, timelinePath, revision, selection, playheadStore]);

  useImperativeHandle(ref, () => ({
    applyOps: (ops: Op[], label = 'edit') => apply(ops, label),
    getPlayhead: () => playheadStore.get(),
    getDoc: () => docRef.current,
    refreshFromAgent,
  }), [apply, playheadStore, refreshFromAgent]);

  const doUndo = useCallback(async () => {
    try {
      await undo();
    } catch (e) {
      push(errorText(e), 'err');
    }
  }, [undo, push]);

  const doRedo = useCallback(async () => {
    try {
      await redo();
    } catch (e) {
      push(errorText(e), 'err');
    }
  }, [redo, push]);

  const overlaySelectionFor = useCallback((id: string): NleSelection => {
    const track = docRef.current?.tracks.find((candidate) =>
      (candidate.overlays ?? []).some((overlay) => overlay.id === id),
    );
    return { kind: 'overlay', id, trackId: track?.id ?? '' };
  }, []);

  const selectOverlayFromStage = useCallback((id: string | null) => {
    if (!id) {
      setSelections([]);
      return;
    }
    handleSelect(overlaySelectionFor(id), 'replace');
  }, [handleSelect, overlaySelectionFor]);

  const toggleOverlayFromStage = useCallback((id: string) => {
    handleSelect(overlaySelectionFor(id), 'toggle');
  }, [handleSelect, overlaySelectionFor]);

  const handleOverlayBox = useCallback((id: string, box: { x: number; y: number; w: number; h: number }) => {
    pendingBoxesRef.current.set(id, box);
  }, []);

  const handleOverlayBoxEnd = useCallback(async (): Promise<boolean> => {
    const pending = [...pendingBoxesRef.current.entries()];
    pendingBoxesRef.current.clear();
    if (pending.length === 0) return true;
    const ops: Op[] = pending.map(([id, box]) => ({
      op: 'update_overlay',
      id,
      box: {
        x: Math.min(1, Math.max(0, box.x)),
        y: Math.min(1, Math.max(0, box.y)),
        w: Math.min(1, Math.max(0.01, box.w)),
        h: Math.min(1, Math.max(0.01, box.h)),
      },
    }));
    return apply(ops, ops.length > 1 ? 'move overlay boxes' : 'move overlay box');
  }, [apply]);

  const seekBy = useCallback((delta: number) => {
    const total = doc ? Math.max(0, durationOfGoDoc(doc)) : 0;
    const next = Math.max(0, Math.min(Math.max(total, 0.001), playheadStore.get() + delta));
    engine.seek(next);
  }, [doc, engine, playheadStore]);

  // Keyboard shortcuts: Space play, S split selected clip, Delete remove
  // selected clip/overlay, Ctrl/Cmd+Z undo, Ctrl/Cmd+Shift+Z redo, arrows seek.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (target) {
        const tag = target.tagName;
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable) return;
      }
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'z') {
        event.preventDefault();
        if (event.shiftKey) void doRedo();
        else void doUndo();
        return;
      }
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'y') {
        event.preventDefault();
        void doRedo();
        return;
      }
      const currentDoc = docRef.current;
      if (!currentDoc) return;
      if (event.code === 'Space') {
        event.preventDefault();
        setPlaying((value) => !value);
        return;
      }
      if (event.key === 'Home') {
        event.preventDefault();
        engine.seek(0);
        return;
      }
      if (event.key === 'End') {
        event.preventDefault();
        engine.seek(durationOfGoDoc(currentDoc));
        return;
      }
      if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
        event.preventDefault();
        const dir = event.key === 'ArrowLeft' ? -1 : 1;
        const fps = currentDoc.fps || 30;
        seekBy(dir * (event.shiftKey ? 1 : 1 / fps));
        return;
      }
      const sels = selectionsRef.current.filter((item) => item.kind !== 'track');
      if (sels.length === 0) return;
      if (event.key === 'Delete' || event.key === 'Backspace') {
        const ops: Op[] = [];
        for (const sel of sels) {
          if (sel.kind === 'clip') {
            const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
            const op = clip ? removeClipOp(clip) : null;
            if (op) ops.push(op);
          } else {
            const overlay = currentDoc.tracks.flatMap((track) => track.overlays ?? []).find((item) => item.id === sel.id);
            const op = overlay ? removeOverlayOp(overlay) : null;
            if (op) ops.push(op);
          }
        }
        if (ops.length > 0) {
          event.preventDefault();
          void apply(ops, sels.length > 1 ? 'remove selection' : 'remove item').then((ok) => ok && setSelections([]));
        }
        return;
      }
      if (event.key.toLowerCase() === 's' && !event.ctrlKey && !event.metaKey && !event.altKey) {
        const at = playheadStore.get();
        const ops: Op[] = [];
        for (const sel of sels) {
          if (sel.kind !== 'clip') continue;
          const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
          const op = clip ? splitClipOp(clip, at) : null;
          if (op) ops.push(op);
        }
        if (ops.length > 0) {
          event.preventDefault();
          void apply(ops, ops.length > 1 ? 'split clips' : 'split clip');
        }
      }
      if (event.key.toLowerCase() === 'd' && (event.ctrlKey || event.metaKey)) {
        const ops: Op[] = [];
        for (const sel of sels) {
          if (sel.kind !== 'clip') continue;
          const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
          const op = clip ? duplicateClipOp(clip) : null;
          if (op) ops.push(op);
        }
        if (ops.length > 0) {
          event.preventDefault();
          void apply(ops, ops.length > 1 ? 'duplicate clips' : 'duplicate clip');
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [apply, doRedo, doUndo, engine, playheadStore, seekBy]);

  const doCheck = useCallback(async () => {
    const path = timelinePath.trim();
    if (!path) return;
    setCheckBusy(true);
    try {
      const result = await get('/api/timeline/check?path=' + enc(path));
      setCheckResult(result);
      setCheckOpen(true);
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setCheckBusy(false);
    }
  }, [timelinePath, push]);

  const total = doc ? durationOfGoDoc(doc) : 0;
  const fps = doc?.fps || 30;

  return (
    <div className="nle-page">
      <div className="nle-topbar">
        <div className="nle-editor-identity">
          {projectContext ? (
            <>
              <span className="badge brand">{projectContext.name}</span>
              <span className="nle-editor-timeline">{timelineTitle || timelineId || 'Timeline'}</span>
              {timelineId && <code className="nle-editor-id">{timelineId}</code>}
            </>
          ) : (
            <span className="nle-editor-timeline">Timeline</span>
          )}
        </div>
        <div className="nle-topbar-meta">
          {data?.path && (
            <span className="badge" title={data.path}>
              rev {revision}
            </span>
          )}
          {loading && <span className="badge warn">loading…</span>}
          {busy && <span className="badge warn">writing…</span>}
          {error && <span className="badge err" title={error}>error</span>}
        </div>
        <div className="nle-topbar-actions">
          <button type="button" className="sm" disabled={!canUndo || busy} onClick={() => void doUndo()} title="Undo (Ctrl/Cmd+Z)">
            ↶ Undo
          </button>
          <button type="button" className="sm" disabled={!canRedo || busy} onClick={() => void doRedo()} title="Redo (Ctrl/Cmd+Shift+Z)">
            ↷ Redo
          </button>
          <button type="button" className="sm" disabled={!doc || checkBusy} onClick={() => void doCheck()}>
            {checkBusy ? 'Checking…' : 'Check'}
          </button>
          <button
            type="button"
            className="sm"
            disabled={!doc}
            onClick={() => {
              setAdvancedOpen(true);
              const node = document.querySelector('.nle-advanced');
              node?.scrollIntoView({ behavior: 'smooth', block: 'start' });
            }}
          >
            Advanced / Export
          </button>
        </div>
      </div>

      {(error || notice || engine.fontWarning || engine.renderError || engine.warnings.length > 0) && (
        <div className="nle-banners">
          {error && <div className="nle-banner err">{error}</div>}
          {notice && (
            <div className="nle-banner info">
              <span>{notice}</span>
              <button type="button" className="sm ghost" onClick={clearNotice}>✕</button>
            </div>
          )}
          {engine.fontWarning && <div className="nle-banner warn">字体：{engine.fontWarning}</div>}
          {engine.renderError && <div className="nle-banner err">预览：{engine.renderError}</div>}
          {engine.warnings.length > 0 && (
            <div className="nle-banner warn nle-warnings">
              <span>{engine.warnings.join('；')}</span>
              <button type="button" className="sm ghost" onClick={engine.dismissWarnings}>✕</button>
            </div>
          )}
        </div>
      )}
      {checkOpen && checkResult && (
        <div className="nle-check-panel card">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <strong>Timeline check</strong>
            <button type="button" className="sm ghost" onClick={() => setCheckOpen(false)}>✕</button>
          </div>
          <JsonView value={checkResult} />
        </div>
      )}

          <div className={`nle-workspace${hideAgent ? ' no-side' : ''}`}>
            <div className="nle-main-col">
              <div className="nle-top-row">
                <div className="nle-preview-pane card">
                  <div className="nle-preview-head">
                    <div className="row gap-sm">
                      <button
                        type="button"
                        className="primary sm"
                        disabled={!engine.editDoc}
                        onClick={() => setPlaying((value) => !value)}
                        title="Play/Pause (Space)"
                      >
                        {playing ? '⏸' : '▶'}
                      </button>
                      <PlayheadTimecode playhead={playheadStore} fps={fps} className="nle-timecode" />
                      <span className="muted">/ {total.toFixed(2)}s</span>
                    </div>
                    <div className="row gap-sm">
                      {engine.editDoc && (
                        <span className="muted">
                          {engine.editDoc.settings.width}×{engine.editDoc.settings.height} @ {engine.editDoc.settings.frameRate}fps
                        </span>
                      )}
                      {doc?.name && <span className="badge">{doc.name}</span>}
                    </div>
                  </div>
                  <div className="nle-preview-stage">
                    {engine.editDoc ? (
                      <PlayheadPreviewStage
                        playhead={playheadStore}
                        doc={engine.editDoc}
                        playing={playing}
                        urlOf={engine.urlOf}
                        selectedOverlay={selection?.kind === 'overlay' ? selection.id : null}
                        selectedOverlays={selections.filter((item) => item.kind === 'overlay').map((item) => item.id)}
                        onSelectOverlay={selectOverlayFromStage}
                        onToggleOverlay={toggleOverlayFromStage}
                        motionOf={engine.motionOf}
                        fontFamilyOf={engine.fontFamilyOf}
                        onRenderError={engine.setRenderError}
                        onOverlayBox={handleOverlayBox}
                        onOverlayBoxEnd={handleOverlayBoxEnd}
                        onOverlayDragCancel={() => { pendingBoxesRef.current.clear(); }}
                        snap
                      />
                    ) : (
                      <div className="muted nle-preview-placeholder">
                        {loading ? 'Loading timeline…' : 'No document loaded'}
                      </div>
                    )}
                  </div>
                </div>
                <div className="nle-inspector-pane card">
                  <Inspector
                    doc={doc ?? { width: 1920, height: 1080, tracks: [] }}
                    selected={findSelected(doc, selection)}
                    selection={selection}
                    onApply={apply}
                    disabled={busy || !doc}
                  />
                </div>
              </div>

              {doc ? (
                <TimelineView
                  doc={doc}
                  playheadStore={playheadStore}
                  selections={selections}
                  onSelect={handleSelect}
                  onSeek={engine.seek}
                  onApply={apply}
                  disabled={busy}
                  playing={playing}
                />
              ) : (
                <div className="card nle-timeline-empty muted">
                  {loading ? 'Loading timeline…' : 'Open a timeline to start editing.'}
                </div>
              )}
            </div>

            {!hideAgent && (
              <div className="nle-side-col">
                <AgentSidebar
                  timelinePath={timelinePath}
                  timelineId={timelineId}
                  timelineTitle={timelineTitle}
                  projectContext={projectContext}
                  revision={revision}
                  selection={selection}
                  playheadStore={playheadStore}
                  onTimelineChanged={refreshFromAgent}
                />
              </div>
            )}
          </div>

          <details
            className="nle-advanced card"
            open={advancedOpen}
            onToggle={(event) => setAdvancedOpen((event.currentTarget as HTMLDetailsElement).open)}
          >
            <summary>Advanced · Raw ops / State / Snapshot / Storyboard / Export</summary>
            <AdvancedTimelineTools key={timelinePath} timelinePath={timelinePath} />
          </details>
    </div>
  );
});

function durationOfGoDoc(doc: GoDocument): number {
  let end = 0;
  for (const track of doc.tracks ?? []) {
    for (const clip of track.clips ?? []) end = Math.max(end, (clip.at || 0) + (clip.for || 0));
    for (const overlay of track.overlays ?? []) end = Math.max(end, (overlay.at || 0) + (overlay.for || 0));
  }
  return end;
}
