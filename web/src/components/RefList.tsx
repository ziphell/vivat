import { useState } from 'react';
import type { Asset } from '../api';

const ACCEPT: Record<string, string[]> = {
  image: ['image'],
  video: ['video'],
  audio: ['audio'],
  srt: ['text'],
  text: ['text'],
  any: ['image', 'video', 'audio', 'text'],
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
}: {
  label?: string;
  values: string[];
  onChange: (next: string[]) => void;
  assets?: Asset[];
  accept?: string;
  hint?: string;
}) {
  const [manual, setManual] = useState('');
  const [pick, setPick] = useState('');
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

  return (
    <div className="field" style={{ display: 'grid', gap: 4, fontSize: 12, color: 'var(--muted)' }}>
      {label && <span className="lab">{label}</span>}
      <div className="ref-list">
        {values.map((v, i) => (
          <div className="ref-row" key={i}>
            <input value={v} onChange={(e) => setAt(i, e.target.value)} placeholder="asset:<id> | path | URL" />
            <button type="button" className="sm ghost" onClick={() => setAt(i, '')} title="remove">
              ✕
            </button>
          </div>
        ))}
        <div className="ref-row">
          <select value={pick} onChange={(e) => setPick(e.target.value)}>
            <option value="">{opts.length ? `pick ${accept === 'any' ? '' : accept} asset… (${opts.length})` : 'no matching assets yet'}</option>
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
            + asset
          </button>
        </div>
        <div className="ref-row">
          <input
            value={manual}
            onChange={(e) => setManual(e.target.value)}
            placeholder="or type a path / URL / asset:<id>"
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
            + add
          </button>
        </div>
      </div>
      {hint && <span className="muted" style={{ fontWeight: 400 }}>{hint}</span>}
    </div>
  );
}
