import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { TERMINAL, api, assetRef, assetURL, fmtBytes, get, post, toolCall, type Asset, type Job } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';
import { relTime, shortDuration } from '../ui/format';
import { useI18n } from '../ui/i18n';
import { Icon, mediaIcon } from '../ui/icons';

type View = 'works' | 'tasks';

type EmbedIndexInfo = {
  available: boolean;
  running: boolean;
  jobId?: string;
  index?: { exists?: boolean; records?: number; pending?: number; orphaned?: number; model?: string; dim?: number; updatedAt?: string };
};

type SemanticHit = {
  id: string;
  kind: string;
  engine?: string;
  score: number;
  assetId?: string;
  jobId?: string;
  atSec?: number;
  text?: string;
  keyword?: boolean;
  asset?: Asset;
};

const SEM_KINDS: { id: string; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'image', label: '图像' },
  { id: 'frame', label: '视频帧' },
  { id: 'prompt', label: '提示词' },
  { id: 'text', label: '文本' },
  { id: 'transcript', label: '转写' },
];

const FILTERS: { id: string; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'image', label: '图像' },
  { id: 'video', label: '视频' },
  { id: 'audio', label: '音频' },
  { id: 'text', label: '文本' },
  { id: 'other', label: '其他' },
];

const PAGE_SIZE = 48;

const HIT_KIND: Record<string, string> = {
  image: '图像',
  frame: '视频帧',
  prompt: '提示词',
  text: '文本',
  transcript: '转写',
  video: '视频',
  audio: '音频',
};

const CAP_LABEL: Record<string, string> = {
  image: '图像',
  video: '视频',
  audio: '音频',
  transcription: '转写',
  text: '文本',
  export: '导出',
  index: '嵌入索引',
};

type Tr = (key: string, vars?: Record<string, string | number>) => string;

function assetLabel(a: Asset, tr: Tr): string {
  const kind = a.source?.kind;
  if (kind === 'generate') return a.source?.model || tr('生成');
  if (kind === 'render') return tr('时间线渲染');
  if (kind === 'upload' || kind === 'add' || kind === 'import') return tr('上传');
  if (a.source?.name) return a.source.name;
  return CAP_LABEL[a.mediaType] ? tr(CAP_LABEL[a.mediaType]!) : a.mediaType || tr('文件');
}

function jobCost(j: Job, tr: Tr): string {
  if (j.billing && j.billing.cost && j.billing.status !== 'unpriced') {
    return `${j.billing.cost} ${j.billing.currency || ''}`.trim() + (j.billing.status === 'partial' ? tr('（部分）') : '');
  }
  if (j.quote && j.quote.cost) return `~${j.quote.cost} ${j.quote.currency || ''}`.trim();
  return '';
}

function statusLabel(s: string, tr: Tr): string {
  switch (s) {
    case 'running': return tr('生成中');
    case 'succeeded': return tr('完成');
    case 'failed': return tr('失败');
    case 'canceled': return tr('已取消');
    case 'interrupted': return tr('已中断');
    default: return s;
  }
}

function dotClass(s: string): string {
  if (s === 'succeeded') return 'ok';
  if (s === 'failed' || s === 'interrupted') return 'err';
  if (s === 'canceled') return '';
  return 'running';
}

function TileMedia({ asset }: { asset: Asset }) {
  const { t } = useI18n();
  const url = assetURL(asset.id);
  if (asset.mediaType === 'image') return <img src={url} alt="" loading="lazy" />;
  if (asset.mediaType === 'video') {
    return (
      <>
        <video src={url + '#t=0.1'} muted playsInline preload="metadata" />
        <span className="tile-kind">{t('视频')}</span>
      </>
    );
  }
  if (asset.mediaType === 'audio') {
    return (
      <span className="tile-glyph">
        <Icon name="music" size={22} />
        {t('音频')}
      </span>
    );
  }
  if (asset.mediaType === 'text') {
    return (
      <span className="tile-glyph">
        <Icon name="text" size={22} />
        {t('文本')}
      </span>
    );
  }
  return (
    <span className="tile-glyph">
      <Icon name="folder" size={22} />
      {asset.mime || t('文件')}
    </span>
  );
}

