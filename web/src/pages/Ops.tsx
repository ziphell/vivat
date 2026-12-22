import { useEffect, useState } from 'react';
import { del, get, post, put } from '../api';
import { JsonView } from '../components/JsonView';
import { errorText, useToast } from '../components/Toast';

type OpsTab = 'providers' | 'settings' | 'plugins' | 'surfaces' | 'prices' | 'usage' | 'doctor';
const OPS_TABS: OpsTab[] = ['providers', 'settings', 'plugins', 'surfaces', 'prices', 'usage', 'doctor'];

function parseJSONObject(text: string, name: string): Record<string, any> {
  if (!text.trim()) return {};
  let v: any;
  try {
    v = JSON.parse(text);
  } catch (e: any) {
    throw new Error(name + ': ' + e.message);
  }
  if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error(name + ' must be a JSON object');
  return v;
}

interface ProviderForm {
  id: string;
  protocol: string;
  apiKey: string;
  keyEnv: string;
  secretKey: string;
  baseUrl: string;
  models: string;
  headers: string;
  transport: string;
  defaults: string;
  clearApiKey: boolean;
  clearSecretKey: boolean;
}

const EMPTY_PROVIDER: ProviderForm = {
  id: '',
  protocol: '',
  apiKey: '',
  keyEnv: '',
  secretKey: '',
  baseUrl: '',
  models: '',
  headers: '',
  transport: '',
  defaults: '',
  clearApiKey: false,
  clearSecretKey: false,
};

