import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { get, type Asset } from './api';
import { ToastProvider } from './components/Toast';
import { CreatePage, type PendingRef } from './pages/Create';
import EditingPage from './pages/Editing';
import { LibraryPage } from './pages/Library';
import { SettingsPage } from './pages/Settings';
import { StoryPage } from './pages/Story';
import ProjectsPage from './project/ProjectsPage';
import { Icon } from './ui/icons';
import { useI18n } from './ui/i18n';

type Tab = 'create' | 'editing' | 'story' | 'library' | 'tasks' | 'projects' | 'settings';

const NAV: { id: Tab; label: string; icon: string; hint: string }[] = [
  { id: 'create', label: '生成', icon: 'spark', hint: '生成图像、视频、音频与文本' },
  { id: 'editing', label: '剪辑', icon: 'chat', hint: '剪辑会话：自然语言驱动时间线、字幕与配音（session.jsonl）' },
  { id: 'story', label: '故事', icon: 'edit', hint: '故事/剧本：场景、节拍、POV 过滤、检查与投影' },
  { id: 'library', label: '资产', icon: 'grid', hint: '资产库：明确保留的作品与素材' },
  { id: 'tasks', label: '任务', icon: 'list', hint: '任务记录：执行状态、进度与费用' },
  { id: 'projects', label: '项目', icon: 'film', hint: '项目时间线与剪辑（可复用资源）' },
  { id: 'settings', label: '设置', icon: 'sliders', hint: '供应商、本地模型、工具与存储（资源）' },
];

const ALIAS: Record<string, [Tab, string | undefined]> = {
  create: ['create', undefined],
  playground: ['create', undefined],
  overview: ['create', undefined],
  editing: ['editing', undefined],
  edit: ['editing', undefined],
  story: ['story', undefined],
  stories: ['story', undefined],
  script: ['story', undefined],
  library: ['library', undefined],
  assets: ['library', undefined],
  works: ['library', undefined],
  tasks: ['tasks', undefined],
  projects: ['projects', undefined],
  timeline: ['projects', undefined],
  settings: ['settings', undefined],
  ops: ['settings', undefined],
  tools: ['settings', 'tools'],
};

function parseHash(): [Tab, string | undefined] {
  const raw = location.hash.replace(/^#\/?/, '');
  const [head, tail] = raw.split('/');
  const hit = ALIAS[(head || '').toLowerCase()];
  if (!hit) return ['create', undefined];
  const sub = tail || hit[1];
  return [hit[0], sub];
}

type Theme = 'auto' | 'light' | 'dark';
const THEMES: Theme[] = ['auto', 'light', 'dark'];
const THEME_ICON: Record<Theme, string> = { auto: 'monitor', light: 'sun', dark: 'moon' };
const THEME_LABEL: Record<Theme, string> = { auto: '主题：跟随系统', light: '主题：浅色', dark: '主题：深色' };

function readTheme(): Theme {
  try {
    const t = localStorage.getItem('vivat.theme') as Theme | null;
    return t && THEMES.includes(t) ? t : 'auto';
  } catch {
    return 'auto';
  }
}

function applyTheme(t: Theme) {
  const el = document.documentElement;
  if (t === 'auto') el.removeAttribute('data-theme');
  else el.setAttribute('data-theme', t);
}

/** Single-user password gate shown when `vivat serve` has a login password. */
function LoginGate({ onAuthed }: { onAuthed: () => void }) {
  const { t } = useI18n();
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!password || busy) return;
    setBusy(true);
    setError('');
    try {
      const res = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ password }),
      });
      if (!res.ok) {
        if (res.status === 429) throw new Error(t('尝试次数过多，请稍后再试'));
        throw new Error(res.status === 401 ? t('密码错误') : `${res.status}`);
      }
      setPassword('');
      onAuthed();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-gate">
      <form className="login-card" onSubmit={submit}>
        <img className="login-lockup" src="/brand/logo-lockup.svg" alt="vivat" />
        <p className="login-hint">{t('请输入访问密码')}</p>
        <input
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          placeholder={t('密码')}
          autoFocus
          autoComplete="current-password"
          aria-label={t('密码')}
        />
        {error && (
          <div className="login-error" role="alert">
            {error}
          </div>
        )}
        <button type="submit" className="primary" disabled={busy || !password}>
          {busy ? t('登录中…') : t('登录')}
        </button>
      </form>
    </div>
  );
}

type AuthState = { passwordRequired: boolean; authenticated: boolean };

export function App() {
  // Password login (optional): the bearer token in the URL still authenticates
  // automatically; when a password is configured the WebUI shows the gate.
  const [auth, setAuth] = useState<AuthState | null>(null);

  const checkAuth = useCallback(() => {
    fetch('/api/auth/status')
      .then((res) => (res.ok ? res.json() : null))
      .then((s) => {
        if (s && typeof s.passwordRequired === 'boolean') {
          setAuth({ passwordRequired: !!s.passwordRequired, authenticated: !!s.authenticated });
        } else {
          // Older daemon without /api/auth/status: behave as before (token only).
          setAuth({ passwordRequired: false, authenticated: true });
        }
      })
      .catch(() => setAuth({ passwordRequired: false, authenticated: true }));
  }, []);

  useEffect(() => {
    checkAuth();
  }, [checkAuth]);

  if (!auth) return null;
  if (auth.passwordRequired && !auth.authenticated) {
    return (
      <ToastProvider>
        <LoginGate onAuthed={checkAuth} />
      </ToastProvider>
    );
  }
  return <AppShell passwordLogin={auth.passwordRequired} onLoggedOut={checkAuth} />;
}

