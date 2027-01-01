import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, del, get, patch, post, put, toolCall, type Asset, type ToolResult, type ToolRow } from '../api';
import { JsonView } from '../components/JsonView';
import { ProviderCatalogWizard } from '../components/ProviderCatalogWizard';
import { SchemaForm } from '../components/SchemaForm';
import { errorText, useToast } from '../components/Toast';
import { Icon } from '../ui/icons';
import { useI18n } from '../ui/i18n';

type Section = 'providers' | 'local' | 'tools' | 'prices' | 'plugins' | 'surfaces' | 'storage' | 'usage' | 'service' | 'config' | 'mcp';

const SECTIONS: { id: Section; label: string }[] = [
  { id: 'providers', label: '供应商' },
  { id: 'local', label: '本地模型' },
  { id: 'tools', label: '工具' },
  { id: 'prices', label: '价格包' },
  { id: 'plugins', label: '插件' },
  { id: 'surfaces', label: '表面' },
  { id: 'storage', label: '存储' },
  { id: 'usage', label: '用量' },
  { id: 'service', label: '服务' },
  { id: 'config', label: '配置' },
  { id: 'mcp', label: 'MCP' },
];

type Tr = (key: string, vars?: Record<string, string | number>) => string;

function parseJSONObject(text: string, name: string, tr: Tr): Record<string, any> {
  if (!text.trim()) return {};
  let v: any;
  try {
    v = JSON.parse(text);
  } catch (e: any) {
    throw new Error(`${name}: ${e.message}`);
  }
  if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error(`${name}: ${tr('需要 JSON 对象')}`);
  return v;
}

