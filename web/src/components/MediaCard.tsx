import { useEffect, useRef, useState } from 'react';
import { assetURL, extractAssetId, get, fmtBytes, fmtTime, type Asset } from '../api';
import { useI18n } from '../ui/i18n';

/** Media surface for an asset (image/video/audio preview, text snippet). */
export function MediaPreview({ asset, id, startAt }: { asset?: Asset | null; id?: string; startAt?: number }) {
  const { t } = useI18n();
  const [a, setA] = useState<Asset | null>(asset ?? null);
  const [text, setText] = useState<string | null>(null);
  const [err, setErr] = useState('');
  const videoRef = useRef<HTMLVideoElement | null>(null);

  useEffect(() => {
    if (asset) {
      setA(asset);
      return;
    }
    if (!id) {
      setA(null);
      return;
    }
    let cancel = false;
    get('/api/assets/' + encodeURIComponent(id))
      .then((r) => {
        if (!cancel) setA(r.asset as Asset);
      })
      .catch((e) => {
        if (!cancel) setErr(String(e?.message || e));
      });
    return () => {
      cancel = true;
    };
  }, [asset, id]);

  useEffect(() => {
    setText(null);
    if (!a || a.mediaType !== 'text') return;
    let cancel = false;
    fetch(assetURL(a.id))
      .then((r) => r.text())
      .then((t) => {
        if (!cancel) setText(t);
      })
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [a]);

  // Jump to a frame-search timestamp once the video metadata is ready.
  useEffect(() => {
    if (!a || a.mediaType !== 'video' || typeof startAt !== 'number' || startAt <= 0) return;
    const v = videoRef.current;
    if (!v) return;
    const seek = () => {
      try {
        v.currentTime = startAt;
      } catch {
        /* ignore */
      }
    };
    if (v.readyState >= 1) seek();
    else v.addEventListener('loadedmetadata', seek, { once: true });
    return () => v.removeEventListener('loadedmetadata', seek);
  }, [a, startAt]);

  if (err) return <div className="media-stage"><div className="placeholder">{t('无法载入：{err}', { err })}</div></div>;
  if (!a) return <div className="media-stage"><div className="placeholder">{t('正在载入 {id}…', { id: id || t('作品') })}</div></div>;
  const url = assetURL(a.id);
  switch (a.mediaType) {
    case 'image':
      return (
        <div className="media-stage">
          <img src={url} alt={a.id} />
        </div>
      );
    case 'video':
      return (
        <div className="media-stage">
          <video ref={videoRef} src={url} controls />
        </div>
      );
    case 'audio':
      return (
        <div className="media-stage">
          <audio src={url} controls />
        </div>
      );
    case 'text':
      return <pre className="text-preview">{text ?? t('（正在载入文本…）')}</pre>;
    default:
      return (
        <div className="media-stage">
          <div className="placeholder">{a.mime || 'binary'}</div>
        </div>
      );
  }
}

/** One result card for a generated/stored asset id. */
export function AssetResultCard({ id, asset }: { id: string; asset?: Asset }) {
  const aid = extractAssetId(id);
  return (
    <div className="card media-card">
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <span className="mono">{aid}</span>
        {asset && <span className="badge">{asset.mediaType}</span>}
      </div>
      <MediaPreview id={aid} asset={asset} />
      {asset && (
        <div className="muted">
          {asset.mime || ''} · {fmtBytes(asset.size)} · {fmtTime(asset.createdAt)}
        </div>
      )}
    </div>
  );
}
