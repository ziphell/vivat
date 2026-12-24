import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { get } from '../api';
import { goDocumentToEditDocument } from './adapter.ts';
import type { GoDocument } from './types.ts';
import { durationOf, type EditDocument } from './timeline/document.ts';
import { renderItemsOf } from './timeline/render-clips.ts';
import {
  ensureTimelineFonts,
  loadedFontFamilyCss,
  type TimelineFontReader,
} from './timeline/font-loader.ts';
import { timelineFontCss } from './timeline/fonts.ts';
import { builtinMotionSource } from './timeline/builtin-motion.ts';
import {
  parseMotionComponentManifest,
  type MotionComponentSource,
} from './timeline/motion-component.ts';
import { MotionHost } from './timeline/motion-host.ts';
import {
  MasterTimelineClock,
  PLAY_START_LEAD,
} from './timeline/preview/master-clock.ts';
import { RealtimeAudioGraph } from './timeline/preview/realtime-audio-graph.ts';
import type { MotionFrameSource } from './timeline/canvas-compositor.ts';
import type { PlayheadStore } from './preview/playhead.tsx';

interface ResourceBase {
  bundleBase: string;
  fontsBase: string;
}

export interface PreviewEngine {
  editDoc: EditDocument | null;
  urlOf: (src: string) => string | null;
  seek: (time: number) => void;
  motionOf: MotionFrameSource;
  fontFamilyOf: (family: string | undefined) => string;
  fontWarning: string;
  renderError: string | null;
  setRenderError: (message: string | null) => void;
  warnings: string[];
  dismissWarnings: () => void;
  resourceReady: boolean;
}

/**
 * Wires the Go document into the in-page Canvas preview: normalized EditDocument,
 * media URL resolution, project fonts, motion component workers, the master
 * clock and the realtime audio graph. No iframe or preview page is involved.
 */
