import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError, get, post } from '../api';
import type {
  GoDocument,
  TimelineApplyResponse,
  TimelineDocResponse,
  TimelineRestoreResponse,
} from './types.ts';
import type { Op } from './ops.ts';

const enc = (value: string) => encodeURIComponent(value);

interface TimelineHistoryCache {
  undo: GoDocument[];
  redo: GoDocument[];
  revision: number;
  doc?: GoDocument;
}

// Per-timeline history survives switching project tabs / unmounting the editor.
const historyCache = new Map<string, TimelineHistoryCache>();

export interface TimelineDocState {
  data: TimelineDocResponse | null;
  doc: GoDocument | null;
  revision: number;
  loading: boolean;
  busy: boolean;
  error: string;
  notice: string;
  canUndo: boolean;
  canRedo: boolean;
  setPath: (path: string) => void;
  refresh: (options?: { external?: boolean }) => Promise<void>;
  applyOps: (ops: Op[]) => Promise<TimelineApplyResponse | null>;
  undo: () => Promise<boolean>;
  redo: () => Promise<boolean>;
  clearNotice: () => void;
  isExternalChange: (error: unknown) => boolean;
}

/**
 * Owns the Go-authoritative document for one timeline path.
 *
 * Undo model mirrors Craft's NLE:
 * - every local gesture/op pushes the previous Go Document onto the undo stack;
 * - an undo always pushes the document it replaced onto the redo stack, and a
 *   redo always pushes the document it replaced back onto undo — so a state
 *   that can be undone can always be redone;
 * - an external write (Agent/CLI) adopted while the person is idle becomes one
 *   undo step itself: undo reverts the Agent edit and redo applies it again.
 *   While a pointer gesture / focused input draft / local apply is active the
 *   adoption waits and shows a notice instead of pulling the document away;
 * - undo/redo intentionally restore an older snapshot (allow stale), matching
 *   Craft's `allowStale` exception.
 */
