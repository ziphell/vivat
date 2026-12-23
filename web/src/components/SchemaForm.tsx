import { useEffect, useState } from 'react';
import type { Asset } from '../api';
import { RefList } from './RefList';
import { useI18n } from '../ui/i18n';

type JsonSchema = {
  type?: string;
  enum?: any[];
  oneOf?: JsonSchema[];
  properties?: Record<string, JsonSchema>;
  required?: string[];
  items?: JsonSchema;
  description?: string;
  minimum?: number;
  maximum?: number;
};

function acceptFor(name: string): string {
  if (/srt|subtitle/i.test(name)) return 'srt';
  if (/image|img|ref\b|^media$|images/i.test(name) && !/video|audio/i.test(name)) return 'image';
  if (/video/i.test(name)) return 'video';
  if (/audio/i.test(name)) return 'audio';
  return 'any';
}

function isRefArray(name: string, desc?: string): boolean {
  return (
    /(image_refs|video_refs|audio_refs|srt_refs|media|images|files|paths|assets)/i.test(name) ||
    /asset:|local path|URL/i.test(desc || '')
  );
}

function isLongText(name: string, desc?: string): boolean {
  return /(prompt|instructions|instruction|query|srt|text|content|story|script)/i.test(name) || (desc || '').length > 110;
}

function JsonObjectField({
  value,
  onChange,
  placeholder,
}: {
  value: any;
  onChange: (v: any) => void;
  placeholder?: string;
}) {
  const { t } = useI18n();
  const [draft, setDraft] = useState(value ? JSON.stringify(value, null, 2) : '');
  const [err, setErr] = useState('');
  useEffect(() => {
    setDraft(value ? JSON.stringify(value, null, 2) : '');
    setErr('');
  }, [value]);
  return (
    <div style={{ display: 'grid', gap: 2 }}>
      <textarea
        rows={2}
        value={draft}
        placeholder={placeholder || '{}'}
        onChange={(e) => {
          const text = e.target.value;
          setDraft(text);
          if (!text.trim()) {
            setErr('');
            onChange(undefined);
            return;
          }
          try {
            const parsed = JSON.parse(text);
            if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
              setErr(t('需要是 JSON 对象'));
              return;
            }
            setErr('');
            onChange(parsed);
          } catch (ex: any) {
            setErr(ex.message);
          }
        }}
      />
      {err && <span style={{ color: 'var(--err)', fontSize: 11 }}>{err}</span>}
    </div>
  );
}