export function usePreviewEngine(
  goDoc: GoDocument | null,
  timelinePath: string,
  playheadStore: PlayheadStore,
  playing: boolean,
  setPlaying: (playing: boolean) => void,
): PreviewEngine {
  const [resources, setResources] = useState<ResourceBase | null>(null);
  const [fontReady, setFontReady] = useState(false);
  const [fontWarning, setFontWarning] = useState('');
  const [renderError, setRenderError] = useState<string | null>(null);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [resourceReady, setResourceReady] = useState(false);

  const editDoc = useMemo(
    () => (goDoc ? goDocumentToEditDocument(goDoc, timelinePath || 'timeline') : null),
    [goDoc, timelinePath],
  );

  const clock = useMemo(() => new MasterTimelineClock(), []);
  const audio = useMemo(() => new RealtimeAudioGraph(clock), [clock]);
  const limitRef = useRef(Number.POSITIVE_INFINITY);
  const playingRef = useRef(playing);
  playingRef.current = playing;

  const seek = useCallback((value: number) => {
    // The ruler ends at the cut's own length; nothing can seek past it.
    const next = Math.max(0, Math.min(limitRef.current, Number.isFinite(value) ? value : 0));
    playheadStore.set(next);
    clock.seek(next);
    audio.seek(next);
  }, [clock, audio, playheadStore]);

  useEffect(() => {
    return clock.subscribe((time, running) => {
      playheadStore.set(time);
      if (!running) setPlaying(false);
    });
  }, [clock, playheadStore, setPlaying]);

  useEffect(() => {
    if (!editDoc) return;
    const duration = durationOf(editDoc);
    limitRef.current = duration;
    clock.setLimit(duration);
    // A cut can shrink under the playhead (the clip under it deleted, an undo, an external
    // edit): keep the ruler inside the cut — an empty cut returns to 0.
    if (playheadStore.get() > duration + 1e-6) seek(duration);
  }, [clock, editDoc, playheadStore, seek]);

  // Resolve preview resource bases once per timeline path. The token URL
  // serves relative media/fonts/templates; absolute paths use /api/media.
  useEffect(() => {
    const path = timelinePath.trim();
    setResourceReady(false);
    if (!path) {
      setResources(null);
      return;
    }
    let cancelled = false;
    get<{ url?: string }>('/api/timeline/preview?path=' + encodeURIComponent(path))
      .then((info) => {
        if (cancelled) return;
        const url = String(info.url || '');
        const match = /^(.*\/bundle\/)[^/]+$/.exec(url);
        if (match) {
          const bundleBase = match[1]!;
          const tokenRoot = bundleBase.replace(/bundle\/$/, '');
          setResources({ bundleBase, fontsBase: tokenRoot + 'fonts' });
        } else {
          setResources({ bundleBase: '', fontsBase: '' });
        }
        setResourceReady(true);
      })
      .catch(() => {
        if (cancelled) return;
        setResources({ bundleBase: '', fontsBase: '' });
        setResourceReady(true);
      });
    return () => {
      cancelled = true;
    };
  }, [timelinePath]);

  const urlOf = useCallback((src: string): string | null => {
    const value = (src || '').trim();
    if (!value) return null;
    if (value.startsWith('asset:')) {
      return '/api/assets/' + encodeURIComponent(value.slice('asset:'.length)) + '/blob';
    }
    if (/^(https?:|data:|blob:)/i.test(value)) return value;
    // All local media goes through the timeline-reference allowlist proxy so
    // project-shared sources (../media/foo.mp4) work as well as absolute paths.
    const mediaUrl =
      '/api/media?path=' + encodeURIComponent(value) +
      '&timeline=' + encodeURIComponent(timelinePath.trim());
    const clean = value.split(/[?#]/)[0] || '';
    const ext = /\.([A-Za-z0-9]+)$/.exec(clean)?.[1]?.toLowerCase() || '';
    if (/^(png|jpe?g|webp|gif|avif|bmp|tiff?|svg)$/.test(ext)) {
      return mediaUrl + '#vivat.' + ext;
    }
    return mediaUrl;
  }, [timelinePath]);

  // Audio: apply the document to the realtime graph whenever it changes.
  useEffect(() => {
    if (editDoc) audio.apply(editDoc, urlOf);
  }, [audio, editDoc, urlOf]);

  // Transport: the clock is the single time source; audio scheduling follows it.
  useEffect(() => {
    if (!playing) {
      audio.pause();
      clock.pause();
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        await audio.prepare();
        if (cancelled) return;
        await clock.play(PLAY_START_LEAD);
        if (cancelled) {
          if (!playingRef.current) clock.pause();
          return;
        }
        if (!clock.playing) return;
        audio.play();
      } catch {
        if (!cancelled) setPlaying(false);
        else if (!playingRef.current) clock.pause();
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [audio, clock, playing, setPlaying]);

  useEffect(() => () => audio.dispose(), [audio]);

  const fontReader = useMemo<TimelineFontReader>(() => ({
    fontDirectory: resources?.fontsBase ?? '',
    readFile: async (absolutePath: string) => {
      const response = await fetch(absolutePath);
      if (!response.ok) throw new Error(`font request failed: ${response.status}`);
      return new Uint8Array(await response.arrayBuffer());
    },
  }), [resources]);

  // Load project fonts + validate glyph coverage before drawing text.
  // Re-validate only when the rendered text or its font family changes (not on
  // moves / trims / colour edits), and keep the previous ready state while
  // checking so drawing is not interrupted by a frame of fallback fonts.
  const renderItems = useMemo(() => (editDoc ? renderItemsOf(editDoc) : []), [editDoc]);
  const renderItemsRef = useRef(renderItems);
  renderItemsRef.current = renderItems;
  const fontKey = useMemo(
    () =>
      renderItems
        .filter((overlay) => (overlay.kind === 'text' || overlay.kind === 'caption') && (overlay.text ?? '').trim())
        .map((overlay) => `${overlay.style?.fontFamily ?? ''}\u0000${overlay.text ?? ''}`)
        .join('\u0001'),
    [renderItems],
  );
  useEffect(() => {
    if (!resourceReady) {
      setFontReady(false);
      return;
    }
    let cancelled = false;
    void ensureTimelineFonts(renderItemsRef.current, fontReader)
      .then(() => {
        if (cancelled) return;
        setFontWarning('');
        setFontReady(true);
      })
      .catch((error) => {
        if (cancelled) return;
        setFontReady(false);
        setFontWarning(error instanceof Error ? error.message : String(error));
      });
    return () => {
      cancelled = true;
    };
  }, [fontKey, fontReader, resourceReady]);

  const fontFamilyOf = useCallback((family: string | undefined): string => {
    if (fontReady) {
      try {
        return loadedFontFamilyCss(family);
      } catch {
        /* fall through to the catalog stack while a font warning is shown */
      }
    }
    return timelineFontCss(family);
  }, [fontReady]);

  // Motion components: built-in sources or bundle templates/<id>/component.{json,js}.
  const motionComponentsRef = useRef<Record<string, MotionComponentSource>>({});
  const motionLoadsRef = useRef(new Map<string, Promise<void>>());
  const motionHostRef = useRef<{ host: MotionHost; width: number; height: number; version: number } | null>(null);
  const motionVersionRef = useRef(0);
  const motionFailedRef = useRef(new Set<string>());

  const reportWarning = useCallback((message: string) => {
    setWarnings((previous) => (previous.includes(message) ? previous : [...previous.slice(-4), message]));
  }, []);

  const fetchThreeCode = useCallback(async (): Promise<string | undefined> => {
    if (!resources?.bundleBase) return undefined;
    try {
      const response = await fetch(resources.bundleBase + 'timeline-three.js');
      if (!response.ok) return undefined;
      return await response.text();
    } catch {
      return undefined;
    }
  }, [resources]);

  const ensureComponent = useCallback(async (id: string): Promise<void> => {
    if (motionComponentsRef.current[id]) return;
    const existing = motionLoadsRef.current.get(id);
    if (existing) return existing;
    const task = (async () => {
      const builtin = builtinMotionSource(id);
      if (builtin) {
        const threeCode = builtin.manifest.three ? await fetchThreeCode() : undefined;
        // Built-ins have no templates/<id>/ folder: their relative asset params name
        // files in the timeline bundle itself (e.g. assets/photo.jpg).
        const assetBase = resources?.bundleBase || undefined;
        motionComponentsRef.current[id] = {
          ...builtin,
          ...(assetBase ? { assetBase } : {}),
          ...(threeCode ? { threeCode } : {}),
        };
        motionVersionRef.current += 1;
        return;
      }
      if (!resources?.bundleBase) return;
      try {
        const encodedId = id.split('/').map(encodeURIComponent).join('/');
        const base = `${resources.bundleBase}templates/${encodedId}/`;
        const [manifestResponse, codeResponse] = await Promise.all([
          fetch(base + 'component.json'),
          fetch(base + 'component.js'),
        ]);
        if (!manifestResponse.ok || !codeResponse.ok) return;
        const parsed = parseMotionComponentManifest(await manifestResponse.json());
        if (!parsed.manifest) return;
        const threeCode = parsed.manifest.three ? await fetchThreeCode() : undefined;
        motionComponentsRef.current[id] = {
          manifest: parsed.manifest,
          code: await codeResponse.text(),
          assetBase: base,
          ...(threeCode ? { threeCode } : {}),
        };
        // Project components keep resolving assets beside templates/<id>/.
        motionVersionRef.current += 1;
      } catch {
        /* missing/invalid custom component: overlay renders empty until fixed */
      }
    })();
    motionLoadsRef.current.set(id, task);
    try {
      await task;
    } finally {
      motionLoadsRef.current.delete(id);
    }
  }, [resources, fetchThreeCode]);

  useEffect(() => {
    motionComponentsRef.current = {};
    motionLoadsRef.current.clear();
    motionFailedRef.current.clear();
    motionVersionRef.current += 1;
  }, [timelinePath]);

  useEffect(() => () => {
    motionHostRef.current?.host.dispose();
    motionHostRef.current = null;
  }, []);

  const motionOf: MotionFrameSource = useCallback(async (overlay, local) => {
    const id = overlay.componentId?.trim();
    if (!id || !editDoc) return null;
    await ensureComponent(id);
    const source = motionComponentsRef.current[id];
    if (!source) return null;
    const width = editDoc.settings.width;
    const height = editDoc.settings.height;
    const existing = motionHostRef.current;
    if (
      !existing ||
      existing.width !== width ||
      existing.height !== height ||
      existing.version !== motionVersionRef.current
    ) {
      existing?.host.dispose();
      const host = new MotionHost({
        width,
        height,
        components: motionComponentsRef.current,
        fontReader,
        allowFontFallback: true,
        onFailure: ({ componentId, message, kind }) => {
          const key = `${componentId}:${kind}:${message}`;
          if (motionFailedRef.current.has(key)) return;
          motionFailedRef.current.add(key);
          reportWarning(
            kind === 'font-fallback'
              ? `预览字体回退（${componentId}）：${message}`
              : `动效 ${componentId} 渲染失败：${message}`,
          );
        },
      });
      motionHostRef.current = { host, width, height, version: motionVersionRef.current };
    }
    const active = motionHostRef.current;
    if (!active) return null;
    return active.host.frame(
      {
        id: overlay.id,
        componentId: overlay.componentId,
        params: overlay.params,
        seed: overlay.seed,
      },
      local,
    );
  }, [editDoc, ensureComponent, fontReader, reportWarning]);

  const dismissWarnings = useCallback(() => setWarnings([]), []);

  return {
    editDoc,
    urlOf,
    seek,
    motionOf,
    fontFamilyOf,
    fontWarning,
    renderError,
    setRenderError,
    warnings,
    dismissWarnings,
    resourceReady,
  };
}
