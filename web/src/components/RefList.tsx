import { useState } from 'react';
import type { Asset } from '../api';
import { useI18n } from '../ui/i18n';

const ACCEPT: Record<string, string[]> = {
  image: ['image'],
  video: ['video'],
  audio: ['audio'],
  srt: ['text'],
  text: ['text'],
  any: ['image', 'video', 'audio', 'text'],
};

const FILE_ACCEPT: Record<string, string> = {
  image: 'image/*',
  video: 'video/*',
  audio: 'audio/*',
  srt: '.srt,.vtt,.txt',
  text: '.txt,.md,.json,.srt',
  any: 'image/*,video/*,audio/*,.srt,.vtt,.txt,.md,.json',
};

/**
 * Editable list of media references (`asset:<id>` | local path | URL) with an
 * asset-picker row fed from the local asset library.
 */
export function RefList({
  label,
  values,
  onChange,
  assets,
  accept = 'any',
  hint,
  uploadScope,
}: {
  label?: string;
  values: string[];
  onChange: (next: string[]) => void;
  assets?: Asset[];
  accept?: string;
  hint?: string;
  /** when set (e.g. "attachment"), show an upload button targeting /api/assets?scope=… */
  uploadScope?: string;
}) {
  const { t } = useI18n();
  const [manual, setManual] = useState('');
  const [pick, setPick] = useState('');
  const [uploading, setUploading] = useState(false);
  const [uploadErr, setUploadErr] = useState('');
  const kinds = ACCEPT[accept] || ACCEPT.any;
  const opts = (assets || []).filter((a) => kinds.includes(a.mediaType));

  const setAt = (i: number, v: string) => {
    const next = values.slice();
    if (v.trim() === '') next.splice(i, 1);
    else next[i] = v;
    onChange(next);
  };
  const add = (ref: string) => {
    const trimmed = ref.trim();
    if (!trimmed || values.includes(trimmed)) return;
    onChange([...values, trimmed]);
  };
  const uploadFiles = async (files: FileList | null) => {
    if (!files || !files.length || !uploadScope) return;
    setUploading(true);
    setUploadErr('');
    let next = values.slice();
    try {
      for (const f of Array.from(files)) {
        const fd = new FormData();
        fd.append('file', f, f.name);
        const res = await fetch('/api/assets?scope=' + encodeURIComponent(uploadScope), { method: 'POST', body: fd });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data?.error || 'HTTP ' + res.status);
        const ref = 'asset:' + data.asset.id;
        if (!next.includes(ref)) next = [...next, ref];
      }
      onChange(next);
    } catch (e: any) {
      setUploadErr(e?.message || String(e));
    } finally {
      setUploading(false);
    }
  };

  return (
    <div className="field" style={{ display: 'grid', gap: 4, fontSize: 12, color: 'var(--muted)' }}>
      {label && <span className="lab">{label}</span>}
      <div className="ref-list">
        {values.map((v, i) => (
          <div className="ref-row" key={i}>
            <input value={v} onChange={(e) => setAt(i, e.target.value)} placeholder={t('asset:<id>、本地路径或 URL')} />
            <button type="button" className="sm ghost" onClick={() => setAt(i, '')} title={t('移除')}>
              ✕
            </button>
          </div>
        ))}
        <div className="ref-row">
          <select value={pick} onChange={(e) => setPick(e.target.value)}>
            <option value="">{opts.length ? t('从作品库选择（{n}）', { n: opts.length }) : t('作品库里还没有可用的素材')}</option>
            {opts.map((a) => (
              <option key={a.id} value={a.id}>
                {a.id} · {a.mediaType} · {a.mime || ''}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="sm"
            disabled={!pick}
            onClick={() => {
              add('asset:' + pick);
              setPick('');
            }}
          >
            {t('＋ 加入')}
          </button>
        </div>
        {uploadScope && (
          <div className="ref-row">
            <label className="sm" style={{ cursor: uploading ? 'default' : 'pointer', display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              {uploading ? t('上传中…') : t('上传本地文件（临时附件，不进作品库）')}
              <input
                type="file"
                hidden
                multiple
                disabled={uploading}
                accept={FILE_ACCEPT[accept] || FILE_ACCEPT.any}
                onChange={(e) => {
                  void uploadFiles(e.target.files);
                  e.target.value = '';
                }}
              />
            </label>
            {uploadErr && <span style={{ color: 'var(--danger, #c33)' }}>{uploadErr}</span>}
          </div>
        )}
        <div className="ref-row">
          <input
            value={manual}
            onChange={(e) => setManual(e.target.value)}
            placeholder={t('或输入路径 / URL / asset:<id>')}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                add(manual);
                setManual('');
              }
            }}
          />
          <button
            type="button"
            className="sm"
            disabled={!manual.trim()}
            onClick={() => {
              add(manual);
              setManual('');
            }}
          >
            {t('＋ 加入')}
          </button>
        </div>
      </div>
      {hint && <span className="muted" style={{ fontWeight: 400 }}>{hint}</span>}
    </div>
  );
}