function FieldControl({
  name,
  schema,
  value,
  onChange,
  assets,
}: {
  name: string;
  schema: JsonSchema;
  value: any;
  onChange: (v: any) => void;
  assets?: Asset[];
}) {
  const { t } = useI18n();
  const desc = schema.description || '';

  if (schema.enum && schema.enum.length > 0) {
    return (
      <select value={value === undefined || value === null ? '' : String(value)} onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value)}>
        <option value="">{t('默认')}</option>
        {schema.enum.map((v) => (
          <option key={String(v)} value={String(v)}>
            {String(v)}
          </option>
        ))}
      </select>
    );
  }

  // oneOf: union of simple types (e.g. media: string | array, frames: number | enum).
  if (schema.oneOf && schema.oneOf.length > 0) {
    const parts = schema.oneOf;
    const enumPart = parts.find((p) => p.enum);
    const numberPart = parts.find((p) => p.type === 'number' || p.type === 'integer');
    if (enumPart && numberPart) {
      return (
        <input
          value={value === undefined || value === null ? '' : String(value)}
          placeholder={enumPart.enum!.join(' | ') + ' | number'}
          onChange={(e) => {
            const raw = e.target.value.trim();
            if (raw === '') return onChange(undefined);
            if (numberPart && /^-?\d+(\.\d+)?$/.test(raw)) return onChange(Number(raw));
            onChange(raw);
          }}
        />
      );
    }
    return (
      <input
        value={value === undefined || value === null ? '' : typeof value === 'string' ? value : JSON.stringify(value)}
        placeholder={desc.slice(0, 90) || t('文本或 JSON 数组')}
        onChange={(e) => {
          const raw = e.target.value;
          if (raw.trim() === '') return onChange(undefined);
          onChange(raw);
        }}
      />
    );
  }

  switch (schema.type) {
    case 'boolean':
      return (
        <input
          type="checkbox"
          checked={!!value}
          onChange={(e) => onChange(e.target.checked ? true : undefined)}
          style={{ width: 'auto' }}
        />
      );
    case 'integer':
    case 'number':
      return (
        <input
          type="number"
          value={value === undefined || value === null ? '' : value}
          min={schema.minimum}
          max={schema.maximum}
          step={schema.type === 'integer' ? 1 : 'any'}
          onChange={(e) => {
            const raw = e.target.value;
            if (raw === '') return onChange(undefined);
            const n = Number(raw);
            onChange(isNaN(n) ? undefined : n);
          }}
        />
      );
    case 'array': {
      const itemType = schema.items?.type || 'string';
      if (itemType !== 'string' && itemType !== 'any' && itemType !== undefined) {
        return <JsonObjectField value={value} onChange={onChange} placeholder={t('JSON 数组')} />;
      }
      if (isRefArray(name, desc)) {
        return <RefList values={Array.isArray(value) ? value : []} onChange={onChange} assets={assets} accept={acceptFor(name)} />;
      }
      return (
        <textarea
          rows={2}
          value={Array.isArray(value) ? value.join('\n') : ''}
          placeholder="one per line"
          onChange={(e) => {
            const lines = e.target.value
              .split('\n')
              .map((x) => x.trim())
              .filter(Boolean);
            onChange(lines.length ? lines : undefined);
          }}
        />
      );
    }
    case 'object':
      return <JsonObjectField value={value} onChange={onChange} placeholder="{}" />;
    case 'string':
    default:
      if (isLongText(name, desc)) {
        return (
          <textarea
            rows={name === 'prompt' || name === 'instructions' ? 3 : 2}
            value={value ?? ''}
            placeholder={desc.slice(0, 120)}
            onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value)}
          />
        );
      }
      return (
        <input
          value={value ?? ''}
          placeholder={desc.slice(0, 120)}
          onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value)}
        />
      );
  }
}

/**
 * A small schema-driven form: renders one control per top-level property of an
 * object JSON Schema (the subset vivat's MCP tool schemas use).
 */
export function SchemaForm({
  schema,
  value,
  onChange,
  assets,
}: {
  schema: JsonSchema | undefined;
  value: Record<string, any>;
  onChange: (next: Record<string, any>) => void;
  assets?: Asset[];
}) {
  const { t } = useI18n();
  if (!schema || !schema.properties) return <div className="muted">{t('这个工具不需要参数。')}</div>;
  const required = new Set(schema.required || []);
  const names = Object.keys(schema.properties);
  const setField = (name: string, v: any) => {
    const next = { ...value };
    if (v === undefined) delete next[name];
    else next[name] = v;
    onChange(next);
  };
  return (
    <div style={{ display: 'grid', gap: 10 }}>
      {names.map((name) => {
        const prop = schema.properties![name] || {};
        const desc = prop.description || '';
        const isRef = prop.type === 'array' && isRefArray(name, desc);
        return (
          <label className="field" key={name}>
            <span className="lab">
              <span className="mono" style={{ color: 'var(--ink)' }}>{name}</span>
              {required.has(name) && <span className="req">*</span>}
              <span className="badge">{prop.type || (prop.oneOf ? 'choice' : 'any')}</span>
            </span>
            {isRef ? (
              <div>
                <RefList
                  values={Array.isArray(value[name]) ? value[name] : []}
                  onChange={(v) => setField(name, v.length ? v : undefined)}
                  assets={assets}
                  accept={acceptFor(name)}
                />
              </div>
            ) : (
              <FieldControl name={name} schema={prop} value={value[name]} onChange={(v) => setField(name, v)} assets={assets} />
            )}
            {desc && <span className="muted" style={{ fontWeight: 400 }}>{desc}</span>}
          </label>
        );
      })}
    </div>
  );
}