/* ── Providers ─────────────────────────────────────────────────────────── */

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
  const { t } = useI18n();
  const [providers, setProviders] = useState<any[]>([]);
  const [protocols, setProtocols] = useState<any[]>([]);
  const [form, setForm] = useState<ProviderForm>(EMPTY_PROVIDER);
  const [editing, setEditing] = useState(false);
  const [open, setOpen] = useState(false);
  const [catalogOpen, setCatalogOpen] = useState(false);
  const [state, setState] = useState('');
  const [busy, setBusy] = useState('');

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

  const startNew = () => {
    setEditing(false);
    setForm(EMPTY_PROVIDER);
    setState('');
    setOpen(true);
  };

  const edit = (p: any) => {
    setEditing(true);
    setForm({
      id: p.id,
      protocol: p.protocol || '',
      apiKey: '',
      keyEnv: p.keyEnv || '',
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
    setOpen(true);
  };

  const save = async () => {
    setState(t('保存中…'));
    try {
      const id = form.id.trim();
      if (!id) throw new Error(t('需要供应商名称'));
      if (!form.protocol.trim()) throw new Error(t('需要协议'));
      const body: Record<string, any> = {
        id,
        protocol: form.protocol.trim(),
        keyEnv: form.keyEnv.trim(),
        baseUrl: form.baseUrl.trim(),
        models: form.models.split(/[\n,]+/).map((x) => x.trim()).filter(Boolean),
        headers: parseJSONObject(form.headers, 'headers', t),
        transport: parseJSONObject(form.transport, 'transport', t),
        defaults: parseJSONObject(form.defaults, 'defaults', t),
        clearApiKey: form.clearApiKey,
        clearSecretKey: form.clearSecretKey,
      };
      if (form.apiKey.trim()) body.apiKey = form.apiKey.trim();
      if (form.secretKey.trim()) body.secretKey = form.secretKey.trim();
      const r = await post('/api/providers', body);
      push(r.created ? t('已创建 {id}', { id: r.provider.id }) : t('已更新 {id}', { id: r.provider.id }), 'ok');
      setOpen(false);
      setEditing(false);
      setForm(EMPTY_PROVIDER);
      setState('');
      load();
    } catch (e) {
      setState(errorText(e));
    }
  };

  const test = async (id: string) => {
    setState(t('正在测试 {id}…', { id }));
    try {
      const r = await post('/api/providers/' + encodeURIComponent(id) + '/test', {});
      const detail = (r.checks || []).map((c: any) => `${c.name}=${c.status}${c.detail ? `（${c.detail}）` : ''}`).join('；');
      const msg = (r.ok ? t('{id}：连接正常', { id }) : t('{id}：连接失败', { id })) + (detail ? ' · ' + detail : '');
      setState(msg);
      push(msg, r.ok ? 'ok' : 'err');
    } catch (e) {
      setState(t('测试失败：{err}', { err: errorText(e) }));
    }
  };

  const toggleProvider = async (p: any) => {
    setBusy('provider:' + p.id);
    try {
      await patch('/api/providers/' + encodeURIComponent(p.id), { disabled: !p.disabled });
      push(p.disabled ? t('已启用 {id}', { id: p.id }) : t('已停用 {id}', { id: p.id }), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy('');
    }
  };

  const toggleModel = async (p: any, model: string) => {
    setBusy('model:' + p.id + ':' + model);
    try {
      const current: string[] = p.disabledModels || [];
      const next = current.includes(model) ? current.filter((m) => m !== model) : [...current, model];
      await patch('/api/providers/' + encodeURIComponent(p.id), { disabledModels: next });
      push(current.includes(model) ? t('已启用 {model}', { model }) : t('已停用 {model}', { model }), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy('');
    }
  };

  const remove = async (id: string) => {
    if (!confirm(t('删除供应商 {id}？', { id }))) return;
    try {
      await del('/api/providers/' + encodeURIComponent(id));
      push(t('已删除 {id}', { id }), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  return (
    <div className="settings-section">
      <div className="page-actions" style={{ justifyContent: 'space-between' }}>
        <div className="muted">{t('模型与工具（包括官方 MediaKit 工具和 vivat-api/MaaS 工具，只是协议不同）都通过供应商接入，可按供应商或单个模型/工具启用停用。密钥只保存在本机，界面不会再次显示。')}</div>
        <div className="row gap-sm">
          <button type="button" onClick={() => setCatalogOpen((v) => !v)}>
            {t('从服务商目录接入')}
          </button>
          <button type="button" onClick={startNew}>
            <Icon name="plus" size={14} /> {t('添加供应商')}
          </button>
        </div>
      </div>

      <ProviderCatalogWizard
        open={catalogOpen}
        onClose={() => setCatalogOpen(false)}
        onInstalled={() => {
          setCatalogOpen(false);
          load();
        }}
      />

      <div>
        {providers.map((p) => {
          const disabledModels: string[] = p.disabledModels || [];
          return (
            <div className="provider-row" key={p.id}>
              <span className={`status-dot ${p.disabled ? 'warn' : p.hasApiKey || p.keyEnv ? 'ok' : 'warn'}`} title={p.disabled ? t('供应商已停用') : p.hasApiKey ? t('已保存密钥') : p.keyEnv ? t('读取环境变量 {env}', { env: p.keyEnv }) : t('缺少密钥')} />
              <span className="provider-id">{p.id}{p.disabled ? <span className="badge warn" style={{ marginLeft: 6 }}>{t('已停用')}</span> : null}</span>
              <div className="provider-meta">
                <span>
                  {p.protocol}
                  {p.baseUrl ? <> · <span className="mono">{p.baseUrl}</span></> : null}
                </span>
                {(p.models || []).length === 0 ? (
                  <span>{t('未列出模型')}</span>
                ) : (
                  <div className="model-toggle-list">
                    {(p.models || []).map((m: string) => {
                      const off = disabledModels.includes(m) || !!p.disabled;
                      const key = 'model:' + p.id + ':' + m;
                      return (
                        <span className={`model-toggle-chip ${off ? 'off' : ''}`} key={m}>
                          <span className="mono">{m}</span>
                          <button
                            type="button"
                            className="sm ghost"
                            disabled={busy === key || !!p.disabled}
                            title={p.disabled ? t('请先启用供应商') : off ? t('启用该模型/工具') : t('停用该模型/工具')}
                            onClick={() => void toggleModel(p, m)}
                          >
                            {off ? t('启用') : t('停用')}
                          </button>
                        </span>
                      );
                    })}
                  </div>
                )}
              </div>
              <div className="provider-actions">
                <button type="button" className="sm ghost" disabled={busy === 'provider:' + p.id} onClick={() => void toggleProvider(p)}>{p.disabled ? t('启用') : t('停用')}</button>
                <button type="button" className="sm ghost" onClick={() => void test(p.id)}>{t('测试')}</button>
                <button type="button" className="sm ghost" onClick={() => edit(p)}>{t('编辑')}</button>
                <button type="button" className="sm ghost danger" onClick={() => void remove(p.id)}>{t('删除')}</button>
              </div>
            </div>
          );
        })}
        {providers.length === 0 && (
          <div className="empty" style={{ minHeight: '30vh' }}>
            <div className="empty-title">{t('还没有供应商')}</div>
            <div className="empty-hint">{t('添加一个渠道并填入 API Key，就可以开始生成。也可以在终端运行')} <code>vivat init</code>。</div>
          </div>
        )}
      </div>

      {state && !open && <div className="muted">{state}</div>}

      {open && (
        <div className="panel" style={{ padding: 18, display: 'grid', gap: 14 }}>
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <h3 style={{ fontSize: 14 }}>{editing ? t('编辑供应商 · {id}', { id: form.id }) : t('添加供应商')}</h3>
            <button type="button" className="icon-btn sm" onClick={() => setOpen(false)} aria-label={t('关闭')}>
              <Icon name="close" size={14} />
            </button>
          </div>
          <div className="settings-grid">
            <label className="field">
              <span className="lab">{t('名称')}</span>
              <input value={form.id} readOnly={editing} onChange={(e) => set({ id: e.target.value })} placeholder={t('例如 ark-main')} />
            </label>
            <label className="field">
              <span className="lab">{t('协议')}</span>
              <input list="protocolList" value={form.protocol} onChange={(e) => set({ protocol: e.target.value })} placeholder={t('例如 volcengine-ark-image')} />
              <datalist id="protocolList">
                {protocols.map((p) => (
                  <option key={p.id} value={p.id}>
                    {(p.name || '') + (p.capabilities && p.capabilities.length ? ' · ' + p.capabilities.join('/') : '')}
                  </option>
                ))}
              </datalist>
            </label>
            <label className="field span2">
              <span className="lab">{t('API 地址（Base URL）')}</span>
              <input value={form.baseUrl} onChange={(e) => set({ baseUrl: e.target.value })} placeholder={t('https://…（留空使用协议默认地址）')} />
            </label>
            <label className="field">
              <span className="lab">API Key</span>
              <input type="password" autoComplete="new-password" value={form.apiKey} onChange={(e) => set({ apiKey: e.target.value })} placeholder={editing ? t('留空则保持不变') : t('粘贴密钥')} />
            </label>
            <label className="field">
              <span className="lab">{t('或读取环境变量')}</span>
              <input value={form.keyEnv} onChange={(e) => set({ keyEnv: e.target.value })} placeholder={t('例如 ARK_API_KEY')} />
            </label>
            <label className="field span2">
              <span className="lab">{t('模型列表')}</span>
              <textarea rows={2} value={form.models} onChange={(e) => set({ models: e.target.value })} placeholder={t('每行或逗号分隔一个模型 ID')} />
            </label>
          </div>

          <details>
            <summary>{t('高级')}</summary>
            <div className="settings-grid" style={{ marginTop: 10 }}>
              <label className="field">
                <span className="lab">{t('Secret Key（签名鉴权）')}</span>
                <input type="password" autoComplete="new-password" value={form.secretKey} onChange={(e) => set({ secretKey: e.target.value })} placeholder={editing ? t('留空则保持不变') : ''} />
              </label>
              <label className="field">
                <span className="lab">Headers JSON</span>
                <textarea rows={2} value={form.headers} onChange={(e) => set({ headers: e.target.value })} placeholder='{"X-Header":"value"}' />
              </label>
              <label className="field">
                <span className="lab">Transport JSON</span>
                <textarea rows={2} value={form.transport} onChange={(e) => set({ transport: e.target.value })} placeholder='{"image":"inline"}' />
              </label>
              <label className="field">
                <span className="lab">Defaults JSON</span>
                <textarea rows={2} value={form.defaults} onChange={(e) => set({ defaults: e.target.value })} placeholder='{"image":"model-id"}' />
              </label>
              <label className="row gap-sm">
                <input type="checkbox" checked={form.clearApiKey} onChange={(e) => set({ clearApiKey: e.target.checked })} /> {t('清除已保存的 API Key')}
              </label>
              <label className="row gap-sm">
                <input type="checkbox" checked={form.clearSecretKey} onChange={(e) => set({ clearSecretKey: e.target.checked })} /> {t('清除已保存的 Secret Key')}
              </label>
            </div>
          </details>

          <div className="row">
            <button type="button" className="primary" onClick={() => void save()}>{t('保存')}</button>
            <button type="button" onClick={() => setOpen(false)}>{t('取消')}</button>
            {state && <span className="muted">{state}</span>}
          </div>
        </div>
      )}
    </div>
  );
}

/* ── Tools ─────────────────────────────────────────────────────────────── */

function ToolsSection({ assets, refreshAssets }: { assets: Asset[]; refreshAssets: () => void }) {
  const push = useToast();
  const { t } = useI18n();
  const [tools, setTools] = useState<ToolRow[]>([]);
  const [meta, setMeta] = useState<any>(null);
  const [sel, setSel] = useState('');
  const [args, setArgs] = useState<Record<string, any>>({});
  const [res, setRes] = useState<ToolResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [showAll, setShowAll] = useState(false);
  const [q, setQ] = useState('');

  const load = () => {
    get('/api/tools')
      .then((r) => {
        setMeta(r);
        const list: ToolRow[] = r.tools || [];
        setTools(list);
        setSel((cur) => (cur && list.some((t) => t.name === cur) ? cur : list.find((t) => t.enabled)?.name || ''));
      })
      .catch((e) => push(errorText(e), 'err'));
  };
  useEffect(load, [push]);

  const tool = tools.find((t) => t.name === sel);
  const shown = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return tools.filter((t) => (showAll || t.enabled) && (!needle || t.name.toLowerCase().includes(needle) || (t.title || '').toLowerCase().includes(needle)));
  }, [tools, showAll, q]);

  const run = async () => {
    if (!sel) return;
    setBusy(true);
    setRes(null);
    try {
      const r = await toolCall(sel, args);
      setRes(r);
      push(r.isError ? `${sel} · ${t('失败')}` : `${sel} · ${t('完成')}`, r.isError ? 'err' : 'ok');
      refreshAssets();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="settings-section" style={{ maxWidth: 'none' }}>
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <div className="muted">
          {meta?.enabled ?? '…'} {t('个可用工具')}
          {meta?.surface ? ` · ${t('已绑定 surface {s}', { s: meta.surface })}` : ''} · {t('与 MCP / CLI 共用同一实现')}
        </div>
        <label className="row gap-sm muted">
          <input type="checkbox" checked={showAll} onChange={(e) => setShowAll(e.target.checked)} /> {t('显示未启用的工具')}
        </label>
      </div>
      <div className="tool-split">
        <div>
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('搜索工具')} aria-label={t('搜索工具')} style={{ marginBottom: 8, height: 30, fontSize: 12.5 }} />
          <div className="tool-list">
            {shown.map((item) => (
              <button
                key={item.name}
                type="button"
                className={`tool-item${sel === item.name ? ' active' : ''}${item.enabled ? '' : ' off'}`}
                onClick={() => {
                  setSel(item.name);
                  setArgs({});
                  setRes(null);
                }}
              >
                <span className="t-name">{item.title || item.name}</span>
                <span className="t-meta">{item.name}{!item.enabled ? ` · ${t('未启用')}` : item.writesConfig ? ` · ${t('写配置')}` : ''}</span>
              </button>
            ))}
            {shown.length === 0 && <div className="muted" style={{ padding: 8 }}>{t('没有匹配的工具。')}</div>}
          </div>
        </div>
        <div>
          {!tool ? (
            <div className="muted">{t('选择一个工具。')}</div>
          ) : (
            <div className="panel" style={{ padding: 18, display: 'grid', gap: 12 }}>
              <div>
                <div className="row" style={{ justifyContent: 'space-between' }}>
                  <h3 style={{ fontSize: 14 }}>{tool.title || tool.name}</h3>
                  <span className="mono muted">{tool.name}</span>
                </div>
                <p className="muted" style={{ marginTop: 6, fontSize: 12, lineHeight: 1.6 }}>{tool.description}</p>
                {tool.gateReason && <div className="muted" style={{ color: 'var(--warn)' }}>{tool.gateReason}</div>}
              </div>
              <SchemaForm schema={tool.inputSchema} value={args} onChange={setArgs} assets={assets} />
              <div className="row">
                <button type="button" className="primary" disabled={busy || !tool.enabled} onClick={() => void run()}>
                  {busy ? t('运行中…') : t('运行')}
                </button>
                <button type="button" onClick={() => { setArgs({}); setRes(null); }}>{t('重置')}</button>
                {!tool.enabled && <span className="muted">{t('当前服务不可调用此工具')}</span>}
              </div>
              {res && (
                <div style={{ display: 'grid', gap: 8 }}>
                  <div className="row gap-sm">
                    <span className={`status-dot ${res.isError ? 'err' : 'ok'}`} />
                    <span className="muted">{res.isError ? t('失败') : t('完成')}</span>
                  </div>
                  {res.data?.error && <div style={{ color: 'var(--err)', fontSize: 12.5 }}>{res.data.error}</div>}
                  {res.data !== undefined ? <JsonView value={res.data} /> : <pre className="text">{res.text}</pre>}
                  {res.data !== undefined && typeof res.text === 'string' && res.text && (
                    <details>
                      <summary>{t('原始文本')}</summary>
                      <pre className="text" style={{ marginTop: 6 }}>{res.text}</pre>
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

/* ── Usage ─────────────────────────────────────────────────────────────── */

function shiftMonth(ym: string, delta: number): string {
  const [y, m] = ym.split('-').map(Number);
  const d = new Date(y || new Date().getFullYear(), (m || 1) - 1 + delta, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

function UsageSection() {
  const { t } = useI18n();
  const now = new Date();
  const thisMonth = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
  const [month, setMonth] = useState(thisMonth);
  const [allTime, setAllTime] = useState(false);
  const [report, setReport] = useState<any>(null);

  const load = () => {
    const qs = allTime ? '' : '?month=' + encodeURIComponent(month);
    get('/api/usage' + qs)
      .then(setReport)
      .catch(() => {});
  };
  useEffect(load, [month, allTime]);

  const items: any[] = report?.items || [];
  return (
    <div className="settings-section">
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <div className="row gap-sm">
          <button type="button" className="icon-btn" onClick={() => setMonth((m) => shiftMonth(m, -1))} disabled={allTime} title={t('上个月')} aria-label={t('上个月')}>
            <Icon name="arrow-left" size={15} />
          </button>
          <span className="seg mini">
            <button type="button" className={!allTime ? 'active' : ''} onClick={() => setAllTime(false)}>
              {month}
            </button>
            <button type="button" className={allTime ? 'active' : ''} onClick={() => setAllTime(true)}>
              {t('全部')}
            </button>
          </span>
          <button type="button" className="icon-btn" onClick={() => setMonth((m) => shiftMonth(m, 1))} disabled={allTime} title={t('下个月')} aria-label={t('下个月')}>
            <Icon name="chevron-right" size={15} />
          </button>
        </div>
        <span className="muted">{t('本地任务计费记录 · 不是账单')}</span>
      </div>

      {report && (
        <>
          <div className="usage-hero">
            <div className="usage-total">
              {report.totalCost}
              <small>{report.currency}</small>
            </div>
            <div className="usage-side">
              <div>
                <b>{report.jobs}</b>{t('任务（{ok} 成功）', { ok: report.succeeded })}
              </div>
              <div>
                <b>{report.priced}</b>{t('已计价')}
              </div>
              <div>
                <b>{report.unpriced + report.unbilled}</b>{t('未计价')}
              </div>
              <div>
                <b>{report.window}</b>{t('时间窗口')}
              </div>
            </div>
          </div>
          {items.length > 0 ? (
            <div className="usage-rows">
              {items.map((it: any) => (
                <div className="usage-row" key={`${it.key}|${it.currency || ''}`}>
                  <span className="mono">{it.key}</span>
                  <span>
                    <span className="u-jobs">{t('{n} 次', { n: it.jobs })}{it.partial ? ` · ${t('{n} 部分', { n: it.partial })}` : ''}</span>
                    <span className="u-cost">
                      {it.cost} {it.currency || report.currency}
                      {it.currency && it.currency !== report.currency && it.baseCost ? ` ≈ ${it.baseCost} ${report.currency}` : ''}
                    </span>
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <div className="empty" style={{ minHeight: '20vh' }}>
              <div className="empty-hint">{t('这个时间段还没有计费记录。')}</div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/* ── Prices / Plugins / Surfaces / Storage (management) ───────────────── */

function fmtSize(n: any): string {
  const v = Number(n) || 0;
  if (v >= 1 << 30) return (v / (1 << 30)).toFixed(1) + ' GiB';
  if (v >= 1 << 20) return (v / (1 << 20)).toFixed(1) + ' MiB';
  if (v >= 1 << 10) return (v / (1 << 10)).toFixed(1) + ' KiB';
  return v + ' B';
}

function PricesSection() {
  const push = useToast();
  const { t } = useI18n();
  const [data, setData] = useState<any>(null);
  const [path, setPath] = useState('');
  const [busy, setBusy] = useState('');
  const [last, setLast] = useState<any>(null);

  const load = useCallback(() => {
    get('/api/prices')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);
  useEffect(load, [load]);

  const act = async (action: string) => {
    if (!path.trim()) {
      push(t('需要文件或目录路径'), 'err');
      return;
    }
    setBusy(action);
    setLast(null);
    try {
      const r = await post('/api/prices', { action, path: path.trim() });
      setLast(r);
      push(r.ok ? t('完成') : t('失败'), r.ok ? 'ok' : 'err');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy('');
    }
  };

  const remove = async (file: string) => {
    if (!window.confirm(t('移除价格包 {f}？', { f: file }))) return;
    try {
      await del('/api/prices/' + encodeURIComponent(file));
      push(t('已移除'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const packs: any[] = data?.packs || [];
  const entries: any[] = data?.entries || [];
  const errors: any[] = data?.errors || [];
  return (
    <div className="settings-section">
      <div className="settings-block">
        <h3>{t('价格包')}</h3>
        <div className="muted" style={{ marginBottom: 8, fontSize: 12 }}>
          {t('本地价格包目录：{d}', { d: data?.dir || '—' })}
        </div>
        {packs.length === 0 && <div className="muted">{t('还没有安装价格包')}</div>}
        {packs.map((p) => (
          <div className="row" key={p.file} style={{ justifyContent: 'space-between', padding: '6px 0', alignItems: 'center' }}>
            <span>
              <span className="mono">{p.file}</span>{' '}
              <span className="muted">{p.pack?.name || ''} · {t('{n} 条目 / {m} 档', { n: p.entries || 0, m: p.tiers || 0 })}</span>
              {p.error && <span style={{ color: 'var(--err)' }}> · {p.error}</span>}
            </span>
            <button type="button" className="sm danger" onClick={() => void remove(p.file)}>{t('移除')}</button>
          </div>
        ))}
        {errors.length > 0 && <div style={{ color: 'var(--err)', fontSize: 12 }}>{errors.map((e: any) => (typeof e === 'string' ? e : JSON.stringify(e))).join(' · ')}</div>}
      </div>
      <div className="settings-block">
        <h3>{t('安装 / 校验价格包')}</h3>
        <div className="row gap-sm" style={{ flexWrap: 'wrap' }}>
          <input value={path} onChange={(e) => setPath(e.target.value)} placeholder={t('价格包 .json 文件或目录路径')} style={{ flex: 1, minWidth: 260 }} />
          <button type="button" className="sm" disabled={!!busy} onClick={() => void act('validate')}>{busy === 'validate' ? t('校验中…') : t('校验')}</button>
          <button type="button" className="sm primary" disabled={!!busy} onClick={() => void act('add')}>{busy === 'add' ? t('安装中…') : t('安装')}</button>
        </div>
        {last && <div style={{ marginTop: 8 }}><JsonView value={last} /></div>}
      </div>
      <div className="settings-block">
        <h3>{t('已安装价格条目')} <span className="muted">({entries.length})</span></h3>
        {entries.slice(0, 80).map((e) => (
          <div key={e.pack + ':' + e.key} className="row" style={{ justifyContent: 'space-between', padding: '3px 0', fontSize: 12 }}>
            <span className="mono">{e.key}</span>
            <span className="muted">{e.pack}</span>
          </div>
        ))}
        {entries.length > 80 && <div className="muted">{t('仅显示前 80 条')}</div>}
      </div>
    </div>
  );
}

function PluginsSection() {
  const push = useToast();
  const { t } = useI18n();
  const [data, setData] = useState<any>(null);
  const [path, setPath] = useState('');
  const [busy, setBusy] = useState('');
  const [last, setLast] = useState<any>(null);

  const load = useCallback(() => {
    get('/api/plugins')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);
  useEffect(load, [load]);

  const submit = async (validateOnly: boolean, file?: File) => {
    setBusy(validateOnly ? 'validate' : 'install');
    setLast(null);
    try {
      let r: any;
      if (file) {
        const fd = new FormData();
        fd.append('file', file);
        r = await api('/api/plugins', { method: 'POST', body: fd });
      } else {
        if (!path.trim()) throw new Error(t('需要插件文件或目录路径'));
        r = await post('/api/plugins', { path: path.trim(), validate_only: validateOnly });
      }
      setLast(r);
      push(r.ok ? t('完成') : t('失败'), r.ok ? 'ok' : 'err');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy('');
    }
  };

  const remove = async (id: string) => {
    if (!window.confirm(t('移除插件 {id}？', { id }))) return;
    try {
      await del('/api/plugins/' + encodeURIComponent(id));
      push(t('已移除'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const rows: any[] = data?.plugins || [];
  return (
    <div className="settings-section">
      <div className="settings-block">
        <h3>{t('插件')} <span className="muted">{data ? t('{n} 个插件，{i} 个已安装', { n: rows.length, i: data.installed || 0 }) : ''}</span></h3>
        <div className="muted" style={{ marginBottom: 8, fontSize: 12 }}>{t('插件目录：{d}', { d: data?.dir || '—' })}</div>
        {rows.map((p) => (
          <div className="row" key={p.id} style={{ justifyContent: 'space-between', padding: '5px 0', alignItems: 'center', gap: 8 }}>
            <span style={{ minWidth: 0 }}>
              <span className="mono">{p.id}</span> {p.name ? `· ${p.name}` : ''} {p.version ? <span className="muted">v{p.version}</span> : null}
              {p.installed ? <span className="badge ok" style={{ marginLeft: 6 }}>{t('已安装')}</span> : <span className="badge" style={{ marginLeft: 6 }}>{t('内置')}</span>}
              {(p.providers || []).length > 0 && <span className="muted"> · {(p.providers || []).join(', ')}</span>}
              {p.error && <span style={{ color: 'var(--err)' }}> · {p.error}</span>}
            </span>
            {p.installed && <button type="button" className="sm danger" onClick={() => void remove(p.id)}>{t('移除')}</button>}
          </div>
        ))}
      </div>
      <div className="settings-block">
        <h3>{t('安装 / 校验插件')}</h3>
        <div className="row gap-sm" style={{ flexWrap: 'wrap' }}>
          <input value={path} onChange={(e) => setPath(e.target.value)} placeholder={t('插件 .yingce-plugin / manifest.json / 源码目录路径')} style={{ flex: 1, minWidth: 280 }} />
          <button type="button" className="sm" disabled={!!busy} onClick={() => void submit(true)}>{busy === 'validate' ? t('校验中…') : t('校验')}</button>
          <button type="button" className="sm primary" disabled={!!busy} onClick={() => void submit(false)}>{busy === 'install' ? t('安装中…') : t('安装')}</button>
          <label className="sm ghost" style={{ cursor: 'pointer', display: 'inline-flex', alignItems: 'center', padding: '4px 8px', border: '1px solid var(--line)', borderRadius: 6 }}>
            {t('上传并安装')}
            <input type="file" accept=".yingce-plugin,.json" style={{ display: 'none' }} disabled={!!busy} onChange={(e) => { const f = e.target.files?.[0]; if (f) void submit(false, f); e.target.value = ''; }} />
          </label>
        </div>
        {last && <div style={{ marginTop: 8 }}><JsonView value={last} /></div>}
      </div>
    </div>
  );
}

function SurfacesSection() {
  const push = useToast();
  const { t } = useI18n();
  const [data, setData] = useState<any>(null);
  const [name, setName] = useState('');
  const [def, setDef] = useState('{\n  "description": "",\n  "tools": { "packs": ["core"] },\n  "models": {},\n  "policy": {}\n}');
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    get('/api/surfaces')
      .then(setData)
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);
  useEffect(load, [load]);

  const edit = (s: any) => {
    setName(s.name || '');
    setDef(JSON.stringify(s.definition || {}, null, 2));
  };

  const save = async () => {
    const id = name.trim();
    if (!id) { push(t('需要表面名称'), 'err'); return; }
    setBusy(true);
    try {
      const definition = parseJSONObject(def, 'definition', t);
      await put('/api/surfaces/' + encodeURIComponent(id), { definition });
      push(t('已保存'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const remove = async (id: string) => {
    if (!window.confirm(t('移除表面 {id}？', { id }))) return;
    try {
      await del('/api/surfaces/' + encodeURIComponent(id));
      push(t('已移除'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const rows: any[] = data?.surfaces || [];
  return (
    <div className="settings-section">
      <div className="settings-block">
        <h3>{t('表面 (Surface)')}</h3>
        <div className="muted" style={{ marginBottom: 8, fontSize: 12 }}>{t('surface 收窄某个入口点可见的 tools / models / 策略；编辑右侧 JSON 后保存即可创建或更新。')}</div>
        {rows.length === 0 && <div className="muted">{t('还没有表面定义')}</div>}
        {rows.map((s) => (
          <div className="row" key={s.name} style={{ justifyContent: 'space-between', padding: '5px 0', alignItems: 'center', gap: 8 }}>
            <span>
              <span className="mono">{s.name}</span> {s.description ? <span className="muted">· {s.description}</span> : null}
              <span className="muted"> · {t('{n} 个工具', { n: s.toolCount || 0 })}{s.schemaBytes ? ` · ${s.schemaBytes} B` : ''} · allowConfig={String(!!s.allowConfig)}</span>
              {s.bound && <span className="badge ok" style={{ marginLeft: 6 }}>{t('当前绑定')}</span>}
              {s.error && <span style={{ color: 'var(--err)' }}> · {s.error}</span>}
            </span>
            <span className="row gap-sm">
              <button type="button" className="sm" onClick={() => edit(s)}>{t('编辑')}</button>
              <button type="button" className="sm danger" onClick={() => void remove(s.name)}>{t('移除')}</button>
            </span>
          </div>
        ))}
      </div>
      <div className="settings-block">
        <h3>{t('新建 / 编辑表面')}</h3>
        <div className="row gap-sm" style={{ marginBottom: 8 }}>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder={t('名称')} style={{ width: 200 }} />
          <button type="button" className="sm primary" disabled={busy} onClick={() => void save()}>{busy ? t('保存中…') : t('保存')}</button>
          <button type="button" className="sm" onClick={() => { setName(''); setDef('{\n  "description": "",\n  "tools": { "packs": ["core"] },\n  "models": {},\n  "policy": {}\n}'); }}>{t('重置')}</button>
        </div>
        <textarea value={def} onChange={(e) => setDef(e.target.value)} rows={12} spellCheck={false} className="mono" style={{ width: '100%', fontSize: 12 }} />
      </div>
    </div>
  );
}

function StorageSection() {
  const push = useToast();
  const { t } = useI18n();
  const [stats, setStats] = useState<any>(null);
  const [objData, setObjData] = useState<any>(null);
  const [last, setLast] = useState<any>(null);
  const [busy, setBusy] = useState(false);
  const [objBusy, setObjBusy] = useState('');

  const load = useCallback(() => {
    get('/api/storage')
      .then(setStats)
      .catch((e) => push(errorText(e), 'err'));
    get('/api/storage/objects')
      .then(setObjData)
      .catch(() => {});
  }, [push]);
  useEffect(load, [load]);

  const gc = async (dryRun: boolean) => {
    if (!dryRun && !window.confirm(t('清理旧草稿、已结束导出记录与过期帧预览？不会删除资产库（已配置 OSS 时同时清理过期对象）。'))) return;
    setBusy(true);
    try {
      const r = await post('/api/storage/gc', { dry_run: dryRun });
      setLast(r);
      push(dryRun ? t('预演完成') : t('清理完成'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const delObj = async (key: string) => {
    if (!window.confirm(t('删除 OSS 对象 {k}？本地资产库不受影响。', { k: key }))) return;
    setObjBusy(key);
    try {
      await api('/api/storage/objects?key=' + encodeURIComponent(key), { method: 'DELETE' });
      push(t('已删除'), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setObjBusy('');
    }
  };

  const copyURL = (url: string) => {
    navigator.clipboard?.writeText(url).then(
      () => push(t('已复制 OSS URL'), 'ok'),
      () => push(t('复制失败'), 'err'),
    );
  };

  const d = stats?.dimensions || {};
  const obj = (objData && objData.configured !== undefined ? objData : null) || stats?.object || { configured: false };
  const objects: any[] = objData?.objects || [];
  const row = (label: string, value: string) => (
    <div className="row" style={{ justifyContent: 'space-between', padding: '4px 0', fontSize: 12.5 }}>
      <span className="muted">{label}</span>
      <span className="mono">{value}</span>
    </div>
  );
  return (
    <div className="settings-section">
      <div className="settings-block">
        <div className="row" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
          <h3 style={{ margin: 0 }}>{t('本地存储（资源维度）')}</h3>
          <div className="row gap-sm">
            <button type="button" className="sm" disabled={busy} onClick={() => void gc(true)}>{t('预演 GC')}</button>
            <button type="button" className="sm danger" disabled={busy} onClick={() => void gc(false)}>{busy ? t('清理中…') : t('运行 GC')}</button>
          </div>
        </div>
        {row(t('资产库'), t('{n} 件 · {b}', { n: d.assets?.count ?? stats?.assets ?? 0, b: fmtSize(d.assets?.bytes ?? stats?.assetsBytes) }))}
        {row(t('任务记录'), t('{g} 生成 · {e} 导出 · {b}', { g: d.tasks?.jobs ?? stats?.jobs ?? 0, e: d.tasks?.exportJobs ?? stats?.exportJobs ?? 0, b: fmtSize(d.tasks?.bytes ?? stats?.exportJobsBytes) }))}
        {row(t('本地模型'), fmtSize(d.resources?.modelsBytes ?? stats?.modelsBytes))}
        {row(t('草稿 tmp'), t('{n} 个目录 · {b}', { n: d.resources?.scratchRuns ?? stats?.tmpRuns ?? 0, b: fmtSize(d.resources?.scratchBytes ?? stats?.tmpBytes) }))}
        {row(t('缓存 prepared（含帧预览）'), t('{n} 条 · {b}', { n: d.resources?.preparedEntries ?? stats?.preparedEntries ?? 0, b: fmtSize(d.resources?.preparedBytes ?? stats?.preparedBytes) }))}
        {row(t('向量索引'), fmtSize(d.resources?.vectorsBytes ?? stats?.vectorsBytes))}
        <div className="muted" style={{ fontSize: 11.5, marginTop: 6 }}>{t('草稿目录：{d}', { d: stats?.tmpDir || '—' })}</div>
      </div>
      <div className="settings-block">
        <div className="row" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
          <h3 style={{ margin: 0 }}>{t('对象存储（OSS）文件')}</h3>
          <div className="row gap-sm">
            {obj?.configured && <button type="button" className="sm ghost" onClick={load}><Icon name="refresh" size={13} /> {t('刷新')}</button>}
          </div>
        </div>
        {!obj?.configured ? (
          <div className="muted" style={{ fontSize: 12.5 }}>{t('未配置对象存储：{reason}', { reason: String(obj?.reason || '') })}</div>
        ) : (
          <>
            <div className="muted" style={{ fontSize: 12, marginBottom: 8 }}>
              {t('{provider} · bucket {bucket} · prefix {prefix} · TTL {ttl} · 已物化 {n} 个对象（过期 {e}）', {
                provider: obj.provider || '—', bucket: obj.bucket || '—', prefix: obj.pathPrefix || '—',
                ttl: obj.objectTtl || '—', n: obj.entries ?? objects.length, e: obj.expired ?? 0,
              })}
            </div>
            {objects.length === 0 ? (
              <div className="muted">{t('还没有物化对象（资产详情里「复制 OSS URL」或生成需要公网 URL 时自动上传）')}</div>
            ) : (
              <div style={{ maxHeight: 320, overflow: 'auto' }}>
                {objects.slice(0, 100).map((o) => (
                  <div className="row" key={o.key} style={{ justifyContent: 'space-between', padding: '5px 0', gap: 8, alignItems: 'center', borderBottom: '1px solid var(--line)' }}>
                    <span style={{ minWidth: 0 }}>
                      <span className="mono" style={{ fontSize: 11.5, overflowWrap: 'anywhere' }} title={o.key}>{o.key}</span>
                      <span className="muted" style={{ fontSize: 11 }}>
                        {' '}· {t('上传 {u}', { u: String(o.uploadedAt || '').replace('T', ' ').slice(0, 19) })}
                        {o.expiresAt ? t(' · 过期 {e}', { e: String(o.expiresAt).replace('T', ' ').slice(0, 19) }) : ''}
                      </span>
                      {o.expired ? <span className="badge err" style={{ marginLeft: 6 }}>{t('已过期')}</span> : <span className="badge ok" style={{ marginLeft: 6 }}>{t('有效')}</span>}
                    </span>
                    <span className="row gap-sm">
                      {o.url && <button type="button" className="sm" onClick={() => copyURL(o.url)}>{t('复制 URL')}</button>}
                      <button type="button" className="sm danger" disabled={objBusy === o.key} onClick={() => void delObj(o.key)}>{objBusy === o.key ? t('删除中…') : t('删除')}</button>
                    </span>
                  </div>
                ))}
                {objects.length > 100 && <div className="muted">{t('仅显示前 100 个对象（共 {n} 个）', { n: objects.length })}</div>}
              </div>
            )}
          </>
        )}
      </div>
      {last && (
        <div className="settings-block">
          <h3>{t('最近一次 GC 结果')}</h3>
          <JsonView value={last} />
        </div>
      )}
    </div>
  );
}

/* ── Service ───────────────────────────────────────────────────────────── */

function ServiceSection({ assets }: { assets: Asset[] }) {
  const { t } = useI18n();
  const [status, setStatus] = useState<any>(null);
  const [doctor, setDoctor] = useState<any>(null);
  const [busy, setBusy] = useState(false);

  const load = () => {
    setBusy(true);
    get('/api/status')
      .then(setStatus)
      .catch(() => {})
      .finally(() => setBusy(false));
    get('/api/doctor')
      .then(setDoctor)
      .catch(() => {});
  };
  useEffect(load, []);

  const checks: any[] = doctor?.checks || [];
  return (
    <div className="settings-section">
      <div className="settings-block">
        <h3>{t('本地服务')}</h3>
        <dl className="service-list">
          <dt>{t('版本')}</dt>
          <dd>{status?.version || '—'}</dd>
          <dt>{t('数据目录')}</dt>
          <dd className="mono">{status?.home || '—'}</dd>
          <dt>{t('配置文件')}</dt>
          <dd className="mono">{status?.configPath || '—'}</dd>
          <dt>{t('浏览器')}</dt>
          <dd className="mono" style={{ fontSize: 11.5 }}>{status?.browser || t('未找到')}</dd>
          <dt>{t('供应商 / 模型')}</dt>
          <dd>{status ? t('{p} 个供应商 · {m} 个模型', { p: status.providers, m: status.models }) : '—'}</dd>
          <dt>{t('作品 / 任务')}</dt>
          <dd>{t('{a} 件作品 · {t} 个任务', { a: assets.length, t: status?.tasks ?? '—' })}</dd>
          <dt>{t('工具')}</dt>
          <dd>{status?.mcpTools ?? '—'} {t('个可用')}</dd>
        </dl>
      </div>
      <div className="settings-block">
        <div className="row" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
          <h3 style={{ margin: 0 }}>{t('环境检查')} {doctor && (doctor.ok ? <span className="badge ok">{t('正常')}</span> : <span className="badge err">{t('有问题')}</span>)}</h3>
          <button type="button" className="sm ghost" onClick={load} disabled={busy}>
            <Icon name="refresh" size={13} /> {busy ? t('检查中…') : t('重新检查')}
          </button>
        </div>
        {checks.map((c, i) => (
          <div className="check-row" key={i}>
            <span className={`status-dot ${c.status === 'ok' ? 'ok' : c.status === 'fail' ? 'err' : 'warn'}`} style={{ marginTop: 5 }} />
            <span className="c-name">{c.name}</span>
            <span className="c-detail">{c.detail || (c.status === 'ok' ? t('正常') : '')}</span>
          </div>
        ))}
        {checks.length === 0 && <div className="muted">{t('正在检查…')}</div>}
      </div>
    </div>
  );
}

/* ── Config ────────────────────────────────────────────────────────────── */

function ConfigSection() {
  const push = useToast();
  const { t } = useI18n();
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
    setState(t('保存中…'));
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
      if (capsRaw && capsRaw !== '{}') {
        try {
          caps = JSON.parse(capsRaw);
        } catch (e: any) {
          throw new Error(t('模型能力：{err}', { err: e.message }));
        }
        if (!caps || typeof caps !== 'object' || Array.isArray(caps)) throw new Error(t('模型能力需要是 JSON 对象'));
      }
      const body = {
        browser: { path: f.browserPath.trim(), channel: f.browserChannel.trim() },
        storage: { backend: f.storageBackend, oss },
        tools: { allowConfig: !!f.toolsAllowConfig, disabled: split(f.toolsDisabled || '') },
        models: Object.assign({}, (loaded && loaded.models) || {}, { capabilities: caps }),
      };
      await put('/api/config', body);
      setState('');
      push(t('配置已保存'), 'ok');
      load();
    } catch (e) {
      setState(errorText(e));
      push(errorText(e), 'err');
    }
  };

  return (
    <div className="settings-section">
      <div className="muted">{t('保存在')} <code className="mono">{cfgPath || '…'}</code>{t('。密钥只写不读，留空表示保持原值。')}</div>

      <div className="settings-block">
        <h3>{t('浏览器渲染')}</h3>
        <div className="settings-grid">
          <label className="field">
            <span className="lab">{t('Chromium 路径')}</span>
            <input value={f.browserPath || ''} onChange={(e) => set({ browserPath: e.target.value })} placeholder={t('自动检测')} />
          </label>
          <label className="field">
            <span className="lab">{t('通道')}</span>
            <input value={f.browserChannel || ''} onChange={(e) => set({ browserChannel: e.target.value })} placeholder="stable / beta / dev" />
          </label>
        </div>
      </div>

      <div className="settings-block">
        <h3>{t('存储')}</h3>
        <div className="settings-grid">
          <label className="field">
            <span className="lab">{t('后端')}</span>
            <select value={f.storageBackend || ''} onChange={(e) => set({ storageBackend: e.target.value })}>
              <option value="">{t('本地（默认）')}</option>
              <option value="local">local</option>
              <option value="oss">oss</option>
            </select>
          </label>
          <label className="field">
            <span className="lab">{t('OSS 提供商')}</span>
            <input value={f.ossProvider || ''} onChange={(e) => set({ ossProvider: e.target.value })} placeholder="aliyun / s3 …" />
          </label>
          <label className="field">
            <span className="lab">Bucket</span>
            <input value={f.ossBucket || ''} onChange={(e) => set({ ossBucket: e.target.value })} />
          </label>
          <label className="field">
            <span className="lab">Region</span>
            <input value={f.ossRegion || ''} onChange={(e) => set({ ossRegion: e.target.value })} />
          </label>
        </div>
        <details style={{ marginTop: 10 }}>
          <summary>{t('OSS 详细设置')}</summary>
          <div className="settings-grid" style={{ marginTop: 10 }}>
            <label className="field">
              <span className="lab">Endpoint</span>
              <input value={f.ossEndpoint || ''} onChange={(e) => set({ ossEndpoint: e.target.value })} />
            </label>
            <label className="field">
              <span className="lab">{t('公开访问地址')}</span>
              <input value={f.ossPublicBaseUrl || ''} onChange={(e) => set({ ossPublicBaseUrl: e.target.value })} />
            </label>
            <label className="field">
              <span className="lab">{t('路径前缀')}</span>
              <input value={f.ossPathPrefix || ''} onChange={(e) => set({ ossPathPrefix: e.target.value })} placeholder="vivat/" />
            </label>
            <label className="field">
              <span className="lab">{t('对象有效期')}</span>
              <input value={f.ossObjectTtl || ''} onChange={(e) => set({ ossObjectTtl: e.target.value })} placeholder="7d" />
            </label>
            <label className="field">
              <span className="lab">Access Key ID</span>
              <input value={f.ossAccessKeyId || ''} autoComplete="off" onChange={(e) => set({ ossAccessKeyId: e.target.value })} placeholder={t('留空保持原值')} />
            </label>
            <label className="field">
              <span className="lab">Access Key Secret</span>
              <input type="password" autoComplete="new-password" value={f.ossAccessKeySecret || ''} onChange={(e) => set({ ossAccessKeySecret: e.target.value })} placeholder={t('留空保持原值')} />
            </label>
          </div>
        </details>
      </div>

      <div className="settings-block">
        <h3>{t('工具')}</h3>
        <div className="settings-grid">
          <label className="field">
            <span className="lab">{t('停用的工具（逗号分隔）')}</span>
            <input value={f.toolsDisabled || ''} onChange={(e) => set({ toolsDisabled: e.target.value })} placeholder={t('例如 vivat_delete')} />
          </label>
          <label className="row gap-sm" style={{ alignSelf: 'end', paddingBottom: 8 }}>
            <input type="checkbox" checked={!!f.toolsAllowConfig} onChange={(e) => set({ toolsAllowConfig: e.target.checked })} /> {t('允许工具修改配置')}
          </label>
        </div>
      </div>

      <details className="settings-block" style={{ paddingTop: 0 }}>
        <summary>{t('模型能力（理解路由）')}</summary>
        <label className="field" style={{ marginTop: 10 }}>
          <span className="lab">{t('models.capabilities · 键为 <provider>://<model>，值形如 {inputs:[text,image,audio,video], maxImages}')}</span>
          <textarea rows={6} value={f.modelsCapabilities || ''} onChange={(e) => set({ modelsCapabilities: e.target.value })} />
        </label>
      </details>

      <div className="row">
        <button type="button" className="primary" onClick={() => void save()}>{t('保存配置')}</button>
        {state && <span className="muted">{state}</span>}
      </div>

      <details className="settings-block">
        <summary>{t('当前生效的配置（已脱敏）')}</summary>
        <div style={{ marginTop: 10 }}>
          <JsonView value={loaded || {}} />
        </div>
      </details>
    </div>
  );
}

/* ── Page ──────────────────────────────────────────────────────────────── */

type LocalModelInfo = { id: string; installed: boolean; bytes?: number };
type LocalModelsMap = { asr?: LocalModelInfo[]; embed?: LocalModelInfo[]; cutout?: LocalModelInfo[]; ocr?: LocalModelInfo[] };

const LOCAL_TARGETS: { target: 'asr' | 'embed' | 'cutout' | 'ocr'; label: string; note: string }[] = [
  { target: 'asr', label: '本地语音识别 (ASR)', note: 'SenseVoice-Small，本地转写默认模型' },
  { target: 'embed', label: '本地嵌入模型 (Embedding)', note: 'EmbeddingGemma 2 q4；安装模型不会自动建立索引，索引仍需显式建立' },
  { target: 'cutout', label: '本地抠图模型 (Cutout)', note: 'BiRefNet-lite 512 mix' },
  { target: 'ocr', label: '本地 OCR（PP-OCRv6）', note: 'PP-OCRv6 small（50 语种，含日语）；识别硬字幕/画面文字，安装模型不会自动建索引或修改资产库' },
];

/** Local model resources (ASR / embedding / cutout) — install/remove via vivat_models. */
function LocalModelsSection() {
  const { t } = useI18n();
  const push = useToast();
  const [models, setModels] = useState<LocalModelsMap | null>(null);
  const [busy, setBusy] = useState('');
  const load = useCallback(async () => {
    try {
      const r = await toolCall('vivat_models', {});
      const payload = r.data?.data ?? r.data ?? {};
      setModels((payload.localModels || {}) as LocalModelsMap);
    } catch (e) {
      push(errorText(e), 'err');
    }
  }, [push]);
  useEffect(() => {
    void load();
  }, [load]);
  const act = async (action: 'install' | 'remove', target: string, id: string) => {
    setBusy(target + ':' + id);
    try {
      const r = await toolCall('vivat_models', { action, target, id });
      if (r.isError) push(r.text || r.error || t('失败'), 'err');
      else push(action === 'install' ? t('已安装 {id}', { id }) : t('已移除 {id}', { id }), 'ok');
      await load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy('');
    }
  };
  return (
    <div className="settings-section" style={{ maxWidth: 760 }}>
      <h3>{t('本地模型（资源）')}</h3>
      <p className="muted">
        {t('本地模型是资源：安装/移除只影响本机模型文件，不会自动建索引或修改资产库；嵌入索引仍需在资产页显式建立。')}
      </p>
      {LOCAL_TARGETS.map(({ target, label, note }) => (
        <div key={target} className="card" style={{ marginTop: 12 }}>
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <strong>{t(label)}</strong>
            <span className="muted">{t(note)}</span>
          </div>
          <div style={{ marginTop: 8 }}>
            {(models?.[target] || []).length === 0 && <span className="muted">{t('没有已注册的模型')}</span>}
            {(models?.[target] || []).map((m) => (
              <div key={m.id} className="row" style={{ justifyContent: 'space-between', padding: '6px 0' }}>
                <span className="mono">{m.id}</span>
                <span className="row" style={{ gap: 8, alignItems: 'center' }}>
                  <span className="muted">{m.installed ? t('已安装') : t('未安装')}{m.bytes ? ` · ${Math.round(m.bytes / 1048576)} MiB` : ''}</span>
                  {m.installed ? (
                    <button type="button" className="sm danger" disabled={!!busy} onClick={() => void act('remove', target, m.id)}>
                      {busy === target + ':' + m.id ? t('处理中…') : t('移除')}
                    </button>
                  ) : (
                    <button type="button" className="sm primary" disabled={!!busy} onClick={() => void act('install', target, m.id)}>
                      {busy === target + ':' + m.id ? t('安装中…') : t('安装')}
                    </button>
                  )}
                </span>
              </div>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

/* ── MCP (Streamable HTTP endpoint + copyable client config) ─────────────── */

function McpSection() {
  const push = useToast();
  const { t } = useI18n();
  const [info, setInfo] = useState<any>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    get('/api/mcp/info')
      .then(setInfo)
      .catch((e) => setErr(errorText(e)));
  }, []);

  const copy = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => push(t('已复制{label}', { label }), 'ok'),
      () => push(t('复制失败'), 'err'),
    );
  };

  if (err) {
    return (
      <div className="settings-section">
        <div className="error">{err}</div>
      </div>
    );
  }
  if (!info) {
    return (
      <div className="settings-section">
        <p className="muted">{t('加载中…')}</p>
      </div>
    );
  }
  const url: string = info.url || '';
  const token: string = info.token || '';
  const header: string = info.authHeader || '';
  const urlWithToken: string = info.urlWithToken || url;
  const jsonConfig = JSON.stringify(
    { mcpServers: { vivat: { type: 'http', url, ...(header ? { headers: { Authorization: header } } : {}) } } },
    null,
    2,
  );
  const codexConfig = `[mcp_servers.vivat]\nurl = "${url}"\n` + (header ? `http_headers = { Authorization = "${header}" }\n` : '');
  const claudeCmd = `claude mcp add --transport http vivat ${url}` + (header ? ` --header "Authorization: Bearer ${token}"` : '');
  const stdio = info.stdio || {};
  const exe: string = stdio.command || 'vivat';
  const stdioArgs: string[] = Array.isArray(stdio.args) && stdio.args.length ? stdio.args : ['mcp'];
  const inContainer = !!stdio.inContainer;
  const quoteArg = (v: string) => (/\s/.test(v) ? `"${v}"` : v);
  const stdioJSON = JSON.stringify({ mcpServers: { vivat: { command: exe, args: stdioArgs } } }, null, 2);
  const stdioCodex = `[mcp_servers.vivat]\ncommand = ${JSON.stringify(exe)}\nargs = [${stdioArgs.map((a: string) => JSON.stringify(a)).join(', ')}]\n`;
  const stdioClaudeCmd = `claude mcp add vivat -- ${[exe, ...stdioArgs].map(quoteArg).join(' ')}`;
  const rows: { label: string; text: string; copyLabel: string }[] = [
    { label: t('MCP 端点（Streamable HTTP）'), text: url, copyLabel: t('MCP 端点') },
    ...(header ? [{ label: t('Authorization 请求头'), text: header, copyLabel: t('请求头') }] : []),
    ...(header ? [{ label: t('带 ?token= 的端点 URL（不支持自定义请求头的客户端）'), text: urlWithToken, copyLabel: t('端点 URL') }] : []),
    ...(info.assetDownload?.urlTemplate
      ? [{ label: t('产物下载 URL 模板（把 {asset_id} 换成 asset_… id，带 Authorization: Bearer）'), text: String(info.assetDownload.urlTemplate), copyLabel: t('下载 URL 模板') }]
      : []),
  ];
  return (
    <div className="settings-section">
      <div className="settings-block">
        <h3>{t('MCP 端点（Streamable HTTP）')}</h3>
        <p className="muted small">
          {t('vivat serve 启动后在 /mcp 固定提供 MCP；鉴权与 API 相同。局域网客户端需在 serve 的 --allow-hosts 中放行对应主机。')}
        </p>
        {rows.map((r) => (
          <div key={r.label} style={{ marginBottom: 10 }}>
            <div className="muted small" style={{ marginBottom: 4 }}>{r.label}</div>
            <div className="row gap-sm" style={{ alignItems: 'center' }}>
              <code style={{ flex: 1, wordBreak: 'break-all' }}>{r.text}</code>
              <button type="button" className="sm" onClick={() => copy(r.text, r.copyLabel)}>{t('复制')}</button>
            </div>
          </div>
        ))}
        {info.passwordRequired && (
          <p className="muted small">{t('已启用 WebUI 密码登录；MCP 客户端仍用上面的 bearer token 鉴权。')}</p>
        )}
      </div>
      <div className="settings-block">
        <h3>{t('客户端配置（可复制）')}</h3>
        <div className="muted small" style={{ marginBottom: 4 }}>{t('Claude Code')}</div>
        <pre className="text">{claudeCmd}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(claudeCmd, t('Claude Code 配置'))}>{t('复制')}</button></div>
        <div className="muted small" style={{ marginTop: 10, marginBottom: 4 }}>{t('Claude Code / Cursor .mcp.json')}</div>
        <pre className="text">{jsonConfig}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(jsonConfig, t('JSON 配置'))}>{t('复制')}</button></div>
        <div className="muted small" style={{ marginTop: 10, marginBottom: 4 }}>{t('Codex ~/.codex/config.toml')}</div>
        <pre className="text">{codexConfig}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(codexConfig, t('Codex 配置'))}>{t('复制')}</button></div>
        <p className="muted small" style={{ marginTop: 10 }}>
          {t('远程调用方传本地路径时工具会返回 upload_required（一次性上传 URL + curl 提示），上传后改用 asset:<id> 再调用。')}
        </p>
        <p className="muted small">
          {t('工具产物默认写到服务器 scratch（save=false）；远程调用要传 save=true 落成 asset，再用上面的下载模板取字节。')}
        </p>
      </div>
      <div className="settings-block">
        <h3>{t('stdio（本机 agent 直连）')}</h3>
        <p className="muted small">
          {t('仅用于运行 vivat 的这一台机器上的 agent：直接读写本地路径，不需要 token；可与上面的 HTTP 端点同时使用。')}
        </p>
        {inContainer && (
          <p className="muted small" style={{ color: 'var(--warn, #c80)' }}>
            {t('vivat serve 运行在容器里：下面的可执行文件路径是容器内的路径，宿主机上不可用。请在宿主机安装 vivat 用 stdio，或用上面的 HTTP 端点。')}
          </p>
        )}
        <div className="muted small" style={{ marginBottom: 4 }}>{t('Claude Code')}</div>
        <pre className="text">{stdioClaudeCmd}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(stdioClaudeCmd, t('stdio Claude Code 配置'))}>{t('复制')}</button></div>
        <div className="muted small" style={{ marginTop: 10, marginBottom: 4 }}>{t('Claude Code / Cursor .mcp.json')}</div>
        <pre className="text">{stdioJSON}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(stdioJSON, t('stdio JSON 配置'))}>{t('复制')}</button></div>
        <div className="muted small" style={{ marginTop: 10, marginBottom: 4 }}>{t('Codex ~/.codex/config.toml')}</div>
        <pre className="text">{stdioCodex}</pre>
        <div className="row gap-sm"><button type="button" className="sm" onClick={() => copy(stdioCodex, t('stdio Codex 配置'))}>{t('复制')}</button></div>
        <p className="muted small" style={{ marginTop: 10 }}>
          {t('也可在 vivat 所在机器上执行 vivat mcp --install claude|cursor|codex 直接写入客户端配置。')}
        </p>
      </div>
    </div>
  );
}

export function SettingsPage({
  assets,
  refreshAssets,
  section,
  onSection,
}: {
  assets: Asset[];
  refreshAssets: () => void;
  section?: string;
  onSection: (s: Section) => void;
}) {
  const { t } = useI18n();
  const active: Section = SECTIONS.some((s) => s.id === section) ? (section as Section) : 'providers';
  return (
    <div>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('设置')}</h1>
          <div className="page-sub">{t('供应商、工具、用量与本地服务。')}</div>
        </div>
      </div>
      <div className="settings-tabs" role="tablist" aria-label={t('设置分区')}>
        {SECTIONS.map((s) => (
          <button key={s.id} type="button" role="tab" aria-selected={active === s.id} className={active === s.id ? 'active' : ''} onClick={() => onSection(s.id)}>
            {t(s.label)}
          </button>
        ))}
      </div>
      {active === 'providers' && <ProvidersSection />}
      {active === 'local' && <LocalModelsSection />}
      {active === 'tools' && <ToolsSection assets={assets} refreshAssets={refreshAssets} />}
      {active === 'prices' && <PricesSection />}
      {active === 'plugins' && <PluginsSection />}
      {active === 'surfaces' && <SurfacesSection />}
      {active === 'storage' && <StorageSection />}
      {active === 'usage' && <UsageSection />}
      {active === 'service' && <ServiceSection assets={assets} />}
      {active === 'config' && <ConfigSection />}
      {active === 'mcp' && <McpSection />}
    </div>
  );
}