export function useTimelineDoc(
  timelinePath: string,
  isInteracting?: () => boolean,
): TimelineDocState {
  const [data, setData] = useState<TimelineDocResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const initialHistory = historyCache.get(timelinePath.trim());
  const [undoStack, setUndoStack] = useState<GoDocument[]>(() => initialHistory?.undo ?? []);
  const [redoStack, setRedoStack] = useState<GoDocument[]>(() => initialHistory?.redo ?? []);
  const dataRef = useRef<TimelineDocResponse | null>(null);
  dataRef.current = data;
  const busyRef = useRef(false);
  busyRef.current = busy;
  const pathRef = useRef(timelinePath);
  pathRef.current = timelinePath;
  const startingPathRef = useRef('');
  const changeSeqRef = useRef(0);
  const interactingRef = useRef(isInteracting);
  interactingRef.current = isInteracting;
  const externalPendingRef = useRef(false);

  const load = useCallback(async (
    path: string,
    opts: { adoptExternal?: boolean; notice?: string; forceAdopt?: boolean } = {},
  ) => {
    const seq = ++changeSeqRef.current;
    const trimmed = path.trim();
    if (!trimmed) {
      setData(null);
      dataRef.current = null;
      setUndoStack([]);
      setRedoStack([]);
      setError('');
      setNotice('');
      setLoading(false);
      externalPendingRef.current = false;
      return;
    }
    setLoading(true);
    try {
      const result = await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(trimmed));
      if (seq !== changeSeqRef.current) return;
      const previous = dataRef.current;
      if (opts.adoptExternal && previous && result.revision !== previous.revision) {
        if (!opts.forceAdopt && (busyRef.current || interactingRef.current?.())) {
          externalPendingRef.current = true;
          setNotice('时间线有外部修改，完成当前操作后同步（可撤销）。');
          setError('');
          return;
        }
        // Adopt the external edit as one undo step, exactly like Craft's NLE:
        // push the document the person held onto undo, drop the old redo branch,
        // and show the new file contents without writing the file again.
        setUndoStack((stack) => [...stack.slice(-49), previous.doc]);
        setRedoStack([]);
        setData(result);
        dataRef.current = result;
        setError('');
        setNotice(opts.notice ?? '已同步外部修改（可撤销）。');
        externalPendingRef.current = false;
        return;
      }
      if (!previous) {
        const cached = historyCache.get(trimmed);
        if (cached && cached.revision !== result.revision) {
          if (cached.doc) {
            setUndoStack([...cached.undo.slice(-49), cached.doc]);
            setRedoStack([]);
          } else {
            setUndoStack([]);
            setRedoStack([]);
          }
        } else if (cached) {
          setUndoStack(cached.undo);
          setRedoStack(cached.redo);
        }
      }
      setData(result);
      dataRef.current = result;
      setError('');
      if (opts.notice) setNotice(opts.notice);
      if (opts.adoptExternal) externalPendingRef.current = false;
    } catch (e) {
      if (seq !== changeSeqRef.current) return;
      setData(null);
      dataRef.current = null;
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      if (seq === changeSeqRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (startingPathRef.current === timelinePath) return;
    startingPathRef.current = timelinePath;
    externalPendingRef.current = false;
    setData(null);
    dataRef.current = null;
    const cached = historyCache.get(timelinePath.trim());
    setUndoStack(cached?.undo ?? []);
    setRedoStack(cached?.redo ?? []);
    setNotice('');
    setError('');
    void load(timelinePath);
  }, [timelinePath, load]);

  const setPath = useCallback((path: string) => {
    startingPathRef.current = path;
    externalPendingRef.current = false;
    setData(null);
    dataRef.current = null;
    const cached = historyCache.get(path.trim());
    setUndoStack(cached?.undo ?? []);
    setRedoStack(cached?.redo ?? []);
    setNotice('');
    changeSeqRef.current += 1;
    void load(path);
  }, [load]);

  const refresh = useCallback(async (options?: { external?: boolean }) => {
    const path = pathRef.current;
    if (!path.trim()) return;
    if (options?.external) externalPendingRef.current = true;
    await load(path, { adoptExternal: true });
  }, [load]);

  // When an external update was deferred because the person was dragging or
  // typing, adopt it as soon as the interaction ends.
  useEffect(() => {
    const retry = () => {
      if (!externalPendingRef.current) return;
      const path = pathRef.current.trim();
      if (!path || busyRef.current || interactingRef.current?.()) return;
      void load(path, { adoptExternal: true });
    };
    window.addEventListener('pointerup', retry, true);
    window.addEventListener('pointercancel', retry, true);
    window.addEventListener('focusout', retry, true);
    const timer = window.setInterval(retry, 700);
    return () => {
      window.removeEventListener('pointerup', retry, true);
      window.removeEventListener('pointercancel', retry, true);
      window.removeEventListener('focusout', retry, true);
      window.clearInterval(timer);
    };
  }, [load]);

  const applyOps = useCallback(async (ops: Op[]): Promise<TimelineApplyResponse | null> => {
    const current = dataRef.current;
    const path = pathRef.current.trim();
    if (!current || !path || ops.length === 0 || busyRef.current) return null;
    busyRef.current = true;
    setBusy(true);
    setError('');
    const beforeDoc = current.doc;
    try {
      const result = await post<TimelineApplyResponse>('/api/timeline/apply', {
        path,
        ops,
        expected_revision: current.revision,
      });
      // The Go-written document (quantized times / server normalized fields)
      // rides along in the apply response; older daemons need a reload.
      const fresh: TimelineDocResponse = result.doc
        ? {
            ok: true,
            path: result.path || current.path,
            dir: current.dir,
            revision: result.revision,
            warnings: current.warnings,
            doc: result.doc,
          }
        : await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(path));
      if (pathRef.current.trim() !== path) return result;
      setData(fresh);
      dataRef.current = fresh;
      setUndoStack((stack) => [...stack.slice(-99), beforeDoc]);
      setRedoStack([]);
      setNotice('');
      return result;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        // Our gesture lost the race with an Agent/CLI write: adopt that write as
        // one undo step so the person can see it and undo it, and keep redo paired.
        await load(path, { adoptExternal: true, forceAdopt: true });
        setError('时间线已被外部修改，已同步（可撤销）；请重新执行刚才的操作。');
      } else {
        setError(e instanceof Error ? e.message : String(e));
      }
      throw e;
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }, [load]);

  const restore = useCallback(async (target: GoDocument): Promise<boolean> => {
    const current = dataRef.current;
    const path = pathRef.current.trim();
    if (!current || !path || busyRef.current) return false;
    busyRef.current = true;
    setBusy(true);
    setError('');
    try {
      // Undo/redo deliberately restore an older snapshot (Craft's allowStale):
      // no expected_revision guard; the server bumps revision from the file.
      const restored = await post<TimelineRestoreResponse>('/api/timeline/restore', {
        path,
        doc: target,
      });
      const fresh: TimelineDocResponse = restored.doc
        ? {
            ok: true,
            path: restored.path || current.path,
            dir: current.dir,
            revision: restored.revision,
            warnings: current.warnings,
            doc: restored.doc,
          }
        : await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(path));
      if (pathRef.current.trim() === path) {
        setData(fresh);
        dataRef.current = fresh;
      }
      return true;
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }, []);

  const undo = useCallback(async (): Promise<boolean> => {
    const current = dataRef.current;
    if (!current || undoStack.length === 0 || busyRef.current) return false;
    const target = undoStack[undoStack.length - 1]!;
    const before = current.doc;
    const ok = await restore(target);
    if (!ok) return false;
    setUndoStack((stack) => stack.slice(0, -1));
    setRedoStack((stack) => [...stack.slice(-99), before]);
    setNotice('已撤销。');
    return true;
  }, [undoStack, restore]);

  const redo = useCallback(async (): Promise<boolean> => {
    const current = dataRef.current;
    if (!current || redoStack.length === 0 || busyRef.current) return false;
    const target = redoStack[redoStack.length - 1]!;
    const before = current.doc;
    const ok = await restore(target);
    if (!ok) return false;
    setRedoStack((stack) => stack.slice(0, -1));
    setUndoStack((stack) => [...stack.slice(-99), before]);
    setNotice('已重做。');
    return true;
  }, [redoStack, restore]);

  useEffect(() => {
    const key = timelinePath.trim();
    if (!key || !data) return;
    historyCache.set(key, {
      undo: undoStack,
      redo: redoStack,
      revision: data.revision,
      doc: data.doc,
    });
  }, [timelinePath, undoStack, redoStack, data]);

  // Poll the lightweight revision endpoint so CLI / MCP / agent writes appear
  // without a manual reload. Poll only when the tab is visible and no local
  // write is in flight.
  useEffect(() => {
    const path = timelinePath.trim();
    if (!path) return;
    const tick = async () => {
      if (busyRef.current || document.visibilityState === 'hidden') return;
      const current = dataRef.current;
      if (!current) return;
      try {
        const r = await get<{ revision?: number }>('/api/timeline/revision?path=' + enc(path));
        if (typeof r.revision === 'number' && r.revision !== current.revision) {
          await load(path, { adoptExternal: true });
        }
      } catch {
        /* transient poll failure: try again on the next tick */
      }
    };
    const timer = window.setInterval(() => void tick(), 2500);
    return () => window.clearInterval(timer);
  }, [timelinePath, load]);

  const clearNotice = useCallback(() => setNotice(''), []);

  const isExternalChange = useCallback((err: unknown) => err instanceof ApiError && err.status === 409, []);

  return {
    data,
    doc: data?.doc ?? null,
    revision: data?.revision ?? 0,
    loading,
    busy,
    error,
    notice,
    canUndo: undoStack.length > 0 && !busy,
    canRedo: redoStack.length > 0 && !busy,
    setPath,
    refresh,
    applyOps,
    undo,
    redo,
    clearNotice,
    isExternalChange,
  };
}
