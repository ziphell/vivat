import { useEffect, useState } from 'react';
import { get, toolCall, type Asset, type ToolResult, type ToolRow } from '../api';
import { JsonView } from '../components/JsonView';
import { SchemaForm } from '../components/SchemaForm';
import { errorText, useToast } from '../components/Toast';

export function ToolsPage({ assets, refreshAssets }: { assets: Asset[]; refreshAssets: () => void }) {
  const push = useToast();
  const [tools, setTools] = useState<ToolRow[]>([]);
  const [meta, setMeta] = useState<any>(null);
  const [sel, setSel] = useState('');
  const [args, setArgs] = useState<Record<string, any>>({});
  const [res, setRes] = useState<ToolResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [showAll, setShowAll] = useState(false);

  const load = () => {
    get('/api/tools')
      .then((r) => {
        setMeta(r);
        const list: ToolRow[] = r.tools || [];
        setTools(list);
        setSel((cur) => {
          if (cur && list.some((t) => t.name === cur)) return cur;
          return list.find((t) => t.enabled)?.name || '';
        });
      })
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(load, [push]);

  const tool = tools.find((t) => t.name === sel);
  const shown = tools.filter((t) => showAll || t.enabled);

  const run = async () => {
    if (!sel) return;
    setBusy(true);
    setRes(null);
    try {
      const r = await toolCall(sel, args);
      setRes(r);
      if (r.isError) push(r.data?.error || r.error || r.text || sel + ' failed', 'err');
      else push(sel + ' ok', 'ok');
      refreshAssets();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>
          Tools <span className="badge">{meta?.enabled ?? '…'} enabled</span>
          {meta?.surface && <span className="badge brand" style={{ marginLeft: 6 }}>surface: {meta.surface}</span>}
        </h2>
        <div className="row">
          <label className="row gap-sm" style={{ fontSize: 12, color: 'var(--muted)' }}>
            <input type="checkbox" checked={showAll} onChange={(e) => setShowAll(e.target.checked)} /> show disabled
          </label>
          <button onClick={load}>Refresh</button>
        </div>
      </div>
      {meta?.packs && <p className="muted">packs: {(meta.packs || []).join(', ')} · each tool below is the same MCP handler agents call; forms are generated from its JSON schema.</p>}
      <div className="split">
        <div className="list">
          {shown.map((t) => (
            <button
              key={t.name}
              className={'list-item' + (sel === t.name ? ' active' : '')}
              onClick={() => {
                setSel(t.name);
                setArgs({});
                setRes(null);
              }}
              style={t.enabled ? undefined : { opacity: 0.55 }}
            >
              <span className="name">
                {t.title || t.name}
                {!t.enabled && <span className="badge" style={{ marginLeft: 6 }}>{t.gateReason ? 'unavailable' : 'disabled'}</span>}
              </span>
              <span className="meta">
                <code>{t.name}</code> · {t.pack}
                {t.writesConfig ? ' · writes config' : ''}
              </span>
              {t.gateReason && <span className="meta" style={{ color: 'var(--warn)' }}>{t.gateReason}</span>}
            </button>
          ))}
        </div>
        <div>
          {!tool ? (
            <div className="card muted">Select a tool.</div>
          ) : (
            <div className="card">
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <h3 style={{ margin: 0 }}>{tool.title || tool.name} <span className="mono" style={{ fontWeight: 400 }}>{tool.name}</span></h3>
                <div className="row">
                  {tool.writesConfig && <span className="badge warn">writes config</span>}
                  {!tool.enabled && <span className="badge err">disabled</span>}
                </div>
              </div>
              <p className="muted" style={{ marginTop: 6 }}>{tool.description}</p>
              <SchemaForm schema={tool.inputSchema} value={args} onChange={setArgs} assets={assets} />
              <div className="row" style={{ marginTop: 12 }}>
                <button className="primary" disabled={busy || !tool.enabled} onClick={run}>
                  {busy ? 'running…' : 'Run ' + tool.name}
                </button>
                <button onClick={() => { setArgs({}); setRes(null); }}>Reset</button>
                {!tool.enabled && <span className="muted">not callable in this daemon (disabled or outside the bound surface)</span>}
              </div>
              {res && (
                <div style={{ marginTop: 12 }}>
                  <div className="row" style={{ marginBottom: 6 }}>
                    <span className={'badge ' + (res.isError ? 'err' : 'ok')}>{res.isError ? 'error' : 'ok'}</span>
                    <span className="muted">result</span>
                  </div>
                  {res.data?.error && <div style={{ color: 'var(--err)', marginBottom: 6 }}>{res.data.error}</div>}
                  {res.data !== undefined ? <JsonView value={res.data} /> : <pre className="text">{res.text}</pre>}
                  {res.data !== undefined && res.text && typeof res.text === 'string' && (
                    <details>
                      <summary>raw text</summary>
                      <pre className="text">{res.text}</pre>
                    </details>
                  )}
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
