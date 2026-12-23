import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from 'react';
import { api, assetRef, assetURL, fmtBytes, get, type Asset, type Job } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';
import { relTime, shortDuration } from '../ui/format';
import { Icon, mediaIcon } from '../ui/icons';

type View = 'works' | 'tasks';

const FILTERS: { id: string; label: string }[] = [
  { id: 'all', label: '全部' },
  { id: 'image', label: '图像' },
  { id: 'video', label: '视频' },
  { id: 'audio', label: '音频' },
  { id: 'text', label: '文本' },
];

const CAP_LABEL: Record<string, string> = {
  image: '图像',
  video: '视频',
  audio: '音频',
  transcription: '转写',
  text: '文本',
};

function assetLabel(a: Asset): string {
  const kind = a.source?.kind;
  if (kind === 'generate') return a.source?.model || '生成';
  if (kind === 'render') return '时间线渲染';
  if (kind === 'upload' || kind === 'add' || kind === 'import') return '上传';
  if (a.source?.name) return a.source.name;
  return CAP_LABEL[a.mediaType] || a.mediaType || '文件';
}

function jobCost(t: Job): string {
  if (t.billing && t.billing.cost && t.billing.status !== 'unpriced') {
    return `${t.billing.cost} ${t.billing.currency || ''}`.trim() + (t.billing.status === 'partial' ? '（部分）' : '');
  }
  if (t.quote && t.quote.cost) return `~${t.quote.cost} ${t.quote.currency || ''}`.trim();
  return '';
}

