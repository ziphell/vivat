import { useEffect, useMemo, useState } from 'react';
import { get, post } from '../api';
import { errorText, useToast } from './Toast';
import { useI18n } from '../ui/i18n';

type Step = 'pick' | 'connect' | 'models';

interface CatalogModel {
  modelKey: string;
  providerModelKey: string;
  displayName: string;
  capability: string;
  protocol: string;
  description?: string;
  supported: boolean;
  unsupportedReason?: string;
}

interface CatalogProvider {
  id: string;
  name: string;
  summary?: string;
  website?: string;
  baseUrl: string;
  keyGuide: { url?: string; steps?: string[]; keyPattern?: string; promo?: string };
  models: CatalogModel[];
  installed: boolean;
  installedProviders?: string[];
}

interface VerifyResult {
  upstreamModelCount: number;
  availableModels: string[];
  missingModels: string[];
}

const capabilityLabels: Record<string, string> = { text: '文本', image: '图片', video: '视频', audio: '音频', transcription: '转写' };

export function ProviderCatalogWizard({
  open,
  onClose,
  onInstalled,
}: {
  open: boolean;
  onClose: () => void;
  onInstalled: (count: number, providerCount: number) => void;
}) {
  const push = useToast();
  const { t } = useI18n();
  const [providers, setProviders] = useState<CatalogProvider[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [step, setStep] = useState<Step>('pick');
  const [provider, setProvider] = useState<CatalogProvider | null>(null);
  const [apiKey, setApiKey] = useState('');
  const [verifying, setVerifying] = useState(false);
  const [verifyError, setVerifyError] = useState('');
  const [verified, setVerified] = useState<VerifyResult | null>(null);
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [installing, setInstalling] = useState(false);
  const [installError, setInstallError] = useState('');

  useEffect(() => {
    if (!open) return;
    setStep('pick');
    setProvider(null);
    setApiKey('');
    setVerified(null);
    setVerifyError('');
    setInstallError('');
    setSelected({});
    setLoading(true);
    setLoadError('');
    get('/api/provider-catalog')
      .then((r) => setProviders(r.providers || []))
      .catch((e) => setLoadError(errorText(e)))
      .finally(() => setLoading(false));
  }, [open]);

  const missingSet = useMemo(() => new Set(verified?.missingModels || []), [verified]);
  const keyHint = useMemo(() => {
    const pattern = provider?.keyGuide?.keyPattern;
    if (!pattern || !apiKey.trim()) return null;
    try {
      return new RegExp(pattern).test(apiKey.trim());
    } catch {
      return null;
    }
  }, [provider, apiKey]);

  const chosen = useMemo(() => {
    if (!provider) return [];
    return provider.models.filter((m) => m.supported && selected[m.modelKey] && !missingSet.has(m.modelKey));
  }, [provider, selected, missingSet]);

  const grouped = useMemo(() => {
    const out: Record<string, CatalogModel[]> = {};
    for (const m of provider?.models || []) {
      (out[m.capability] = out[m.capability] || []).push(m);
    }
    return out;
  }, [provider]);

  if (!open) return null;

  const choose = (p: CatalogProvider) => {
    setProvider(p);
    setApiKey('');
    setVerified(null);
    setVerifyError('');
    setInstallError('');
    setSelected(Object.fromEntries(p.models.map((m) => [m.modelKey, m.supported])));
    setStep('connect');
  };

  const runVerify = async (skip: boolean) => {
    if (!provider) return;
    if (!apiKey.trim()) {
      setVerifyError(t('请填写 API Key'));
      return;
    }
    if (skip) {
      setVerified(null);
      setSelected(Object.fromEntries(provider.models.map((m) => [m.modelKey, m.supported])));
      setStep('models');
      return;
    }
    setVerifying(true);
    setVerifyError('');
    try {
      const r = await post(`/api/provider-catalog/${encodeURIComponent(provider.id)}/verify`, { apiKey: apiKey.trim() });
      const result: VerifyResult = r.verify;
      setVerified(result);
      const missing = new Set(result.missingModels || []);
      setSelected(Object.fromEntries(provider.models.map((m) => [m.modelKey, m.supported && !missing.has(m.modelKey)])));
      setStep('models');
    } catch (e) {
      setVerifyError(errorText(e));
    } finally {
      setVerifying(false);
    }
  };

  const install = async () => {
    if (!provider || chosen.length === 0) return;
    setInstalling(true);
    setInstallError('');
    try {
      const r = await post(`/api/provider-catalog/${encodeURIComponent(provider.id)}/install`, {
        apiKey: apiKey.trim(),
        models: chosen.map((m) => m.modelKey),
      });
      const providers = r.installed?.providers?.length || 0;
      const count = r.installed?.modelCount || 0;
      push(t('已接入 {name}：{n} 个模型，{p} 个供应商', { name: provider.name, n: count, p: providers }), 'ok');
      onInstalled(count, providers);
    } catch (e) {
      setInstallError(errorText(e));
    } finally {
      setInstalling(false);
    }
  };

  const steps: { key: Step; label: string }[] = [
    { key: 'pick', label: t('选择服务商') },
    { key: 'connect', label: t('填写 Key') },
    { key: 'models', label: t('选择模型') },
  ];
  const stepIndex = steps.findIndex((s) => s.key === step);

  return (
    <div className="panel" style={{ padding: 18, display: 'grid', gap: 14 }}>
      <div className="row" style={{ justifyContent: 'space-between' }}>
        <h3 style={{ fontSize: 14 }}>{t('从服务商目录接入')}</h3>
        <button type="button" className="icon-btn sm" onClick={() => !installing && onClose()} aria-label={t('关闭')}>
          <IconClose />
        </button>
      </div>
      <div className="muted">
        {steps.map((s, i) => (
          <span key={s.key}>
            {i > 0 ? ' → ' : ''}
            <strong style={{ opacity: i === stepIndex ? 1 : 0.55 }}>
              {i + 1}. {s.label}
            </strong>
          </span>
        ))}
      </div>

      {step === 'pick' && (
        <div style={{ display: 'grid', gap: 10 }}>
          {loading && <div className="muted">{t('正在读取服务商目录…')}</div>}
          {loadError && <div style={{ color: 'var(--danger, #b42318)' }}>{loadError}</div>}
          {!loading && !loadError && providers.length === 0 && <div className="muted">{t('目录里没有可用的服务商')}</div>}
          {providers.map((p) => (
            <div key={p.id} className="provider-row">
              <div style={{ display: 'grid', gap: 4 }}>
                <div>
                  <strong>{p.name}</strong>{' '}
                  <span className="muted mono">{p.id}</span>{' '}
                  {p.installed && <span className="muted">· {t('已接入 {n} 个供应商', { n: p.installedProviders?.length || 0 })}</span>}
                </div>
                {p.summary && <div className="muted">{p.summary}</div>}
                <div className="muted">
                  {t('{n} 个模型', { n: p.models.filter((m) => m.supported).length })} · <span className="mono">{p.baseUrl}</span>
                </div>
              </div>
              <div className="provider-actions">
                <button type="button" className="primary sm" onClick={() => choose(p)}>
                  {t('接入')}
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {step === 'connect' && provider && (
        <div style={{ display: 'grid', gap: 12 }}>
          <div className="muted">{provider.summary || provider.name}</div>
          <div className="panel" style={{ padding: 12, display: 'grid', gap: 8 }}>
            <div>
              <strong>{t('如何获取 API Key')}</strong>
            </div>
            <ol style={{ margin: 0, paddingLeft: 20, display: 'grid', gap: 4 }}>
              {(provider.keyGuide?.steps || []).map((s, i) => (
                <li key={i}>{s}</li>
              ))}
            </ol>
            {(provider.keyGuide?.url || provider.website) && (
              <div>
                <a className="button sm ghost" href={provider.keyGuide?.url || provider.website} target="_blank" rel="noreferrer">
                  {t('打开网关登录 / 注册')}
                </a>
              </div>
            )}
          </div>
          <label className="field">
            <span className="lab">API Key</span>
            <input type="password" autoComplete="new-password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder={t('粘贴 API Key（例如 sk-vm-…）')} />
            {keyHint !== null && <span className="muted">{keyHint ? t('格式正确') : t('格式与该服务商的 Key 规则不符')}</span>}
          </label>
          {provider.keyGuide?.promo && <div className="muted">{provider.keyGuide.promo}</div>}
          {verifyError && <div style={{ color: 'var(--danger, #b42318)' }}>{verifyError}</div>}
          <div className="row">
            <button type="button" className="primary" disabled={verifying || !apiKey.trim()} onClick={() => void runVerify(false)}>
              {verifying ? t('正在验证…') : t('验证并继续')}
            </button>
            <button type="button" className="ghost" disabled={verifying || !apiKey.trim()} onClick={() => void runVerify(true)}>
              {t('跳过验证，直接选模型')}
            </button>
            <button type="button" onClick={() => setStep('pick')} disabled={verifying}>
              {t('上一步')}
            </button>
          </div>
        </div>
      )}

      {step === 'models' && provider && (
        <div style={{ display: 'grid', gap: 12 }}>
          {verified && (
            <div className="muted">
              {t('上游可见 {n} 个模型 · 可用 {a} · 缺失 {m}', {
                n: verified.upstreamModelCount,
                a: verified.availableModels.length,
                m: verified.missingModels.length,
              })}
              {verified.missingModels.length > 0 ? ` · ${t('缺失')}: ${verified.missingModels.join(', ')}` : ''}
            </div>
          )}
          <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
            <button type="button" className="sm ghost" onClick={() => setSelected(Object.fromEntries(provider.models.filter((m) => m.supported && !missingSet.has(m.modelKey)).map((m) => [m.modelKey, true])))}>
              {t('全选')}
            </button>
            <button type="button" className="sm ghost" onClick={() => setSelected({})}>
              {t('清空')}
            </button>
            <span className="muted">{t('已选 {n} / {t} 个模型', { n: chosen.length, t: provider.models.filter((m) => m.supported).length })}</span>
          </div>
          {Object.keys(grouped).map((cap) => (
            <div key={cap} style={{ display: 'grid', gap: 4 }}>
              <strong style={{ fontSize: 13 }}>{t(capabilityLabels[cap] || cap)}</strong>
              {grouped[cap].map((m) => {
                const missing = missingSet.has(m.modelKey);
                const disabled = !m.supported || missing;
                return (
                  <label key={m.modelKey} className="row gap-sm" style={{ opacity: disabled ? 0.55 : 1 }}>
                    <input
                      type="checkbox"
                      disabled={disabled}
                      checked={Boolean(selected[m.modelKey]) && !disabled}
                      onChange={(e) => setSelected((cur) => ({ ...cur, [m.modelKey]: e.target.checked }))}
                    />
                    <span>{m.displayName}</span>
                    <span className="muted mono">{m.modelKey}</span>
                    <span className="muted">{m.protocol}</span>
                    {!m.supported && m.unsupportedReason && <span className="muted">· {m.unsupportedReason}</span>}
                    {m.supported && missing && <span className="muted">· {t('网关不可用')}</span>}
                  </label>
                );
              })}
            </div>
          ))}
          {installError && <div style={{ color: 'var(--danger, #b42318)' }}>{installError}</div>}
          <div className="row">
            <button type="button" className="primary" disabled={installing || chosen.length === 0} onClick={() => void install()}>
              {installing ? t('正在接入…') : t('接入并启用 {n} 个模型', { n: chosen.length })}
            </button>
            <button type="button" onClick={() => setStep('connect')} disabled={installing}>
              {t('上一步')}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function IconClose() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <path d="M18 6 6 18M6 6l12 12" />
    </svg>
  );
}
