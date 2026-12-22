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
 * Owns the Go-authoritative document for one timeline path: loads the full
 * Document JSON, applies ops with expected_revision CAS, keeps a client-side
 * undo/redo stack of Go Document snapshots restored through /restore, and
 * polls the lightweight revision endpoint for agent/external writes.
 */
export function useTimelineDoc(timelinePath: string): TimelineDocState {
  const [data, setData] = useState<TimelineDocResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [undoStack, setUndoStack] = useState<GoDocument[]>([]);
  const [redoStack, setRedoStack] = useState<GoDocument[]>([]);
  const dataRef = useRef<TimelineDocResponse | null>(null);
  dataRef.current = data;
  const busyRef = useRef(false);
  busyRef.current = busy;
  const pathRef = useRef(timelinePath);
  pathRef.current = timelinePath;
  const startingPathRef = useRef('');
  const changeSeqRef = useRef(0);

  const load = useCallback(async (path: string) => {
    const seq = ++changeSeqRef.current;
    const trimmed = path.trim();
    if (!trimmed) {
      setData(null);
      setUndoStack([]);
      setRedoStack([]);
      setError('');
      setNotice('');
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const result = await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(trimmed));
      if (seq !== changeSeqRef.current) return;
      setData(result);
      setError('');
    } catch (e) {
      if (seq !== changeSeqRef.current) return;
      setData(null);
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      if (seq === changeSeqRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (startingPathRef.current === timelinePath) return;
    startingPathRef.current = timelinePath;
    setUndoStack([]);
    setRedoStack([]);
    setNotice('');
    void load(timelinePath);
  }, [timelinePath, load]);

  const setPath = useCallback((path: string) => {
    startingPathRef.current = path;
    setUndoStack([]);
    setRedoStack([]);
    setNotice('');
    changeSeqRef.current += 1;
    void load(path);
  }, [load]);

  const refresh = useCallback(async (options?: { external?: boolean }) => {
    const path = pathRef.current;
    if (!path.trim()) return;
    if (options?.external) setNotice('时间线已被 Agent 或外部修改，已刷新。');
    await load(path);
    if (options?.external) {
      setUndoStack([]);
      setRedoStack([]);
    }
  }, [load]);

  const applyOps = useCallback(async (ops: Op[]): Promise<TimelineApplyResponse | null> => {
    const current = dataRef.current;
    const path = pathRef.current.trim();
    if (!current || !path || ops.length === 0 || busyRef.current) return null;
    setBusy(true);
    setError('');
    const beforeDoc = current.doc;
    try {
      const result = await post<TimelineApplyResponse>('/api/timeline/apply', {
        path,
        ops,
        expected_revision: current.revision,
      });
      // Reload the Go-written document (quantized times / server normalized fields).
      const fresh = await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(path));
      if (pathRef.current.trim() !== path) return result;
      setData(fresh);
      setUndoStack((stack) => [...stack.slice(-99), beforeDoc]);
      setRedoStack([]);
      setNotice('');
      return result;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        await refresh({ external: true });
      }
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }, [refresh]);

  const restore = useCallback(async (target: GoDocument): Promise<boolean> => {
    const current = dataRef.current;
    const path = pathRef.current.trim();
    if (!current || !path || busyRef.current) return false;
    setBusy(true);
    setError('');
    try {
      await post<TimelineRestoreResponse>('/api/timeline/restore', {
        path,
        expected_revision: current.revision,
        doc: target,
      });
      const fresh = await get<TimelineDocResponse>('/api/timeline/doc?path=' + enc(path));
      if (pathRef.current.trim() === path) setData(fresh);
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        await refresh({ external: true });
      }
      setError(e instanceof Error ? e.message : String(e));
      throw e;
    } finally {
      setBusy(false);
    }
  }, [refresh]);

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
          await refresh({ external: true });
        }
      } catch {
        /* transient poll failure: try again on the next tick */
      }
    };
    const timer = window.setInterval(() => void tick(), 2500);
    return () => window.clearInterval(timer);
  }, [timelinePath, refresh]);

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
