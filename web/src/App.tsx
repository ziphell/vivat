import { useCallback, useEffect, useState } from 'react';
import { get, type Asset } from './api';
import { ToastProvider } from './components/Toast';
import { AgentPage } from './pages/Agent';
import { AssetsPage } from './pages/Assets';
import { OpsPage } from './pages/Ops';
import { OverviewPage } from './pages/Overview';
import { PlaygroundPage, type PendingRef } from './pages/Playground';
import { TasksPage } from './pages/Tasks';
import ProjectsPage from './project/ProjectsPage';
import { ToolsPage } from './pages/Tools';

type Tab = 'overview' | 'playground' | 'agent' | 'tools' | 'assets' | 'tasks' | 'projects' | 'ops';
const TABS: { id: Tab; label: string; hint: string }[] = [
  { id: 'overview', label: 'Overview', hint: '总览' },
  { id: 'playground', label: 'Playground', hint: '生成台' },
  { id: 'agent', label: 'Agent', hint: '媒体 Agent' },
  { id: 'tools', label: 'Tools', hint: '工具' },
  { id: 'assets', label: 'Assets', hint: '资产库' },
  { id: 'tasks', label: 'Tasks', hint: '任务' },
  { id: 'projects', label: 'Projects', hint: '项目与 NLE' },
  { id: 'ops', label: 'Ops', hint: '运维' },
];

function initialTab(): Tab {
  const raw = location.hash.replace(/^#\/?/, '');
  const h = (raw === 'timeline' ? 'projects' : raw) as Tab;
  return TABS.some((t) => t.id === h) ? h : 'overview';
}

export function App() {
  const [tab, setTab] = useState<Tab>(initialTab);
  const [nleFullscreen, setNleFullscreen] = useState(false);
  const [assets, setAssets] = useState<Asset[]>([]);
  const [status, setStatus] = useState<any>(null);
  const [pendingRefs, setPendingRefs] = useState<PendingRef[]>([]);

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
      .catch(() => {});
  }, [tab]);

  useEffect(() => {
    const onHash = () => setTab(initialTab());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  useEffect(() => {
    if (tab !== 'projects') setNleFullscreen(false);
  }, [tab]);

  const go = (t: Tab) => {
    if (t !== 'projects') setNleFullscreen(false);
    setTab(t);
    if (location.hash.replace(/^#\/?/, '') !== t) history.replaceState(null, '', '#' + t);
  };

  const useRefFromAssets = (accept: string, ref: string) => {
    setPendingRefs((p) => [...p, { accept, ref }]);
    go('playground');
  };

  const consumePendingRefs = useCallback(() => setPendingRefs([]), []);
  const full = tab === 'projects' && nleFullscreen;

  return (
    <ToastProvider>
      <div className={`app-shell${full ? ' nle-fullscreen' : ''}`}>
        {!full && (
          <aside className="app-sidebar">
            <div className="brand">
              <img className="brand-lockup" src="/brand/logo-lockup.svg" alt="vivat" />
              <img className="brand-mark" src="/brand/logo-mark.svg" alt="vivat" />
              <small>local workbench</small>
            </div>
            <nav className="side-nav" aria-label="WebUI navigation">
              {TABS.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className={tab === t.id ? 'active' : ''}
                  onClick={() => go(t.id)}
                  title={t.hint}
                >
                  <span className="side-nav-label">{t.label}</span>
                  <span className="side-nav-hint">{t.hint}</span>
                </button>
              ))}
            </nav>
            <div className="sidebar-meta">
              {status?.surface && <span className="badge brand">surface: {status.surface}</span>}
              {status?.version && <span>v{status.version}</span>}
            </div>
          </aside>
        )}
        <main className="app-main">
          <div className="app-main-inner">
            {tab === 'overview' && <OverviewPage assets={assets} onGoto={go} />}
            {tab === 'playground' && (
              <PlaygroundPage
                assets={assets}
                refreshAssets={refreshAssets}
                pendingRefs={pendingRefs}
                consumePendingRefs={consumePendingRefs}
              />
            )}
            {tab === 'agent' && <AgentPage />}
            {tab === 'tools' && <ToolsPage assets={assets} refreshAssets={refreshAssets} />}
            {tab === 'assets' && <AssetsPage assets={assets} refreshAssets={refreshAssets} onUseRef={useRefFromAssets} />}
            {tab === 'tasks' && <TasksPage />}
            {tab === 'projects' && <ProjectsPage onNleChange={setNleFullscreen} />}
            {tab === 'ops' && <OpsPage />}
          </div>
        </main>
      </div>
    </ToastProvider>
  );
}
