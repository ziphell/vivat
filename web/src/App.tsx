import { useCallback, useEffect, useState } from 'react';
import { get, type Asset } from './api';
import { ToastProvider } from './components/Toast';
import { AgentPage } from './pages/Agent';
import { CreatePage, type PendingRef } from './pages/Create';
import { LibraryPage } from './pages/Library';
import { SettingsPage } from './pages/Settings';
import { StoryPage } from './pages/Story';
import ProjectsPage from './project/ProjectsPage';
import { Icon } from './ui/icons';
import { useI18n } from './ui/i18n';

type Tab = 'create' | 'agent' | 'story' | 'library' | 'tasks' | 'projects' | 'settings';

const NAV: { id: Tab; label: string; icon: string; hint: string }[] = [
  { id: 'create', label: '生成', icon: 'spark', hint: '生成图像、视频、音频与文本' },
  { id: 'agent', label: '对话', icon: 'chat', hint: '和媒体 Agent 一起工作' },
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
  agent: ['agent', undefined],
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

export function App() {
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
  const flush = tab === 'agent' || full;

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
            {tab === 'agent' && <AgentPage />}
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
            {tab === 'projects' && <ProjectsPage onNleChange={setNleFullscreen} />}
            {tab === 'settings' && <SettingsPage assets={assets} refreshAssets={refreshAssets} section={sub} onSection={(s) => go('settings', s === 'providers' ? undefined : s)} />}
          </div>
        </main>
      </div>
    </ToastProvider>
  );
}