function AppShell({ passwordLogin, onLoggedOut }: { passwordLogin: boolean; onLoggedOut: () => void }) {
  const [route, setRoute] = useState<[Tab, string | undefined]>(parseHash);
  const [tab, sub] = route;
  const [nleFullscreen, setNleFullscreen] = useState(false);
  const [assets, setAssets] = useState<Asset[]>([]);
  const [status, setStatus] = useState<any>(null);
  const [pendingRefs, setPendingRefs] = useState<PendingRef[]>([]);
  const [theme, setTheme] = useState<Theme>(readTheme);
  const { t, lang, toggleLang } = useI18n();

  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  const cycleTheme = () => {
    const next = THEMES[(THEMES.indexOf(theme) + 1) % THEMES.length]!;
    setTheme(next);
    try {
      localStorage.setItem('vivat.theme', next);
    } catch {
      /* ignore */
    }
  };

  const refreshAssets = useCallback(() => {
    get('/api/assets')
      .then((r) => setAssets(r.assets || []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    refreshAssets();
  }, [refreshAssets]);

  useEffect(() => {
    get('/api/status')
      .then(setStatus)
      .catch(() => setStatus(null));
  }, [tab]);

  useEffect(() => {
    const onHash = () => setRoute(parseHash());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  useEffect(() => {
    if (tab !== 'projects') setNleFullscreen(false);
  }, [tab]);

  const go = useCallback((t: Tab, sub?: string) => {
    if (t !== 'projects') setNleFullscreen(false);
    setRoute([t, sub]);
    const hash = '#' + t + (sub ? '/' + sub : '');
    if (location.hash !== hash) history.replaceState(null, '', hash);
  }, []);

  const useRefFromAssets = (accept: string, ref: string) => {
    setPendingRefs((p) => [...p, { accept, ref }]);
    go('create');
  };

  const consumePendingRefs = useCallback(() => setPendingRefs([]), []);
  const full = tab === 'projects' && nleFullscreen;
  const flush = full || tab === 'editing';

  return (
    <ToastProvider>
      <div className={`app-shell${full ? ' nle-fullscreen' : ''}`}>
        {!full && (
          <aside className="app-sidebar">
            <div className="brand">
              <img className="brand-lockup" src="/brand/logo-lockup.svg" alt="vivat" />
              <img className="brand-mark" src="/brand/logo-mark.svg" alt="vivat" />
            </div>
            <nav className="side-nav" aria-label={t('主导航')}>
              {NAV.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  className={tab === item.id ? 'active' : ''}
                  onClick={() => go(item.id)}
                  title={t(item.hint)}
                  aria-current={tab === item.id ? 'page' : undefined}
                >
                  <Icon name={item.icon} />
                  <span className="side-nav-label">{t(item.label)}</span>
                </button>
              ))}
            </nav>
            <div className="sidebar-foot">
              <span className={`status-dot ${status ? 'ok' : 'err'}`} title={status ? t('本地服务已连接') : t('本地服务未连接')} />
              <span className="ver" title={status?.home || ''}>{status?.version ? `vivat ${status.version}` : t('离线')}</span>
              {passwordLogin && (
                <button
                  type="button"
                  className="icon-btn"
                  onClick={() => {
                    fetch('/api/auth/logout', { method: 'POST' }).finally(onLoggedOut);
                  }}
                  title={t('退出登录')}
                  aria-label={t('退出登录')}
                >
                  <Icon name="close" size={14} />
                </button>
              )}
              <button
                type="button"
                className="icon-btn lang-btn"
                onClick={toggleLang}
                title={t('切换语言')}
                aria-label={t('切换语言')}
              >
                {lang === 'zh' ? 'EN' : '中文'}
              </button>
              <button type="button" className="icon-btn" onClick={cycleTheme} title={t(THEME_LABEL[theme])} aria-label={t(THEME_LABEL[theme])}>
                <Icon name={THEME_ICON[theme]} size={15} />
              </button>
            </div>
          </aside>
        )}
        <main className="app-main">
          <div className={`app-main-inner${flush ? ' flush' : ''}`}>
            {tab === 'create' && (
              <CreatePage
                assets={assets}
                refreshAssets={refreshAssets}
                pendingRefs={pendingRefs}
                consumePendingRefs={consumePendingRefs}
                onGotoSettings={() => go('settings')}
              />
            )}
            {tab === 'editing' && <EditingPage assets={assets} onOpenNle={(p, tid) => go('projects', encodeURIComponent(p) + '/' + encodeURIComponent(tid))} />}
            {tab === 'story' && <StoryPage />}
            {(tab === 'library' || tab === 'tasks') && (
              <LibraryPage
                assets={assets}
                refreshAssets={refreshAssets}
                onUseRef={useRefFromAssets}
                view={tab === 'tasks' || sub === 'tasks' ? 'tasks' : 'works'}
                onView={(v) => go(v === 'tasks' ? 'tasks' : 'library')}
              />
            )}
            {tab === 'projects' && <ProjectsPage onNleChange={setNleFullscreen} sub={sub} assets={assets} />}
            {tab === 'settings' && <SettingsPage assets={assets} refreshAssets={refreshAssets} section={sub} onSection={(s) => go('settings', s === 'providers' ? undefined : s)} />}
          </div>
        </main>
      </div>
    </ToastProvider>
  );
}