function TaskThumb({ id }: { id: string }) {
  const [a, setA] = useState<Asset | null>(null);
  useEffect(() => {
    let cancel = false;
    get('/api/assets/' + encodeURIComponent(id))
      .then((r) => !cancel && setA(r.asset as Asset))
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [id]);
  if (!a) return null;
  const url = assetURL(a.id);
  if (a.mediaType === 'image') return <img src={url} alt="" />;
  if (a.mediaType === 'video') return <video src={url + '#t=0.1'} muted playsInline preload="metadata" />;
  return <Icon name={mediaIcon(a.mediaType)} size={16} />;
}

type TraceMediaItem = { kind: 'data' | 'url'; src: string; mime: string };

const TRACE_BASE64_MAX_CHARS = 64 * 1024 * 1024;

function magicMime(bytes: Uint8Array): string | null {
  const ascii = (off: number, len: number): string => {
    if (bytes.length < off + len) return '';
    let out = '';
    for (let i = 0; i < len; i++) out += String.fromCharCode(bytes[off + i]);
    return out;
  };
  const has = (sig: number[], off = 0): boolean => sig.every((b, i) => bytes[off + i] === b);
  if (has([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])) return 'image/png';
  if (has([0xff, 0xd8, 0xff])) return 'image/jpeg';
  if (has([0x47, 0x49, 0x46, 0x38])) return 'image/gif';
  if (has([0x42, 0x4d])) return 'image/bmp';
  if (has([0x52, 0x49, 0x46, 0x46])) {
    const kind = ascii(8, 4);
    if (kind === 'WEBP') return 'image/webp';
    if (kind === 'WAVE') return 'audio/wav';
    if (kind === 'AVI ') return 'video/x-msvideo';
  }
  if (has([0x49, 0x44, 0x33])) return 'audio/mpeg';
  if (bytes.length >= 2 && bytes[0] === 0xff && (bytes[1]! & 0xe0) === 0xe0) return 'audio/mpeg';
  if (has([0x4f, 0x67, 0x67, 0x53])) return 'audio/ogg';
  if (has([0x66, 0x4c, 0x61, 0x43])) return 'audio/flac';
  if (has([0x1a, 0x45, 0xdf, 0xa3])) return 'video/webm';
  if (ascii(4, 4) === 'ftyp') {
    const brand = ascii(8, 4);
    if (brand === 'M4A ' || brand === 'M4B ') return 'audio/mp4';
    if (brand === 'qt  ') return 'video/quicktime';
    return 'video/mp4';
  }
  return null;
}

function cleanBase64(value: string): string {
  return value.replace(/\s+/g, '').replace(/-/g, '+').replace(/_/g, '/');
}

function base64PrefixBytes(value: string): Uint8Array | null {
  let head = cleanBase64(value.slice(0, 128)).replace(/=+$/, '');
  if (head.length < 8) return null;
  const use = head.length - (head.length % 4);
  if (use < 8) return null;
  head = head.slice(0, Math.min(use, 96));
  try {
    const bin = atob(head);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

function sniffBase64Mime(raw: string): string | null {
  if (raw.length < 64 || raw.length > TRACE_BASE64_MAX_CHARS) return null;
  const bytes = base64PrefixBytes(raw);
  return bytes ? magicMime(bytes) : null;
}

function base64DataUrl(raw: string, mime: string): string | null {
  if (raw.length < 64 || raw.length > TRACE_BASE64_MAX_CHARS) return null;
  let clean = cleanBase64(raw);
  const rem = clean.length % 4;
  if (rem === 1) return null;
  if (rem === 2) clean += '==';
  else if (rem === 3) clean += '=';
  if (!/^[A-Za-z0-9+/]+={0,2}$/.test(clean)) return null;
  return `data:${mime};base64,${clean}`;
}

function collectTraceMedia(value: any, out: TraceMediaItem[], depth = 0): void {
  if (depth > 8 || out.length >= 24) return;
  if (typeof value === 'string') {
    if (value.slice(0, 5).toLowerCase() === 'data:') {
      const comma = value.indexOf(',');
      if (comma > 5) {
        const meta = value.slice(5, comma);
        const payload = value.slice(comma + 1);
        const mimePart = (meta.split(';')[0] || '').trim().toLowerCase();
        const isBase64 = /;base64/i.test(meta) || mimePart === 'base64';
        if (/^(image|video|audio)\//.test(mimePart)) {
          out.push({ kind: 'data', src: value, mime: mimePart });
          return;
        }
        if (isBase64) {
          const detected = sniffBase64Mime(payload);
          if (detected) {
            const src = base64DataUrl(payload, detected);
            if (src) out.push({ kind: 'data', src, mime: detected });
          }
        }
      }
      return;
    }
    const detected = sniffBase64Mime(value);
    if (detected) {
      const src = base64DataUrl(value, detected);
      if (src) out.push({ kind: 'data', src, mime: detected });
    }
    return;
  }
  if (Array.isArray(value)) {
    for (const item of value) collectTraceMedia(item, out, depth + 1);
    return;
  }
  if (value && typeof value === 'object') {
    for (const [key, item] of Object.entries(value)) {
      if (typeof item === 'string' && /^https?:\/\//i.test(item) && /url|uri/i.test(key)) {
        out.push({ kind: 'url', src: item, mime: item.replace(/^https?:\/\//i, '').slice(0, 48) });
        continue;
      }
      collectTraceMedia(item, out, depth + 1);
    }
  }
}

function scrubTrace(value: any, depth = 0): any {
  if (depth > 8) return '…';
  if (typeof value === 'string') {
    if (/^data:/i.test(value)) {
      const semi = value.indexOf(';');
      const mime = value.slice(5, semi > 0 ? semi : 40);
      return `<data ${mime} · ${value.length} chars>`;
    }
    if (value.length > 600 && /^[A-Za-z0-9+/=\s]+$/.test(value)) return `<base64 · ${value.length} chars>`;
    if (value.length > 4000) return value.slice(0, 4000) + `… (${value.length} chars)`;
    return value;
  }
  if (Array.isArray(value)) return value.map((v) => scrubTrace(v, depth + 1));
  if (value && typeof value === 'object') {
    const out: Record<string, any> = {};
    for (const [k, v] of Object.entries(value)) out[k] = scrubTrace(v, depth + 1);
    return out;
  }
  return value;
}

function traceJSON(value: any): string {
  try {
    return JSON.stringify(scrubTrace(value), null, 2);
  } catch {
    return String(value);
  }
}

function TraceViewer({ jobId, onClose }: { jobId: string; onClose: () => void }) {
  const { t } = useI18n();
  const push = useToast();
  const [data, setData] = useState<any>(null);
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    setErr('');
    get('/api/traces/' + encodeURIComponent(jobId))
      .then(setData)
      .catch((e) => setErr(errorText(e)));
  }, [jobId]);
  useEffect(load, [load]);

  const remove = async () => {
    if (!window.confirm(t('删除这条 Trace？'))) return;
    setBusy(true);
    try {
      await api('/api/traces/' + encodeURIComponent(jobId), { method: 'DELETE' });
      push(t('已删除'), 'ok');
      onClose();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const events: any[] = data?.events || [];
  return (
    <>
      <div className="drawer-backdrop" onClick={onClose} />
      <aside className="drawer" style={{ width: 'min(860px, 96vw)', maxWidth: 'none' }} aria-label={t('Trace')}>
        <header className="drawer-head">
          <span className="drawer-kicker">{t('上游 Trace')} · {jobId}</span>
          <button type="button" className="icon-btn" onClick={onClose} aria-label={t('关闭')}>
            <Icon name="close" size={16} />
          </button>
        </header>
        <div className="drawer-body">
          <div className="row gap-sm" style={{ flexWrap: 'wrap', marginBottom: 10 }}>
            <a className="btn sm" href={'/api/traces/' + encodeURIComponent(jobId) + '/raw'} target="_blank" rel="noreferrer">
              {t('下载 JSONL')}
            </a>
            <button type="button" className="sm ghost" onClick={load}>{t('刷新')}</button>
            <button type="button" className="sm danger" disabled={busy} onClick={() => void remove()}>{t('删除 Trace')}</button>
            {data && (
              <span className="muted" style={{ fontSize: 12 }}>
                {t('{n} 个 HTTP 事件 · {s} · {m}', { n: events.length, s: fmtBytes(Number(data.size) || 0), m: String(data.modifiedAt || '').replace('T', ' ').slice(0, 19) })}
              </span>
            )}
          </div>
          <div className="muted" style={{ fontSize: 11.5, marginBottom: 10 }}>
            {t('Trace 含脱敏后的上游请求/响应与媒体内容（图片/视频/音频 data URL），仅本地查看，请勿随意分享。')}
          </div>
          {err && <div style={{ color: 'var(--err)', fontSize: 12.5 }}>{err}</div>}
          {!data && !err && <div className="muted">{t('加载中…')}</div>}
          {events.map((ev, idx) => {
            const media: TraceMediaItem[] = [];
            collectTraceMedia(ev, media);
            const dataMedia = media.filter((m) => m.kind === 'data');
            const urlLinks = media.filter((m) => m.kind === 'url');
            const status = typeof ev.status === 'number' ? ev.status : undefined;
            const ok = status !== undefined && status >= 200 && status < 300;
            return (
              <div key={idx} style={{ border: '1px solid var(--line)', borderRadius: 8, padding: 10, marginBottom: 10 }}>
                <div className="row" style={{ justifyContent: 'space-between', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
                  <span style={{ minWidth: 0 }}>
                    <span className="mono muted">#{ev.seq ?? idx + 1}</span>{' '}
                    <span className="mono">{ev.method || ev.kind || 'event'}</span>{' '}
                    {ev.url && /^https?:\/\//i.test(String(ev.url)) ? (
                      <a className="mono" href={String(ev.url)} target="_blank" rel="noreferrer" style={{ fontSize: 11.5, overflowWrap: 'anywhere' }}>{ev.url}</a>
                    ) : (
                      <span className="mono" style={{ fontSize: 11.5, overflowWrap: 'anywhere' }}>{ev.url || ''}</span>
                    )}
                  </span>
                  <span className="row gap-sm" style={{ alignItems: 'center' }}>
                    {status !== undefined && <span className={`badge ${ok ? 'ok' : 'err'}`}>{status}</span>}
                    {typeof ev.durationMs === 'number' && <span className="muted">{ev.durationMs} ms</span>}
                  </span>
                </div>
                {ev.ts && <div className="muted" style={{ fontSize: 11, marginTop: 3 }}>{String(ev.ts)}</div>}
                {ev.error && <div style={{ color: 'var(--err)', fontSize: 12, marginTop: 6, whiteSpace: 'pre-wrap' }}>{String(ev.error)}</div>}
                {dataMedia.length > 0 && (
                  <div className="row gap-sm" style={{ flexWrap: 'wrap', marginTop: 8 }}>
                    {dataMedia.map((m, mi) =>
                      m.mime.startsWith('image/') ? (
                        <img key={mi} src={m.src} alt="" style={{ maxWidth: 160, maxHeight: 120, borderRadius: 4, border: '1px solid var(--line)' }} />
                      ) : m.mime.startsWith('video/') ? (
                        <video key={mi} src={m.src} controls style={{ maxWidth: 260, maxHeight: 160, borderRadius: 4 }} />
                      ) : (
                        <audio key={mi} src={m.src} controls style={{ maxWidth: 260 }} />
                      ),
                    )}
                  </div>
                )}
                {urlLinks.length > 0 && (
                  <div className="row gap-sm" style={{ flexWrap: 'wrap', marginTop: 8 }}>
                    {urlLinks.map((m, mi) => (
                      <a key={mi} className="btn sm" href={m.src} target="_blank" rel="noreferrer" title={m.src}>
                        {t('打开 {mime}', { mime: m.mime })} ↗
                      </a>
                    ))}
                  </div>
                )}
                {(ev.requestHeaders || ev.requestBody || ev.requestFiles) && (
                  <details style={{ marginTop: 8 }}>
                    <summary>{t('请求')}</summary>
                    {ev.requestHeaders && <pre className="text" style={{ fontSize: 11.5 }}>{traceJSON(ev.requestHeaders)}</pre>}
                    {ev.requestFiles && <pre className="text" style={{ fontSize: 11.5 }}>{traceJSON(ev.requestFiles)}</pre>}
                    {ev.requestBody !== undefined && <pre className="text" style={{ fontSize: 11.5 }}>{traceJSON(ev.requestBody)}</pre>}
                  </details>
                )}
                {(ev.responseHeaders || ev.responseBody !== undefined || ev.responseContentType) && (
                  <details open={idx === events.length - 1} style={{ marginTop: 6 }}>
                    <summary>{t('响应')}{ev.responseContentType ? ` · ${ev.responseContentType}` : ''}</summary>
                    {ev.responseHeaders && <pre className="text" style={{ fontSize: 11.5 }}>{traceJSON(ev.responseHeaders)}</pre>}
                    {ev.responseBody !== undefined && <pre className="text" style={{ fontSize: 11.5 }}>{traceJSON(ev.responseBody)}</pre>}
                  </details>
                )}
              </div>
            );
          })}
        </div>
      </aside>
    </>
  );
}

export function LibraryPage({
  assets,
  refreshAssets,
  onUseRef,
  view,
  onView,
}: {
  assets: Asset[];
  refreshAssets: () => void;
  onUseRef: (accept: string, ref: string) => void;
  view: View;
  onView: (v: View) => void;
}) {
  const push = useToast();
  const { t: tr } = useI18n();
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [pageAssets, setPageAssets] = useState<Asset[]>([]);
  const [total, setTotal] = useState(0);
  const [categories, setCategories] = useState<Record<string, number>>({});
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [pagingLoaded, setPagingLoaded] = useState(false);
  const [reloadTick, setReloadTick] = useState(0);
  const [selectedAsset, setSelectedAsset] = useState<Asset | null>(null);
  const [selectedId, setSelectedId] = useState('');
  const [semantic, setSemantic] = useState(false);
  const [semKind, setSemKind] = useState('all');
  const [similarTo, setSimilarTo] = useState('');
  const [seekAt, setSeekAt] = useState<number | undefined>(undefined);
  const [semHits, setSemHits] = useState<SemanticHit[]>([]);
  const [semLoading, setSemLoading] = useState(false);
  const [semError, setSemError] = useState('');
  const [tasks, setTasks] = useState<Job[]>([]);
  const [taskKind, setTaskKind] = useState('all');
  const [pruning, setPruning] = useState(false);
  const [traces, setTraces] = useState<Record<string, any>>({});
  const [traceOpen, setTraceOpen] = useState('');
  const [idxInfo, setIdxInfo] = useState<EmbedIndexInfo | null>(null);
  const [idxBusy, setIdxBusy] = useState(false);
  const [idxVideos, setIdxVideos] = useState(false);
  const [idxForce, setIdxForce] = useState(false);
  const [ossBusy, setOssBusy] = useState('');
  const [ocrBusy, setOcrBusy] = useState('');
  const [uploading, setUploading] = useState('');
  const [dragging, setDragging] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const dragDepth = useRef(0);

  useEffect(() => {
    refreshAssets();
    loadTasksOnce();
  }, [refreshAssets]);

  const loadTasksOnce = useCallback(() => {
    get('/api/tasks')
      .then((r) => setTasks(r.tasks || []))
      .catch(() => {});
  }, []);

  // Embedding index status (explicit: nothing is indexed until the user/agent asks).
  const loadEmbedIndex = useCallback(() => {
    get('/api/embed/index')
      .then((r) => setIdxInfo(r as EmbedIndexInfo))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (view === 'works') loadEmbedIndex();
  }, [view, reloadTick, loadEmbedIndex]);

  const startEmbedIndex = async () => {
    setIdxBusy(true);
    try {
      const r = await post('/api/embed/index', { videos: idxVideos, force: idxForce });
      push(tr('已开始建立嵌入索引（任务 {id}）', { id: String((r as any)?.jobId || '') }), 'ok');
      loadTasksOnce();
      const timer = window.setInterval(() => {
        get('/api/embed/index')
          .then((info) => {
            const st = info as EmbedIndexInfo;
            setIdxInfo(st);
            if (!st?.running) {
              window.clearInterval(timer);
              setIdxBusy(false);
              setReloadTick((n) => n + 1);
              push(tr('嵌入索引已更新'), 'ok');
            }
          })
          .catch(() => {});
      }, 1500);
    } catch (e) {
      setIdxBusy(false);
      push(errorText(e), 'err');
    }
  };

  const loadTasks = useCallback(() => {
    const url = taskKind === 'all' ? '/api/tasks' : '/api/tasks?kind=' + encodeURIComponent(taskKind);
    get(url)
      .then((r) => setTasks(r.tasks || []))
      .catch(() => {});
  }, [taskKind]);

  const loadTraces = useCallback(() => {
    get('/api/traces')
      .then((r) => {
        const map: Record<string, any> = {};
        for (const row of r.traces || []) map[row.jobId] = row;
        setTraces(map);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (view !== 'tasks') return;
    loadTasks();
    loadTraces();
    const timer = window.setInterval(loadTasks, 2500);
    return () => window.clearInterval(timer);
  }, [view, loadTasks, loadTraces, reloadTick]);

  const cancelTask = async (id: string) => {
    if (!window.confirm(tr('取消这个运行中的任务？'))) return;
    try {
      const r = await post('/api/tasks/' + encodeURIComponent(id), { action: 'cancel' });
      if (r && r.ok === false) push(String(r.error || tr('取消失败')), 'err');
      else push(tr('已取消任务'), 'ok');
      loadTasks();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const pruneTasks = async () => {
    if (!window.confirm(tr('清理已完成且超过 7 天的任务记录？不影响资产与项目。'))) return;
    setPruning(true);
    try {
      const r = await post('/api/tasks/prune', { older_than: '7d', dry_run: false });
      push(tr('已清理 {n} 个任务、{e} 个导出记录', { n: Number((r as any)?.tasks || 0), e: Number((r as any)?.exportJobs || 0) }), 'ok');
      loadTasks();
      loadTasksOnce();
      loadTraces();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setPruning(false);
    }
  };

  // Server-side search/filter/pagination: the library can grow large, so the
  // works view pages through /api/assets (q / type / limit / offset) instead
  // of filtering the full list in the browser.
  useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedSearch(search.trim()), 220);
    return () => window.clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setOffset(0);
  }, [debouncedSearch, filter]);

  useEffect(() => {
    if (view !== 'works') return;
    let cancel = false;
    const params = new URLSearchParams();
    if (debouncedSearch) params.set('q', debouncedSearch);
    if (filter !== 'all') params.set('type', filter);
    params.set('limit', String(PAGE_SIZE));
    params.set('offset', String(offset));
    get('/api/assets?' + params.toString())
      .then((r) => {
        if (cancel) return;
        const list = (r.assets || []) as Asset[];
        setPageAssets(list);
        setTotal(typeof r.total === 'number' ? r.total : list.length);
        setCategories((r.categories || {}) as Record<string, number>);
        setHasMore(!!r.hasMore);
        setPagingLoaded(true);
      })
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [view, debouncedSearch, filter, offset, reloadTick]);

  // Semantic search mode: query /api/assets/search (local embedding index).
  // With similarTo set (and no text query) the same endpoint runs an
  // image-to-image search (?image=<assetId>) — 找相似.
  useEffect(() => {
    const imageMode = !!similarTo && !debouncedSearch;
    if (view !== 'works' || !semantic || (!debouncedSearch && !imageMode)) {
      setSemHits([]);
      setSemError('');
      setSemLoading(false);
      return;
    }
    let cancel = false;
    setSemLoading(true);
    setSemError('');
    const kindParam = semKind && semKind !== 'all' ? '&kind=' + encodeURIComponent(semKind) : '';
    const url = imageMode
      ? '/api/assets/search?image=' + encodeURIComponent(similarTo) + '&limit=48' + kindParam
      : '/api/assets/search?q=' + encodeURIComponent(debouncedSearch) + '&limit=48' + kindParam;
    get(url)
      .then((r) => {
        if (cancel) return;
        setSemHits((r.hits || []) as SemanticHit[]);
        setSemLoading(false);
      })
      .catch((e) => {
        if (cancel) return;
        setSemHits([]);
        setSemError(errorText(e));
        setSemLoading(false);
      });
    return () => {
      cancel = true;
    };
  }, [view, semantic, debouncedSearch, similarTo, semKind, reloadTick]);

  useEffect(() => {
    if (!selectedId) setSeekAt(undefined);
  }, [selectedId]);

  // The selected asset may be opened from a task thumbnail and not be on the
  // current page: fall back to a direct lookup.
  useEffect(() => {
    if (!selectedId) {
      setSelectedAsset(null);
      return;
    }
    if (pageAssets.some((a) => a.id === selectedId) || assets.some((a) => a.id === selectedId)) return;
    let cancel = false;
    get('/api/assets/' + encodeURIComponent(selectedId))
      .then((r) => {
        if (!cancel && r.asset) setSelectedAsset(r.asset as Asset);
      })
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [selectedId, pageAssets, assets]);

  const selected = selectedId
    ? (selectedAsset?.id === selectedId ? selectedAsset : null) ||
      pageAssets.find((a) => a.id === selectedId) ||
      assets.find((a) => a.id === selectedId) ||
      null
    : null;

  const counts = useMemo(() => {
    const m: Record<string, number> = {};
    let all = 0;
    for (const [k, n] of Object.entries(categories)) {
      m[k] = (m[k] || 0) + n;
      all += n;
    }
    m.all = all;
    return m;
  }, [categories]);

  const libraryEmpty = pagingLoaded && !debouncedSearch && Object.keys(categories).length === 0;

  const upload = async (files: FileList | File[] | null) => {
    if (!files) return;
    const list = Array.from(files);
    if (!list.length) return;
    let ok = 0;
    for (const f of list) {
      setUploading(tr('正在上传 {name}（{size}）…', { name: f.name, size: fmtBytes(f.size) }));
      try {
        const fd = new FormData();
        fd.append('file', f, f.name);
        await api('/api/assets', { method: 'POST', body: fd });
        ok += 1;
      } catch (e) {
        push(tr('上传失败：{err}', { err: errorText(e) }), 'err');
      }
    }
    setUploading('');
    if (ok) {
      push(tr('已上传 {n} 个文件', { n: ok }), 'ok');
      refreshAssets();
      setReloadTick((n) => n + 1);
    }
  };

  const copy = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => push(tr('已复制{label}', { label }), 'ok'),
      () => push(tr('复制失败'), 'err'),
    );
  };

  const removeAsset = async (a: Asset) => {
    if (!confirm(tr('删除作品 {id}？本地文件会一并移除。', { id: a.id }))) return;
    try {
      await api('/api/assets/' + encodeURIComponent(a.id), { method: 'DELETE' });
      push(tr('已删除'), 'ok');
      if (selectedId === a.id) setSelectedId('');
      refreshAssets();
      setReloadTick((n) => n + 1);
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const copyOSSURL = async (a: Asset) => {
    setOssBusy(a.id);
    try {
      const r = await post('/api/assets/' + encodeURIComponent(a.id) + '/url', {});
      const url = String((r as any)?.url || (r as any)?.publicUrl || '');
      if (!url) throw new Error(tr('未返回 URL'));
      copy(url, ' OSS URL');
    } catch (e) {
      push(tr('生成 OSS URL 失败：{err}', { err: errorText(e) }), 'err');
    } finally {
      setOssBusy('');
    }
  };

  const runOCR = async (a: Asset) => {
    setOcrBusy(a.id);
    try {
      const r = await toolCall('vivat_ocr', { media: 'asset:' + a.id, save: true, mode: a.mediaType === 'image' ? 'detailed' : 'subtitle' });
      if (r.isError) {
        push(r.text || r.error || tr('OCR 失败（需先安装本地 OCR 模型：vivat ocr install）'), 'err');
        return;
      }
      const payload = r.data?.data ?? r.data ?? {};
      const n = Array.isArray(payload.cues) ? payload.cues.length : 0;
      const sid = String(payload.subtitleAssetId || '');
      push(sid ? tr('OCR 完成：{n} 条字幕，已保存字幕资产 {id}', { n, id: sid }) : tr('OCR 完成：{n} 条字幕', { n }), 'ok');
      refreshAssets();
      loadTasksOnce();
      setReloadTick((t) => t + 1);
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setOcrBusy('');
    }
  };

  const useAsRef = (a: Asset) => {
    const accept = a.mediaType === 'text' ? 'srt' : a.mediaType === 'image' || a.mediaType === 'video' || a.mediaType === 'audio' ? a.mediaType : '';
    if (!accept) return;
    onUseRef(accept, assetRef(a.id));
  };

  const runningCount = tasks.filter((t) => !['succeeded', 'failed', 'canceled', 'interrupted'].includes(t.status)).length;

  const onDragEnter = (e: DragEvent) => {
    if (!e.dataTransfer.types.includes('Files')) return;
    dragDepth.current += 1;
    setDragging(true);
  };
  const onDragLeave = () => {
    dragDepth.current = Math.max(0, dragDepth.current - 1);
    if (dragDepth.current === 0) setDragging(false);
  };
  const onDrop = (e: DragEvent) => {
    dragDepth.current = 0;
    setDragging(false);
    if (!e.dataTransfer.files.length) return;
    e.preventDefault();
    void upload(e.dataTransfer.files);
    if (view !== 'works') onView('works');
  };

  return (
    <div className={`library-drop${dragging ? ' dragging' : ''}`} onDragEnter={onDragEnter} onDragOver={(e) => e.preventDefault()} onDragLeave={onDragLeave} onDrop={onDrop}>
      <div className="page-head">
        <div>
          <h1 className="page-title">{view === 'tasks' ? tr('任务') : tr('作品')}</h1>
          <div className="page-sub">
            {view === 'tasks' ? (
              tasks.length ? tr('{n} 条执行记录', { n: tasks.length }) : tr('还没有任务')
            ) : (
              <>
                {pagingLoaded
                  ? total
                    ? tr('{n} 件作品', { n: total })
                    : tr('还没有作品')
                  : assets.length
                    ? tr('{n} 件作品', { n: assets.length })
                    : tr('还没有作品')}
                {runningCount ? ` · ${tr('{n} 个任务进行中', { n: runningCount })}` : ''}
              </>
            )}
          </div>
        </div>
        <div className="page-actions">
          <div className="seg" role="tablist" aria-label={tr('视图')}>
            <button type="button" role="tab" aria-selected={view === 'works'} className={view === 'works' ? 'active' : ''} onClick={() => onView('works')}>
              {tr('作品')}
            </button>
            <button type="button" role="tab" aria-selected={view === 'tasks'} className={view === 'tasks' ? 'active' : ''} onClick={() => onView('tasks')}>
              {tasks.length ? tr('任务 {n}', { n: tasks.length }) : tr('任务')}
            </button>
          </div>
          <button type="button" onClick={() => fileRef.current?.click()} disabled={!!uploading}>
            <Icon name="upload" size={14} /> {uploading ? tr('上传中…') : tr('上传')}
          </button>
          <input
            ref={fileRef}
            type="file"
            multiple
            hidden
            onChange={(e) => {
              void upload(e.target.files);
              e.currentTarget.value = '';
            }}
          />
        </div>
      </div>

      {view === 'works' && (
        <>
          <div className="library-tools">
            <div className="chips">
              {semantic
                ? SEM_KINDS.map((f) => (
                    <button key={f.id} type="button" className={semKind === f.id ? 'active' : ''} onClick={() => setSemKind(f.id)}>
                      {tr(f.label)}
                    </button>
                  ))
                : FILTERS.map((f) => (
                    <button key={f.id} type="button" className={filter === f.id ? 'active' : ''} onClick={() => setFilter(f.id)}>
                      {tr(f.label)}
                      {counts[f.id] ? ` ${counts[f.id]}` : ''}
                    </button>
                  ))}
            </div>
            <span className="spacer" />
            <div className="chips" style={{ marginRight: 8 }}>
              <label className="row gap-sm muted" style={{ fontSize: 11.5 }} title={tr('同时为无帧记录的视频抽帧（1 fps + 尾帧，上限 12 帧）')}>
                <input type="checkbox" checked={idxVideos} disabled={idxBusy || !!idxInfo?.running} onChange={(e) => setIdxVideos(e.target.checked)} />
                {tr('视频帧')}
              </label>
              <label className="row gap-sm muted" style={{ fontSize: 11.5 }} title={tr('忽略已有记录，重新嵌入全部内容')}>
                <input type="checkbox" checked={idxForce} disabled={idxBusy || !!idxInfo?.running} onChange={(e) => setIdxForce(e.target.checked)} />
                {tr('强制重建')}
              </label>
              <button
                type="button"
                onClick={() => void startEmbedIndex()}
                disabled={idxBusy || !!idxInfo?.running}
                title={
                  idxInfo && !idxInfo.available
                    ? tr('需要本地嵌入模型：vivat embed install')
                    : tr('建立或更新本地嵌入索引（不自动运行，按需开启；消耗 GPU/CPU）')
                }
              >
                {idxBusy || idxInfo?.running
                  ? tr('建立索引中…')
                  : idxInfo?.index?.exists
                    ? (idxInfo.index.pending ?? 0) > 0
                      ? tr('更新嵌入索引 {n}（待 {p}）', { n: idxInfo.index.records ?? 0, p: idxInfo.index.pending ?? 0 })
                      : (idxInfo.index.orphaned ?? 0) > 0
                        ? tr('更新嵌入索引 {n}（清理 {p}）', { n: idxInfo.index.records ?? 0, p: idxInfo.index.orphaned ?? 0 })
                        : tr('更新嵌入索引 {n}', { n: idxInfo.index.records ?? 0 })
                    : (idxInfo?.index?.pending ?? 0) > 0
                      ? tr('建立嵌入索引 {n}', { n: idxInfo?.index?.pending ?? 0 })
                      : tr('建立嵌入索引')}
              </button>
              <button
                type="button"
                className={semantic ? 'active' : ''}
                onClick={() =>
                  setSemantic((v) => {
                    const next = !v;
                    if (!next) setSimilarTo('');
                    return next;
                  })
                }
                title={tr('按语义搜索（本地嵌入索引）')}
              >
                {tr('语义')}
              </button>
              {semantic && similarTo && (
                <button type="button" className="active" onClick={() => setSimilarTo('')} title={tr('清除以图搜图')}>
                  {tr('相似：{id} ×', { id: similarTo.length > 14 ? similarTo.slice(0, 14) + '…' : similarTo })}
                </button>
              )}
            </div>
            <input
              className="library-search"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                if (similarTo) setSimilarTo('');
              }}
              placeholder={semantic ? tr('语义搜索 描述作品内容') : tr('搜索 名称 / 模型 / 类型 / 来源')}
              aria-label={tr('搜索作品')}
            />
          </div>

          {semantic ? (
            !debouncedSearch && !similarTo ? (
              <div className="empty" style={{ minHeight: '30vh' }}>
                <div className="empty-hint">{tr('输入描述，按语义查找作品（如：红色方块 海报）')}</div>
              </div>
            ) : semError ? (
              <div className="empty" style={{ minHeight: '30vh' }}>
                <div className="empty-hint">{semError}</div>
              </div>
            ) : semLoading && semHits.length === 0 ? (
              <div className="empty" style={{ minHeight: '30vh' }}>
                <div className="empty-hint">{tr('正在语义搜索…')}</div>
              </div>
            ) : semHits.length === 0 ? (
              <div className="empty" style={{ minHeight: '30vh' }}>
                <div className="empty-hint">{tr('没有语义匹配的作品。')}</div>
              </div>
            ) : (
              <div className="gallery">
                {semHits.map((h) => (
                  <button
                    key={h.id}
                    type="button"
                    className="tile"
                    onClick={() => {
                      if ((h.kind === 'frame' || h.kind === 'transcript') && h.assetId && typeof h.atSec === 'number') {
                        setSeekAt(h.atSec);
                        setSelectedId(h.assetId);
                        return;
                      }
                      setSeekAt(undefined);
                      if (h.asset) setSelectedId(h.asset.id);
                    }}
                    title={h.id}
                  >
                    <div className="tile-media">
                      {h.kind === 'frame' && h.assetId && typeof h.atSec === 'number' ? (
                        <img
                          src={'/api/assets/' + encodeURIComponent(h.assetId) + '/frame?at=' + h.atSec + '&max_edge=480'}
                          alt=""
                          loading="lazy"
                        />
                      ) : h.asset ? (
                        <TileMedia asset={h.asset} />
                      ) : (
                        <span className="tile-glyph">
                          <Icon name="text" size={22} />
                        </span>
                      )}
                    </div>
                    <div className="tile-caption">
                      <span className="tile-name">
                        {Math.round(h.score * 100)}% · {h.engine === 'ocr' ? tr('OCR 字幕') : h.engine === 'asr' ? tr('ASR 转写') : tr(HIT_KIND[h.kind] || h.kind)}
                        {h.keyword ? ' · ' + tr('关键词') : ''}
                      </span>
                      <span className="tile-meta">
                        {(h.text || (h.asset ? assetLabel(h.asset, tr) : h.id)).slice(0, 80)}
                        {h.atSec && !(h.text || '').includes('@') ? ` · @${h.atSec.toFixed(1)}s` : ''}
                      </span>
                    </div>
                  </button>
                ))}
              </div>
            )
          ) : libraryEmpty ? (
            <div className="empty" style={{ minHeight: '46vh' }}>
              <Icon name="grid" size={26} />
              <div className="empty-title">{tr('这里还很安静')}</div>
              <div className="empty-hint">{tr('去「生成」做第一件作品；也可以把文件拖到这里，或点右上角上传。')}</div>
            </div>
          ) : pageAssets.length === 0 ? (
            <div className="empty" style={{ minHeight: '30vh' }}>
              <div className="empty-hint">{tr('没有符合条件的作品。')}</div>
            </div>
          ) : (
            <div className="gallery">
              {pageAssets.map((a) => (
                <button key={a.id} type="button" className="tile" onClick={() => setSelectedId(a.id)} title={a.id}>
                  <div className="tile-media">
                    <TileMedia asset={a} />
                  </div>
                  <div className="tile-caption">
                    <span className="tile-name">{assetLabel(a, tr)}</span>
                    <span className="tile-meta">
                      {fmtBytes(a.size)} · {relTime(a.createdAt)}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}

          {!semantic && total > 0 && (
            <div className="pager" style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 10, marginTop: 16 }}>
              <button type="button" className="sm" disabled={offset <= 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
                {tr('上一页')}
              </button>
              <span className="page-sub">
                {tr('第 {from}-{to} 件，共 {n} 件', { from: offset + 1, to: Math.min(offset + pageAssets.length, total), n: total })}
              </span>
              <button type="button" className="sm" disabled={!hasMore} onClick={() => setOffset(offset + PAGE_SIZE)}>
                {tr('下一页')}
              </button>
            </div>
          )}
        </>
      )}

      {view === 'tasks' && (
        <>
          <div className="library-tools">
            <div className="chips">
              {[
                { id: 'all', label: '全部' },
                { id: 'generate', label: '生成 / 转写' },
                { id: 'index', label: '索引' },
                { id: 'export', label: '导出' },
              ].map((k) => (
                <button key={k.id} type="button" className={taskKind === k.id ? 'active' : ''} onClick={() => setTaskKind(k.id)}>
                  {tr(k.label)}
                </button>
              ))}
            </div>
            <span className="spacer" />
            <button type="button" className="sm ghost" disabled={pruning} onClick={() => void pruneTasks()}>
              {pruning ? tr('清理中…') : tr('清理 7 天前的已结束任务')}
            </button>
          </div>
          {tasks.length === 0 ? (
            <div className="empty" style={{ minHeight: '40vh' }}>
              <div className="empty-title">{tr('还没有任务')}</div>
              <div className="empty-hint">{tr('每次生成都会留下一条记录：状态、耗时与费用都在这里。')}</div>
            </div>
          ) : (
            <div className="task-list">
              {tasks.map((task) => {
                const cost = jobCost(task, tr);
                const dur = shortDuration(task.createdAt, task.finishedAt || task.updatedAt);
                const capKey = CAP_LABEL[task.capability || ''];
                return (
                  <div className="task-row" key={task.id} title={task.id}>
                    <span className={`status-dot ${dotClass(task.status)}`} />
                    <div className="task-main">
                      <div className="task-title">
                        {task.kind === 'export' ? tr('导出') : capKey ? tr(capKey) : task.capability || task.kind || tr('任务')}
                        <span className="mono">
                          {task.kind === 'export'
                            ? [task.preset, task.out].filter(Boolean).join(' · ')
                            : task.model || task.provider || ''}
                        </span>
                      </div>
                      <div className={`task-sub${task.status === 'failed' ? ' err' : ''}`}>
                        {relTime(task.createdAt)}
                        {dur ? ` · ${dur}` : ''}
                        {task.status === 'running' && typeof task.progress === 'number' && task.progress > 0
                          ? ` · ${Math.round(task.progress * 100)}%`
                          : ''}
                        {task.stage && task.status === 'running' ? ` · ${task.stage}` : ''}
                        {task.error ? ` · ${task.error}` : ''}
                      </div>
                    </div>
                    {(task.assets || []).length > 0 && (
                      <div className="task-thumbs">
                        {(task.assets || []).slice(0, 3).map((aid) => (
                          <button key={aid} type="button" onClick={() => { setSelectedId(aid); onView('works'); }} title={tr('查看作品')}>
                            <TaskThumb id={aid} />
                          </button>
                        ))}
                      </div>
                    )}
                    <div className="task-meta">
                      {!TERMINAL.has(task.status) && (
                        <button type="button" className="sm ghost" onClick={() => void cancelTask(task.id)} title={tr('取消运行中的任务')}>
                          {tr('取消')}
                        </button>
                      )}
                      {traces[task.id] && (
                        <button type="button" className="sm ghost" onClick={() => setTraceOpen(task.id)} title={tr('查看上游 HTTP Trace')}>
                          Trace
                        </button>
                      )}
                      <span>{statusLabel(task.status, tr)}</span>
                      {cost ? <span>{cost}</span> : null}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </>
      )}

      {traceOpen && <TraceViewer jobId={traceOpen} onClose={() => setTraceOpen('')} />}

      {selected && (
        <>
          <div className="drawer-backdrop" onClick={() => setSelectedId('')} />
          <aside className="drawer" aria-label={tr('作品详情')}>
            <header className="drawer-head">
              <span className="drawer-kicker">{CAP_LABEL[selected.mediaType] ? tr(CAP_LABEL[selected.mediaType]!) : selected.mediaType || tr('文件')}</span>
              <button type="button" className="icon-btn" onClick={() => setSelectedId('')} aria-label={tr('关闭')}>
                <Icon name="close" size={16} />
              </button>
            </header>
            <div className="drawer-body">
              <MediaPreview asset={selected} startAt={seekAt} />
              <div className="drawer-actions">
                {selected.mediaType !== 'other' && (
                  <button type="button" className="primary sm" onClick={() => useAsRef(selected)}>
                    {tr('用作参考')}
                  </button>
                )}
                {selected.mediaType === 'image' && (
                  <button
                    type="button"
                    className="sm"
                    onClick={() => {
                      setSimilarTo(selected.id);
                      setSearch('');
                      setSemantic(true);
                      setSelectedId('');
                    }}
                    title={tr('以图搜图：在当前嵌入索引里找相似作品')}
                  >
                    <Icon name="search" size={13} /> {tr('找相似')}
                  </button>
                )}
                <a className="btn sm" href={assetURL(selected.id)} target="_blank" rel="noreferrer">
                  <Icon name="external" size={13} /> {tr('打开')}
                </a>
                <button type="button" className="sm" onClick={() => copy(assetRef(selected.id), ` ${tr('引用')}`)}>
                  <Icon name="copy" size={13} /> {tr('复制引用')}
                </button>
                <button type="button" className="sm" disabled={ossBusy === selected.id} onClick={() => void copyOSSURL(selected)} title={tr('上传到已配置的对象存储（OSS）并复制可访问 URL；未配置时会报错')}>
                  <Icon name="copy" size={13} /> {ossBusy === selected.id ? tr('物化中…') : tr('复制 OSS URL')}
                </button>
                {(selected.mediaType === 'video' || selected.mediaType === 'image') && (
                  <button
                    type="button"
                    className="sm"
                    disabled={ocrBusy === selected.id}
                    onClick={() => void runOCR(selected)}
                    title={tr('本地 PP-OCRv6 识别画面字幕/文字并保存 SRT 字幕资产（需已安装 OCR 模型：vivat ocr install）')}
                  >
                    <Icon name="text" size={13} /> {ocrBusy === selected.id ? tr('OCR 识别中…') : tr('识别字幕 (OCR)')}
                  </button>
                )}
                <button type="button" className="sm danger" onClick={() => void removeAsset(selected)}>
                  <Icon name="trash" size={13} /> {tr('删除')}
                </button>
              </div>
              <dl className="meta-list">
                <dt>{tr('资产 ID')}</dt>
                <dd className="mono" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <span style={{ overflowWrap: 'anywhere' }}>{selected.id}</span>
                  <button type="button" className="icon-btn sm" onClick={() => copy(selected.id, ' ID')} title={tr('复制 ID')}>
                    <Icon name="copy" size={12} />
                  </button>
                </dd>
                <dt>{tr('来源')}</dt>
                <dd>{assetLabel(selected, tr)}{selected.source?.provider ? ` · ${selected.source.provider}` : ''}</dd>
                <dt>{tr('类型')}</dt>
                <dd>{selected.mime || selected.mediaType}</dd>
                <dt>{tr('大小')}</dt>
                <dd>{fmtBytes(selected.size)}</dd>
                <dt>{tr('时间')}</dt>
                <dd>{relTime(selected.createdAt)}</dd>
              </dl>
            </div>
          </aside>
        </>
      )}
    </div>
  );
}
