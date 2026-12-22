import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import './nle.css';
import { get } from '../api';
import { JsonView } from '../components/JsonView';
import { errorText, useToast } from '../components/Toast';
import { AdvancedTimelineTools } from './AdvancedTimelineTools';
import { AgentSidebar } from './AgentSidebar';
import { Inspector } from './Inspector';
import { TimelineView } from './TimelineView';
import { findSelected, type NleSelection } from './selection.ts';
import { useTimelineDoc } from './useTimelineDoc.ts';
import { usePreviewEngine } from './usePreviewEngine.ts';
import { createPlayheadStore, PlayheadPreviewStage, PlayheadTimecode } from './preview/playhead.tsx';
import {
  duplicateClipOp,
  removeClipOp,
  removeOverlayOp,
  splitClipOp,
  type Op,
} from './ops.ts';
import type { GoDocument } from './types.ts';

const enc = (value: string) => encodeURIComponent(value);

export default function NlePage() {
  const push = useToast();
  const [pathDraft, setPathDraft] = useState(() => {
    try {
      return localStorage.getItem('vivat.timelinePath') || '';
    } catch {
      return '';
    }
  });
  const [openPath, setOpenPath] = useState(pathDraft.trim());
  const [selection, setSelection] = useState<NleSelection | null>(null);
  const [playing, setPlaying] = useState(false);
  const [advancedOpen, setAdvancedOpen] = useState(false);
  const [checkBusy, setCheckBusy] = useState(false);
  const [checkResult, setCheckResult] = useState<any>(null);
  const [checkOpen, setCheckOpen] = useState(false);
  const pendingBoxRef = useRef<{ id: string; box: { x: number; y: number; w: number; h: number } } | null>(null);

  const playheadStore = useMemo(() => createPlayheadStore(0), []);
  const state = useTimelineDoc(openPath);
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
  const engine = usePreviewEngine(doc, openPath, revision, playheadStore, playing, setPlaying);

  const docRef = useRef<GoDocument | null>(doc);
  docRef.current = doc;
  const selectionRef = useRef<NleSelection | null>(selection);
  selectionRef.current = selection;

  // Open the timeline: remember the path and reset selection/transport.
  const openTimeline = useCallback((raw?: string) => {
    const next = (raw ?? pathDraft).trim();
    if (!next) {
      push('enter a timeline path first (directory holding index.tlml.html, or the file itself)', 'err');
      return;
    }
    setPathDraft(next);
    setOpenPath(next);
    setSelection(null);
    setPlaying(false);
    playheadStore.set(0);
    setCheckResult(null);
    setCheckOpen(false);
    try {
      localStorage.setItem('vivat.timelinePath', next);
    } catch {
      /* ignore */
    }
    if (next === openPath) void refresh();
  }, [pathDraft, openPath, push, refresh, playheadStore]);

  useEffect(() => {
    if (doc && selection && !findSelected(doc, selection)) setSelection(null);
  }, [doc, selection]);

  const apply = useCallback(async (ops: Op[], _label: string): Promise<boolean> => {
    try {
      const result = await applyOps(ops);
      return result !== null;
    } catch (e) {
      push(errorText(e), 'err');
      return false;
    }
  }, [applyOps, push]);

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

  const refreshFromAgent = useCallback(() => {
    void refresh({ external: true }).catch((e) => push(errorText(e), 'err'));
  }, [refresh, push]);

  const selectOverlayFromStage = useCallback((id: string | null) => {
    if (!id) {
      setSelection(null);
      return;
    }
    const track = docRef.current?.tracks.find((candidate) =>
      (candidate.overlays ?? []).some((overlay) => overlay.id === id),
    );
    setSelection({ kind: 'overlay', id, trackId: track?.id ?? '' });
  }, []);

  const handleOverlayBox = useCallback((id: string, box: { x: number; y: number; w: number; h: number }) => {
    pendingBoxRef.current = { id, box };
  }, []);

  const handleOverlayBoxEnd = useCallback(async (): Promise<boolean> => {
    const pending = pendingBoxRef.current;
    pendingBoxRef.current = null;
    if (!pending) return true;
    return apply(
      [{
        op: 'update_overlay',
        id: pending.id,
        box: {
          x: Math.min(1, Math.max(0, pending.box.x)),
          y: Math.min(1, Math.max(0, pending.box.y)),
          w: Math.min(1, Math.max(0.01, pending.box.w)),
          h: Math.min(1, Math.max(0.01, pending.box.h)),
        },
      }],
      'move overlay box',
    );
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
      if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
        event.preventDefault();
        const dir = event.key === 'ArrowLeft' ? -1 : 1;
        const fps = currentDoc.fps || 30;
        seekBy(dir * (event.shiftKey ? 1 : 1 / fps));
        return;
      }
      const sel = selectionRef.current;
      if (!sel || sel.kind === 'track') return;
      if (event.key === 'Delete' || event.key === 'Backspace') {
        if (sel.kind === 'clip') {
          const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
          const op = clip ? removeClipOp(clip) : null;
          if (op) {
            event.preventDefault();
            void apply([op], 'remove clip').then((ok) => ok && setSelection(null));
          }
        } else {
          const overlay = currentDoc.tracks.flatMap((track) => track.overlays ?? []).find((item) => item.id === sel.id);
          const op = overlay ? removeOverlayOp(overlay) : null;
          if (op) {
            event.preventDefault();
            void apply([op], 'remove overlay').then((ok) => ok && setSelection(null));
          }
        }
        return;
      }
      if (event.key.toLowerCase() === 's' && !event.ctrlKey && !event.metaKey && !event.altKey) {
        if (sel.kind !== 'clip') return;
        const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
        if (!clip) return;
        const op = splitClipOp(clip, playheadStore.get());
        if (op) {
          event.preventDefault();
          void apply([op], 'split clip');
        }
      }
      if (event.key.toLowerCase() === 'd' && (event.ctrlKey || event.metaKey)) {
        if (sel.kind !== 'clip') return;
        const clip = currentDoc.tracks.flatMap((track) => track.clips ?? []).find((item) => item.id === sel.id);
        const op = clip ? duplicateClipOp(clip) : null;
        if (op) {
          event.preventDefault();
          void apply([op], 'duplicate clip');
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [apply, doRedo, doUndo, engine, playheadStore, seekBy]);

  const doCheck = useCallback(async () => {
    const path = openPath.trim();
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
  }, [openPath, push]);

  const total = doc ? durationOfGoDoc(doc) : 0;
  const fps = doc?.fps || 30;

  return (
    <div className="nle-page">
      <div className="nle-topbar">
        <div className="nle-path-field">
          <input
            value={pathDraft}
            onChange={(e) => setPathDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') openTimeline();
            }}
            placeholder="C:\path\to\cut   or   ./cut/index.tlml.html"
            title="Timeline path (directory holding index.tlml.html, or the file itself)"
          />
          <button type="button" className="primary sm" onClick={() => openTimeline()}>Open</button>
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

      {!openPath.trim() && (
        <div className="nle-empty">
          <h2>WebUI NLE</h2>
          <p className="muted">
            输入一个时间线目录（包含 <code>index.tlml.html</code>）或文件路径，直接预览、编辑并与内置 Agent 协同收尾。
          </p>
          <div className="nle-path-field">
            <input
              value={pathDraft}
              onChange={(e) => setPathDraft(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && openTimeline()}
              placeholder="C:\path\to\cut"
            />
            <button type="button" className="primary" onClick={() => openTimeline()}>Open timeline</button>
          </div>
        </div>
      )}

      {openPath.trim() && (
        <>
          <div className="nle-workspace">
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
                        selectedOverlays={selection?.kind === 'overlay' ? [selection.id] : []}
                        onSelectOverlay={selectOverlayFromStage}
                        motionOf={engine.motionOf}
                        fontFamilyOf={engine.fontFamilyOf}
                        onRenderError={engine.setRenderError}
                        onOverlayBox={handleOverlayBox}
                        onOverlayBoxEnd={handleOverlayBoxEnd}
                        onOverlayDragCancel={() => { pendingBoxRef.current = null; }}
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
                  selected={selection}
                  onSelect={setSelection}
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

            <div className="nle-side-col">
              <AgentSidebar
                timelinePath={openPath}
                revision={revision}
                selection={selection}
                playheadStore={playheadStore}
                onTimelineChanged={refreshFromAgent}
              />
            </div>
          </div>

          <details
            className="nle-advanced card"
            open={advancedOpen}
            onToggle={(event) => setAdvancedOpen((event.currentTarget as HTMLDetailsElement).open)}
          >
            <summary>Advanced · Raw ops / State / Snapshot / Storyboard / Export</summary>
            <AdvancedTimelineTools key={openPath} />
          </details>
        </>
      )}
    </div>
  );
}

function durationOfGoDoc(doc: GoDocument): number {
  let end = 0;
  for (const track of doc.tracks ?? []) {
    for (const clip of track.clips ?? []) end = Math.max(end, (clip.at || 0) + (clip.for || 0));
    for (const overlay of track.overlays ?? []) end = Math.max(end, (overlay.at || 0) + (overlay.for || 0));
  }
  return end;
}