function statusLabel(s: string): string {
  switch (s) {
    case 'running': return '生成中';
    case 'succeeded': return '完成';
    case 'failed': return '失败';
    case 'canceled': return '已取消';
    case 'interrupted': return '已中断';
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
  const url = assetURL(asset.id);
  if (asset.mediaType === 'image') return <img src={url} alt="" loading="lazy" />;
  if (asset.mediaType === 'video') {
    return (
      <>
        <video src={url + '#t=0.1'} muted playsInline preload="metadata" />
        <span className="tile-kind">视频</span>
      </>
    );
  }
  if (asset.mediaType === 'audio') {
    return (
      <span className="tile-glyph">
        <Icon name="music" size={22} />
        音频
      </span>
    );
  }
  if (asset.mediaType === 'text') {
    return (
      <span className="tile-glyph">
        <Icon name="text" size={22} />
        文本
      </span>
    );
  }
  return (
    <span className="tile-glyph">
      <Icon name="folder" size={22} />
      {asset.mime || '文件'}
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
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [tasks, setTasks] = useState<Job[]>([]);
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

  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    return assets.filter((a) => {
      if (filter !== 'all' && a.mediaType !== filter) return false;
      if (!q) return true;
      return (
        a.id.toLowerCase().includes(q) ||
        (a.mime || '').toLowerCase().includes(q) ||
        (a.source?.name || '').toLowerCase().includes(q) ||
        (a.source?.model || '').toLowerCase().includes(q)
      );
    });
  }, [assets, filter, search]);

  const selected = selectedId ? assets.find((a) => a.id === selectedId) || null : null;

  const counts = useMemo(() => {
    const m: Record<string, number> = { all: assets.length };
    for (const a of assets) m[a.mediaType] = (m[a.mediaType] || 0) + 1;
    return m;
  }, [assets]);

  const upload = async (files: FileList | File[] | null) => {
    if (!files) return;
    const list = Array.from(files);
    if (!list.length) return;
    let ok = 0;
    for (const f of list) {
      setUploading(`正在上传 ${f.name}（${fmtBytes(f.size)}）…`);
      try {
        const fd = new FormData();
        fd.append('file', f, f.name);
        await api('/api/assets', { method: 'POST', body: fd });
        ok += 1;
      } catch (e) {
        push(`上传失败：${errorText(e)}`, 'err');
      }
    }
    setUploading('');
    if (ok) {
      push(`已上传 ${ok} 个文件`, 'ok');
      refreshAssets();
    }
  };

  const copy = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => push(`已复制${label}`, 'ok'),
      () => push('复制失败', 'err'),
    );
  };

  const removeAsset = async (a: Asset) => {
    if (!confirm(`删除作品 ${a.id}？本地文件会一并移除。`)) return;
    try {
      await api('/api/assets/' + encodeURIComponent(a.id), { method: 'DELETE' });
      push('已删除', 'ok');
      if (selectedId === a.id) setSelectedId('');
      refreshAssets();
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
          <h1 className="page-title">作品</h1>
          <div className="page-sub">
            {assets.length ? `${assets.length} 件作品` : '还没有作品'}
            {runningCount ? ` · ${runningCount} 个任务进行中` : ''}
          </div>
        </div>
        <div className="page-actions">
          <div className="seg" role="tablist" aria-label="视图">
            <button type="button" role="tab" aria-selected={view === 'works'} className={view === 'works' ? 'active' : ''} onClick={() => onView('works')}>
              作品
            </button>
            <button type="button" role="tab" aria-selected={view === 'tasks'} className={view === 'tasks' ? 'active' : ''} onClick={() => onView('tasks')}>
              任务{tasks.length ? ` ${tasks.length}` : ''}
            </button>
          </div>
          <button type="button" onClick={() => fileRef.current?.click()} disabled={!!uploading}>
            <Icon name="upload" size={14} /> {uploading ? '上传中…' : '上传'}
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
              {FILTERS.map((f) => (
                <button key={f.id} type="button" className={filter === f.id ? 'active' : ''} onClick={() => setFilter(f.id)}>
                  {f.label}
                  {counts[f.id] ? ` ${counts[f.id]}` : ''}
                </button>
              ))}
            </div>
            <span className="spacer" />
            <input className="library-search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="搜索 模型 / 类型 / ID" aria-label="搜索作品" />
          </div>

          {assets.length === 0 ? (
            <div className="empty" style={{ minHeight: '46vh' }}>
              <Icon name="grid" size={26} />
              <div className="empty-title">这里还很安静</div>
              <div className="empty-hint">去「生成」做第一件作品；也可以把文件拖到这里，或点右上角上传。</div>
            </div>
          ) : shown.length === 0 ? (
            <div className="empty" style={{ minHeight: '30vh' }}>
              <div className="empty-hint">没有符合条件的作品。</div>
            </div>
          ) : (
            <div className="gallery">
              {shown.map((a) => (
                <button key={a.id} type="button" className="tile" onClick={() => setSelectedId(a.id)} title={a.id}>
                  <div className="tile-media">
                    <TileMedia asset={a} />
                  </div>
                  <div className="tile-caption">
                    <span className="tile-name">{assetLabel(a)}</span>
                    <span className="tile-meta">
                      {fmtBytes(a.size)} · {relTime(a.createdAt)}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
        </>
      )}

      {view === 'tasks' && (
        <>
          {tasks.length === 0 ? (
            <div className="empty" style={{ minHeight: '40vh' }}>
              <div className="empty-title">还没有任务</div>
              <div className="empty-hint">每次生成都会留下一条记录：状态、耗时与费用都在这里。</div>
            </div>
          ) : (
            <div className="task-list">
              {tasks.map((t) => {
                const cost = jobCost(t);
                const dur = shortDuration(t.createdAt, t.finishedAt || t.updatedAt);
                return (
                  <div className="task-row" key={t.id} title={t.id}>
                    <span className={`status-dot ${dotClass(t.status)}`} />
                    <div className="task-main">
                      <div className="task-title">
                        {CAP_LABEL[t.capability || ''] || t.capability || t.kind || '任务'}
                        <span className="mono">{t.model || t.provider || ''}</span>
                      </div>
                      <div className={`task-sub${t.status === 'failed' ? ' err' : ''}`}>
                        {relTime(t.createdAt)}
                        {dur ? ` · ${dur}` : ''}
                        {t.stage && t.status === 'running' ? ` · ${t.stage}` : ''}
                        {t.error ? ` · ${t.error}` : ''}
                      </div>
                    </div>
                    {(t.assets || []).length > 0 && (
                      <div className="task-thumbs">
                        {(t.assets || []).slice(0, 3).map((aid) => (
                          <button key={aid} type="button" onClick={() => { setSelectedId(aid); onView('works'); }} title="查看作品">
                            <TaskThumb id={aid} />
                          </button>
                        ))}
                      </div>
                    )}
                    <div className="task-meta">
                      <span>{statusLabel(t.status)}</span>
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
          <aside className="drawer" aria-label="作品详情">
            <header className="drawer-head">
              <span className="drawer-kicker">{CAP_LABEL[selected.mediaType] || selected.mediaType || '文件'}</span>
              <button type="button" className="icon-btn" onClick={() => setSelectedId('')} aria-label="关闭">
                <Icon name="close" size={16} />
              </button>
            </header>
            <div className="drawer-body">
              <MediaPreview asset={selected} />
              <div className="drawer-actions">
                {selected.mediaType !== 'other' && (
                  <button type="button" className="primary sm" onClick={() => useAsRef(selected)}>
                    用作参考
                  </button>
                )}
                <a className="btn sm" href={assetURL(selected.id)} target="_blank" rel="noreferrer">
                  <Icon name="external" size={13} /> 打开
                </a>
                <button type="button" className="sm" onClick={() => copy(assetRef(selected.id), '引用')}>
                  <Icon name="copy" size={13} /> 复制引用
                </button>
                <button type="button" className="sm danger" onClick={() => void removeAsset(selected)}>
                  <Icon name="trash" size={13} /> 删除
                </button>
              </div>
              <dl className="meta-list">
                <dt>资产 ID</dt>
                <dd className="mono" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <span style={{ overflowWrap: 'anywhere' }}>{selected.id}</span>
                  <button type="button" className="icon-btn sm" onClick={() => copy(selected.id, ' ID')} title="复制 ID">
                    <Icon name="copy" size={12} />
                  </button>
                </dd>
                <dt>来源</dt>
                <dd>{assetLabel(selected)}{selected.source?.provider ? ` · ${selected.source.provider}` : ''}</dd>
                <dt>类型</dt>
                <dd>{selected.mime || selected.mediaType}</dd>
                <dt>大小</dt>
                <dd>{fmtBytes(selected.size)}</dd>
                <dt>时间</dt>
                <dd>{relTime(selected.createdAt)}</dd>
              </dl>
            </div>
          </aside>
        </>
      )}
    </div>
  );
}
