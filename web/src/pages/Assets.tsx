import { useMemo, useState } from 'react';
import { api, assetRef, assetURL, fmtBytes, fmtTime, type Asset } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';

const FILTERS = ['all', 'image', 'video', 'audio', 'text', 'other'];

export function AssetsPage({
  assets,
  refreshAssets,
  onUseRef,
}: {
  assets: Asset[];
  refreshAssets: () => void;
  onUseRef: (accept: string, ref: string) => void;
}) {
  const push = useToast();
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [uploading, setUploading] = useState('');
  const [urlInfo, setUrlInfo] = useState<Record<string, string>>({});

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

  const upload = async (files: FileList | null) => {
    if (!files || !files.length) return;
    const list = Array.from(files);
    const ids: string[] = [];
    for (const f of list) {
      setUploading('uploading ' + f.name + ' (' + fmtBytes(f.size) + ')…');
      try {
        const fd = new FormData();
        fd.append('file', f, f.name);
        const r = await api('/api/assets', { method: 'POST', body: fd });
        ids.push(r.asset.id);
      } catch (e) {
        push('upload failed: ' + errorText(e), 'err');
        setUploading('');
        return;
      }
    }
    setUploading('stored: ' + ids.join(', '));
    push('uploaded ' + ids.length + ' asset(s)', 'ok');
    refreshAssets();
  };

  const copy = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => push('copied ' + label, 'ok'),
      () => push('copy failed — ' + text, 'err'),
    );
  };

  const remove = async (a: Asset) => {
    if (!confirm('Delete asset ' + a.id + '? This removes the local blob.')) return;
    try {
      await api('/api/assets/' + encodeURIComponent(a.id), { method: 'DELETE' });
      push('deleted ' + a.id, 'ok');
      refreshAssets();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const materialize = async (a: Asset) => {
    try {
      const r = await api('/api/assets/' + encodeURIComponent(a.id) + '/url', { method: 'POST' });
      setUrlInfo((m) => ({ ...m, [a.id]: r.url || JSON.stringify(r) }));
      push('url ready for ' + a.id, 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Assets <span className="badge">{assets.length}</span></h2>
        <button onClick={refreshAssets}>Refresh</button>
      </div>
      <div className="card" style={{ marginBottom: 12 }}>
        <div className="row">
          <input type="file" multiple style={{ maxWidth: 320 }} onChange={(e) => { upload(e.target.files); e.currentTarget.value = ''; }} />
          <span className="muted">{uploading || 'Files are stored content-addressed (same bytes → same asset id). CLI: vivat asset add <file>'}</span>
        </div>
      </div>
      <div className="toolbar">
        <div className="chips">
          {FILTERS.map((f) => (
            <button key={f} className={filter === f ? 'active' : ''} onClick={() => setFilter(f)}>
              {f}
            </button>
          ))}
        </div>
        <input style={{ maxWidth: 260 }} placeholder="search id / mime / model" value={search} onChange={(e) => setSearch(e.target.value)} />
      </div>
      {shown.length === 0 ? (
        <div className="card muted">No assets{assets.length ? ' match this filter.' : ' yet — upload one above or generate something.'}</div>
      ) : (
        <div className="grid">
          {shown.map((a) => (
            <div className="card asset-card" key={a.id}>
              <MediaPreview asset={a} />
              <div className="id">{a.id}</div>
              <div className="muted">
                {a.mediaType} · {a.mime || ''} · {fmtBytes(a.size)} · {fmtTime(a.createdAt)}
                {a.source?.model ? ' · ' + a.source.model : ''}
              </div>
              <div className="actions">
                <button className="sm" onClick={() => copy(assetRef(a.id), 'asset ref')}>copy ref</button>
                {a.mediaType !== 'other' && (
                  <button className="sm" onClick={() => onUseRef(a.mediaType === 'text' ? 'srt' : a.mediaType, assetRef(a.id))}>
                    use as ref
                  </button>
                )}
                <button className="sm" onClick={() => materialize(a)}>get URL</button>
                <a className="sm" style={{ alignSelf: 'center' }} href={assetURL(a.id)} target="_blank" rel="noreferrer">
                  open
                </a>
                <button className="sm danger" onClick={() => remove(a)}>delete</button>
              </div>
              {urlInfo[a.id] && (
                <div className="mono" style={{ wordBreak: 'break-all', background: 'var(--surface)', padding: 6, borderRadius: 6 }}>
                  {urlInfo[a.id]}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
