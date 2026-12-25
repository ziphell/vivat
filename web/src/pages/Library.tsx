import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { api, assetRef, assetURL, fmtBytes, get, post, type Asset, type Job } from '../api';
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
  const [idxInfo, setIdxInfo] = useState<EmbedIndexInfo | null>(null);
  const [idxBusy, setIdxBusy] = useState(false);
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
      const r = await post('/api/embed/index', {});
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
    get('/api/tasks')
      .then((r) => setTasks(r.tasks || []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (view !== 'tasks') return;
    loadTasks();
    const timer = window.setInterval(loadTasks, 2500);
    return () => window.clearInterval(timer);
  }, [view, loadTasks]);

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
                        {Math.round(h.score * 100)}% · {tr(HIT_KIND[h.kind] || h.kind)}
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