function ProvidersSection() {
  const push = useToast();
  const [providers, setProviders] = useState<any[]>([]);
  const [protocols, setProtocols] = useState<any[]>([]);
  const [form, setForm] = useState<ProviderForm>(EMPTY_PROVIDER);
  const [editing, setEditing] = useState(false);
  const [state, setState] = useState('');

  const load = () => {
    get('/api/providers')
      .then((r) => setProviders(r.providers || []))
      .catch((e) => push(errorText(e), 'err'));
    get('/api/protocols')
      .then((r) => setProtocols(r.protocols || []))
      .catch(() => {});
  };
  useEffect(load, [push]);

  const set = (patch: Partial<ProviderForm>) => setForm((f) => ({ ...f, ...patch }));

  const edit = (p: any) => {
    setEditing(true);
    setForm({
      id: p.id,
      protocol: p.protocol || '',
      apiKey: '',
      keyEnv: '',
      secretKey: '',
      baseUrl: p.baseUrl || '',
      models: (p.models || []).join('\n'),
      headers: p.headers ? JSON.stringify(p.headers, null, 2) : '',
      transport: p.transport ? JSON.stringify(p.transport, null, 2) : '',
      defaults: p.defaults ? JSON.stringify(p.defaults, null, 2) : '',
      clearApiKey: false,
      clearSecretKey: false,
    });
    setState('');
  };

  const save = async () => {
    setState('saving…');
    try {
      const id = form.id.trim();
      if (!id) throw new Error('provider id is required');
      const body: Record<string, any> = {
        id,
        protocol: form.protocol.trim(),
        keyEnv: form.keyEnv.trim(),
        baseUrl: form.baseUrl.trim(),
        models: form.models.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean),
        headers: parseJSONObject(form.headers, 'headers'),
        transport: parseJSONObject(form.transport, 'transport'),
        defaults: parseJSONObject(form.defaults, 'defaults'),
        clearApiKey: form.clearApiKey,
        clearSecretKey: form.clearSecretKey,
      };
      if (form.apiKey.trim()) body.apiKey = form.apiKey.trim();
      if (form.secretKey.trim()) body.secretKey = form.secretKey.trim();
      const r = await post('/api/providers', body);
      const msg = (r.created ? 'created ' : 'updated ') + r.provider.id;
      setState(msg);
      push(msg, 'ok');
      setEditing(false);
      setForm(EMPTY_PROVIDER);
      load();
    } catch (e) {
      setState('error: ' + errorText(e));
      push(errorText(e), 'err');
    }
  };

  const test = async (id: string) => {
    setState('testing ' + id + '…');
    try {
      const r = await post('/api/providers/' + encodeURIComponent(id) + '/test', {});
      const detail = (r.checks || []).map((c: any) => c.name + '=' + c.status + (c.detail ? ' (' + c.detail + ')' : '')).join('; ');
      const msg = id + ': ' + (r.ok ? 'ok' : 'failed') + ' — ' + detail;
      setState(msg);
      push(msg, r.ok ? 'ok' : 'err');
    } catch (e) {
      setState('test failed: ' + errorText(e));
    }
  };

  const remove = async (id: string) => {
    if (!confirm('Remove provider ' + id + '?')) return;
    try {
      await del('/api/providers/' + encodeURIComponent(id));
      push('removed ' + id, 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  return (
    <div>
      <h3>Providers</h3>
      <div className="table-wrap">
        <table>
          <thead><tr><th>id</th><th>protocol</th><th>base url</th><th>models</th><th>key</th><th></th></tr></thead>
          <tbody>
            {providers.map((p) => (
              <tr key={p.id}>
                <td className="mono">{p.id}</td>
                <td>{p.protocol || ''}</td>
                <td className="mono">{p.baseUrl || ''}</td>
                <td>{(p.models || []).join(', ')}</td>
                <td>{p.hasApiKey ? <span className="badge ok">stored</span> : <span className="badge warn">missing</span>}</td>
                <td>
                  <div className="row gap-sm">
                    <button className="sm" onClick={() => test(p.id)}>Test</button>
                    <button className="sm" onClick={() => edit(p)}>Edit</button>
                    <button className="sm danger" onClick={() => remove(p.id)}>Delete</button>
                  </div>
                </td>
              </tr>
            ))}
            {providers.length === 0 && <tr><td colSpan={6} className="muted">no providers configured yet</td></tr>}
          </tbody>
        </table>
      </div>

      <h3>{editing ? 'Edit provider ' + form.id : 'Add provider'}</h3>
      <div style={{ display: 'grid', gap: 10, maxWidth: 900 }}>
        <div className="row top-align">
          <label className="field grow">Provider id<input value={form.id} readOnly={editing} onChange={(e) => set({ id: e.target.value })} placeholder="e.g. ark-main" /></label>
          <label className="field grow">
            Protocol
            <input list="protocolList" value={form.protocol} onChange={(e) => set({ protocol: e.target.value })} placeholder="e.g. volcengine-ark-audio" />
            <datalist id="protocolList">
              {protocols.map((p) => (
                <option key={p.id} value={p.id}>
                  {(p.name || '') + (p.capabilities && p.capabilities.length ? ' · ' + p.capabilities.join(',') : '')}
                </option>
              ))}
            </datalist>
          </label>
        </div>
        <div className="row top-align">
          <label className="field grow">API key (blank keeps existing)<input type="password" autoComplete="new-password" value={form.apiKey} onChange={(e) => set({ apiKey: e.target.value })} placeholder="stored key is never shown" /></label>
          <label className="field grow">Read key from env var<input value={form.keyEnv} onChange={(e) => set({ keyEnv: e.target.value })} placeholder="ARK_API_KEY" /></label>
        </div>
        <div className="row top-align">
          <label className="field grow">Secret key (signed auth)<input type="password" autoComplete="new-password" value={form.secretKey} onChange={(e) => set({ secretKey: e.target.value })} /></label>
          <label className="field grow">Base URL override<input value={form.baseUrl} onChange={(e) => set({ baseUrl: e.target.value })} placeholder="https://…" /></label>
        </div>
        <label className="field">
          Models (comma or newline separated)
          <textarea rows={2} value={form.models} onChange={(e) => set({ models: e.target.value })} />
        </label>
        <div className="row top-align">
          <label className="field grow">Headers JSON<textarea rows={2} value={form.headers} onChange={(e) => set({ headers: e.target.value })} placeholder='{"X-Header":"value"}' /></label>
          <label className="field grow">Transport JSON<textarea rows={2} value={form.transport} onChange={(e) => set({ transport: e.target.value })} placeholder='{"image":"inline"}' /></label>
        </div>
        <label className="field">Defaults JSON<textarea rows={2} value={form.defaults} onChange={(e) => set({ defaults: e.target.value })} placeholder='{"image":"model-id"}' /></label>
        <div className="row">
          <label className="row gap-sm"><input type="checkbox" checked={form.clearApiKey} onChange={(e) => set({ clearApiKey: e.target.checked })} /> clear stored API key</label>
          <label className="row gap-sm"><input type="checkbox" checked={form.clearSecretKey} onChange={(e) => set({ clearSecretKey: e.target.checked })} /> clear stored secret key</label>
        </div>
        <div className="row">
          <button className="primary" onClick={save}>Save provider</button>
          <button onClick={() => { setEditing(false); setForm(EMPTY_PROVIDER); setState(''); }}>New / clear form</button>
          <span className="status-line">{state}</span>
        </div>
      </div>
    </div>
  );
}

function SettingsSection() {
  const push = useToast();
  const [loaded, setLoaded] = useState<any>(null);
  const [cfgPath, setCfgPath] = useState('');
  const [state, setState] = useState('');
  const [f, setF] = useState<Record<string, any>>({});

  const load = () => {
    get('/api/config')
      .then((r) => {
        setCfgPath(r.path || '');
        setLoaded(r.config || {});
        const cfg = r.config || {};
        const b = cfg.browser || {};
        const s = cfg.storage || {};
        const o = s.oss || {};
        const t = cfg.tools || {};
        setF({
          browserPath: b.path || '',
          browserChannel: b.channel || '',
          storageBackend: s.backend || '',
          ossProvider: o.provider || '',
          ossBucket: o.bucket || '',
          ossRegion: o.region || '',
          ossEndpoint: o.endpoint || '',
          ossPublicBaseUrl: o.publicBaseUrl || '',
          ossPathPrefix: o.pathPrefix || '',
          ossObjectTtl: o.objectTtl || '',
          ossAccessKeyId: '',
          ossAccessKeySecret: '',
          toolsAllowConfig: !!t.allowConfig,
          toolsDisabled: (t.disabled || []).join(', '),
          modelsCapabilities: JSON.stringify((cfg.models || {}).capabilities || {}, null, 2),
        });
      })
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(load, [push]);

  const set = (patch: Record<string, any>) => setF((cur) => ({ ...cur, ...patch }));

  const save = async () => {
    setState('saving…');
    try {
      const split = (v: string) => v.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean);
      const oss = {
        provider: f.ossProvider.trim(),
        bucket: f.ossBucket.trim(),
        region: f.ossRegion.trim(),
        endpoint: f.ossEndpoint.trim(),
        publicBaseUrl: f.ossPublicBaseUrl.trim(),
        pathPrefix: f.ossPathPrefix.trim(),
        objectTtl: f.ossObjectTtl.trim(),
        accessKeyId: f.ossAccessKeyId.trim(),
        accessKeySecret: f.ossAccessKeySecret.trim(),
      };
      const capsRaw = (f.modelsCapabilities || '').trim();
      let caps: any = {};
      if (capsRaw) {
        try {
          caps = JSON.parse(capsRaw);
        } catch (e: any) {
          throw new Error('model capabilities: ' + e.message);
        }
        if (!caps || typeof caps !== 'object' || Array.isArray(caps)) throw new Error('model capabilities must be a JSON object');
      }
      const body = {
        browser: { path: f.browserPath.trim(), channel: f.browserChannel.trim() },
        storage: { backend: f.storageBackend, oss },
        tools: { allowConfig: !!f.toolsAllowConfig, disabled: split(f.toolsDisabled || '') },
        models: Object.assign({}, (loaded && loaded.models) || {}, { capabilities: caps }),
      };
      await put('/api/config', body);
      setState('saved');
      push('settings saved', 'ok');
      load();
    } catch (e) {
      setState('error: ' + errorText(e));
      push(errorText(e), 'err');
    }
  };

  return (
    <div>
      <h3>Settings</h3>
      <p className="muted">Saved to <code>{cfgPath || '…'}</code>. Secrets are write-only: stored keys show as redacted and blank inputs keep the existing value.</p>
      <div style={{ display: 'grid', gap: 10, maxWidth: 900 }}>
        <h4 style={{ margin: '6px 0 0' }}>Browser</h4>
        <div className="row top-align">
          <label className="field grow">Chromium path<input value={f.browserPath || ''} onChange={(e) => set({ browserPath: e.target.value })} placeholder="auto-detect" /></label>
          <label className="field grow">Channel<input value={f.browserChannel || ''} onChange={(e) => set({ browserChannel: e.target.value })} placeholder="stable | beta | dev" /></label>
        </div>
        <h4 style={{ margin: '6px 0 0' }}>Storage</h4>
        <div className="row top-align">
          <label className="field grow">
            Backend
            <select value={f.storageBackend || ''} onChange={(e) => set({ storageBackend: e.target.value })}>
              <option value="">local (default)</option>
              <option value="local">local</option>
              <option value="oss">oss</option>
            </select>
          </label>
          <label className="field grow">OSS provider<input value={f.ossProvider || ''} onChange={(e) => set({ ossProvider: e.target.value })} placeholder="aliyun | s3 | …" /></label>
          <label className="field grow">Bucket<input value={f.ossBucket || ''} onChange={(e) => set({ ossBucket: e.target.value })} /></label>
          <label className="field grow">Region<input value={f.ossRegion || ''} onChange={(e) => set({ ossRegion: e.target.value })} /></label>
        </div>
        <div className="row top-align">
          <label className="field grow">Endpoint<input value={f.ossEndpoint || ''} onChange={(e) => set({ ossEndpoint: e.target.value })} /></label>
          <label className="field grow">Public base URL<input value={f.ossPublicBaseUrl || ''} onChange={(e) => set({ ossPublicBaseUrl: e.target.value })} /></label>
          <label className="field grow">Path prefix<input value={f.ossPathPrefix || ''} onChange={(e) => set({ ossPathPrefix: e.target.value })} placeholder="vivat/" /></label>
          <label className="field grow">Object TTL<input value={f.ossObjectTtl || ''} onChange={(e) => set({ ossObjectTtl: e.target.value })} placeholder="7d" /></label>
        </div>
        <div className="row top-align">
          <label className="field grow">Access key id (blank keeps)<input value={f.ossAccessKeyId || ''} autoComplete="off" onChange={(e) => set({ ossAccessKeyId: e.target.value })} /></label>
          <label className="field grow">Access key secret (blank keeps)<input type="password" autoComplete="new-password" value={f.ossAccessKeySecret || ''} onChange={(e) => set({ ossAccessKeySecret: e.target.value })} /></label>
        </div>
        <h4 style={{ margin: '6px 0 0' }}>Tools</h4>
        <div className="row top-align">
          <label className="row gap-sm" style={{ marginTop: 18 }}>
            <input type="checkbox" checked={!!f.toolsAllowConfig} onChange={(e) => set({ toolsAllowConfig: e.target.checked })} /> allow MCP config writes (tools.allowConfig)
          </label>
          <label className="field grow">Disabled tools (comma separated)<input value={f.toolsDisabled || ''} onChange={(e) => set({ toolsDisabled: e.target.value })} /></label>
        </div>
        <h4 style={{ margin: '6px 0 0' }}>Model capabilities (cloud understand routes)</h4>
        <label className="field">
          models.capabilities JSON — key: &lt;provider&gt;/&lt;model&gt; (or model / protocol), value: {'{'}inputs:[text,image,audio,video], maxImages, audioMaxBytes, audioMaxMs{'}'}
          <textarea rows={5} value={f.modelsCapabilities || ''} onChange={(e) => set({ modelsCapabilities: e.target.value })} />
        </label>
        <div className="row">
          <button className="primary" onClick={save}>Save settings</button>
          <span className="status-line">{state}</span>
        </div>
      </div>
      <h3>Effective config (redacted)</h3>
      <JsonView value={loaded || {}} />
    </div>
  );
}

function PluginsSection() {
  const push = useToast();
  const [data, setData] = useState<any>(null);
  const load = () => {
    get('/api/plugins')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [push]);
  const remove = async (id: string) => {
    if (!confirm('Remove runtime plugin ' + id + '?')) return;
    try {
      const r = await del('/api/plugins/' + encodeURIComponent(id));
      push('removed ' + id + ' (' + r.files + ' files)', 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };
  const rows: any[] = data?.plugins || [];
  return (
    <div>
      <h3>Plugins <span className="badge">{data?.count ?? '…'}</span> <button className="sm" onClick={load}>Refresh</button></h3>
      <p className="muted">Protocol manifests: bundled plus runtime plugins under <code>{data?.dir || '…'}</code>. Add/validate from the CLI: <code>vivat plugin add|validate|list</code>.</p>
      <div className="table-wrap">
        <table>
          <thead><tr><th>id</th><th>name</th><th>version</th><th>source</th><th>capabilities</th><th>providers</th><th>error</th><th></th></tr></thead>
          <tbody>
            {rows.map((p) => (
              <tr key={p.id}>
                <td className="mono">{p.id}</td>
                <td>{p.name || ''}</td>
                <td>{p.version || ''}</td>
                <td>{p.installed ? <span className="badge brand">plugin</span> : <span className="badge">bundled</span>}</td>
                <td>{(p.capabilities || []).join(', ')}</td>
                <td>{(p.providers || []).join(', ')}</td>
                <td style={{ color: 'var(--err)' }}>{p.error || ''}</td>
                <td>{p.installed && <button className="sm danger" onClick={() => remove(p.id)}>Remove</button>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function SurfacesSection() {
  const push = useToast();
  const [data, setData] = useState<any>(null);
  const load = () => {
    get('/api/surfaces')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [push]);
  const remove = async (name: string) => {
    if (!confirm('Remove surface ' + name + '?')) return;
    try {
      await del('/api/surfaces/' + encodeURIComponent(name));
      push('removed surface ' + name, 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };
  const rows: any[] = data?.surfaces || [];
  return (
    <div>
      <h3>
        Surfaces <span className="badge">{data?.count ?? '…'}</span>{' '}
        {data?.active && <span className="badge brand">bound: {data.active}</span>} <button className="sm" onClick={load}>Refresh</button>
      </h3>
      <p className="muted">
        Named exposure presets (tools / models / policy). Bind one to an entry point with <code>vivat serve --surface &lt;name&gt;</code>, <code>vivat mcp --surface &lt;name&gt;</code> or
        <code> VIVAT_SURFACE=&lt;name&gt;</code>. Define them from the CLI: <code>vivat surface set &lt;name&gt; …</code>.
      </p>
      <div className="table-wrap">
        <table>
          <thead><tr><th>name</th><th>description</th><th>tools</th><th>models</th><th>allow config</th><th>error</th><th></th></tr></thead>
          <tbody>
            {rows.map((s) => (
              <tr key={s.name}>
                <td className="mono">
                  {s.name} {s.bound && <span className="badge brand">bound</span>}
                </td>
                <td>{s.description || ''}</td>
                <td title={(s.tools || []).join(', ')}>{s.toolCount} tool(s)</td>
                <td className="mono" style={{ fontSize: 11 }}>
                  {s.models ? JSON.stringify({ providers: s.models.providers || [], allow: s.models.allow || [] }) : ''}
                </td>
                <td>{s.allowConfig ? <span className="badge ok">yes</span> : <span className="badge">no</span>}</td>
                <td style={{ color: 'var(--err)' }}>{s.error || ''}</td>
                <td>{!s.bound && <button className="sm danger" onClick={() => remove(s.name)}>Remove</button>}</td>
              </tr>
            ))}
            {rows.length === 0 && <tr><td colSpan={7} className="muted">no surfaces defined — see `vivat surface set`</td></tr>}
          </tbody>
        </table>
      </div>
      {rows.length > 0 && (
        <details>
          <summary>surface JSON</summary>
          <JsonView value={rows} />
        </details>
      )}
    </div>
  );
}

function PricesSection() {
  const push = useToast();
  const [data, setData] = useState<any>(null);
  const [q, setQ] = useState('');
  const load = (query?: string) => {
    get('/api/prices' + (query ? '?q=' + encodeURIComponent(query) : ''))
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [push]);
  const packs: any[] = data?.packs || [];
  const entries: any[] = data?.entries || [];
  return (
    <div>
      <h3>Price packs <span className="badge">{data?.count ?? '…'}</span> <button className="sm" onClick={() => load(q)}>Refresh</button></h3>
      <p className="muted">
        Installed under <code>{data?.dir || '…'}</code>; add from the CLI with <code>vivat price add &lt;pack.json&gt;</code>. Quotes/billing on tasks use these entries.
      </p>
      <div className="table-wrap">
        <table>
          <thead><tr><th>name</th><th>currency</th><th>updated</th><th>entries</th><th>tiers</th><th>file</th><th>error</th></tr></thead>
          <tbody>
            {packs.map((p) => (
              <tr key={p.file}>
                <td>{p.pack?.name || p.file}</td>
                <td>{p.pack?.currency || ''}</td>
                <td>{p.pack?.updatedAt || ''}</td>
                <td>{p.entries ?? ''}</td>
                <td>{p.tiers ?? ''}</td>
                <td className="mono" style={{ fontSize: 11 }}>{p.file}</td>
                <td style={{ color: 'var(--err)' }}>{p.error || ''}</td>
              </tr>
            ))}
            {packs.length === 0 && <tr><td colSpan={7} className="muted">no price packs installed</td></tr>}
          </tbody>
        </table>
      </div>
      <h3>Entries</h3>
      <div className="inline-form" style={{ marginBottom: 8 }}>
        <input style={{ maxWidth: 300 }} value={q} onChange={(e) => setQ(e.target.value)} placeholder="provider/model filter" />
        <button onClick={() => load(q)}>Search</button>
      </div>
      {entries.length > 0 ? <JsonView value={entries} /> : <div className="muted">no entries{data?.errors?.length ? ' · errors: ' + data.errors.join('; ') : ''}</div>}
    </div>
  );
}

function UsageSection() {
  const push = useToast();
  const now = new Date();
  const [month, setMonth] = useState(now.getFullYear() + '-' + String(now.getMonth() + 1).padStart(2, '0'));
  const [allTime, setAllTime] = useState(false);
  const [report, setReport] = useState<any>(null);

  const load = () => {
    const qs = allTime ? '' : '?month=' + encodeURIComponent(month);
    get('/api/usage' + qs)
      .then(setReport)
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(load, [allTime, push]);

  return (
    <div>
      <h3>Usage</h3>
      <p className="muted">Local cost-audit report over job billing records (same numbers as `vivat usage`) — not an account statement.</p>
      <div className="inline-form" style={{ marginBottom: 12 }}>
        <label className="row gap-sm">
          <input type="checkbox" checked={allTime} onChange={(e) => setAllTime(e.target.checked)} /> all time
        </label>
        {!allTime && <input style={{ maxWidth: 120 }} value={month} onChange={(e) => setMonth(e.target.value)} placeholder="YYYY-MM" />}
        <button onClick={load}>Refresh</button>
      </div>
      {report && (
        <>
          <div className="stat-grid">
            <div className="stat"><div className="k">window</div><div className="v" style={{ fontSize: 15 }}>{report.window}</div></div>
            <div className="stat"><div className="k">total cost</div><div className="v">{report.totalCost} {report.currency}</div></div>
            <div className="stat"><div className="k">jobs</div><div className="v">{report.jobs} <span className="muted">({report.succeeded} ok)</span></div></div>
            <div className="stat"><div className="k">priced</div><div className="v">{report.priced}</div></div>
            <div className="stat"><div className="k">partial / unpriced</div><div className="v">{report.partial} / {report.unpriced}</div></div>
            <div className="stat"><div className="k">no billing</div><div className="v">{report.unbilled}</div></div>
          </div>
          <div className="table-wrap" style={{ marginTop: 12 }}>
            <table>
              <thead><tr><th>provider/model</th><th>jobs</th><th>partial</th><th>cost</th></tr></thead>
              <tbody>
                {(report.items || []).map((it: any) => (
                  <tr key={it.key}>
                    <td className="mono">{it.key}</td>
                    <td>{it.jobs}</td>
                    <td>{it.partial || ''}</td>
                    <td>{it.cost} {report.currency}</td>
                  </tr>
                ))}
                {(report.items || []).length === 0 && <tr><td colSpan={4} className="muted">no priced jobs</td></tr>}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}

function DoctorSection() {
  const push = useToast();
  const [data, setData] = useState<any>(null);
  const load = () => {
    get('/api/doctor')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [push]);
  const checks: any[] = data?.checks || [];
  return (
    <div>
      <h3>
        Doctor {data && (data.ok ? <span className="badge ok">ok</span> : <span className="badge err">problems</span>)}{' '}
        <button className="sm" onClick={load}>Run</button>
      </h3>
      <div className="table-wrap">
        <table>
          <thead><tr><th>check</th><th>status</th><th>detail</th></tr></thead>
          <tbody>
            {checks.map((c, i) => (
              <tr key={i}>
                <td>{c.name}</td>
                <td><span className={'badge ' + (c.status === 'ok' ? 'ok' : c.status === 'fail' ? 'err' : 'warn')}>{c.status}</span></td>
                <td>{c.detail || ''}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function OpsPage() {
  const [tab, setTab] = useState<OpsTab>('providers');
  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Ops</h2>
        <div className="chips">
          {OPS_TABS.map((t) => (
            <button key={t} className={tab === t ? 'active' : ''} onClick={() => setTab(t)}>
              {t}
            </button>
          ))}
        </div>
      </div>
      {tab === 'providers' && <ProvidersSection />}
      {tab === 'settings' && <SettingsSection />}
      {tab === 'plugins' && <PluginsSection />}
      {tab === 'surfaces' && <SurfacesSection />}
      {tab === 'prices' && <PricesSection />}
      {tab === 'usage' && <UsageSection />}
      {tab === 'doctor' && <DoctorSection />}
    </div>
  );
}
