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
const TABS: { id: Tab; label: string }[] = [
  { id: 'overview', label: 'Overview' },
  { id: 'playground', label: 'Playground' },
  { id: 'agent', label: 'Agent' },
  { id: 'tools', label: 'Tools' },
  { id: 'assets', label: 'Assets' },
  { id: 'tasks', label: 'Tasks' },
  { id: 'projects', label: 'Projects' },
  { id: 'ops', label: 'Ops' },
];

function initialTab(): Tab {
  const raw = location.hash.replace(/^#\/?/, '');
  const h = (raw === 'timeline' ? 'projects' : raw) as Tab;
  return TABS.some((t) => t.id === h) ? h : 'overview';
}

export function App() {
  const [tab, setTab] = useState<Tab>(initialTab);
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

  const go = (t: Tab) => {
    setTab(t);
    if (location.hash.replace(/^#\/?/, '') !== t) history.replaceState(null, '', '#' + t);
  };

  const useRefFromAssets = (accept: string, ref: string) => {
    setPendingRefs((p) => [...p, { accept, ref }]);
    go('playground');
  };

  const consumePendingRefs = useCallback(() => setPendingRefs([]), []);

  return (
    <ToastProvider>
      <div className="app">
        <header className="top">
          <div className="brand">
            <span className="dot" />
            vivat <small>local workbench</small>
          </div>
          <nav className="tabs">
            {TABS.map((t) => (
              <button key={t.id} className={tab === t.id ? 'active' : ''} onClick={() => go(t.id)}>
                {t.label}
              </button>
            ))}
          </nav>
          <span className="spacer" />
          <div className="meta">
            {status?.surface && <span className="badge brand">surface: {status.surface}</span>}
            {status?.version && <span>v{status.version}</span>}
          </div>
        </header>
        <main>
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
          {tab === 'projects' && <ProjectsPage />}
          {tab === 'ops' && <OpsPage />}
        </main>
      </div>
    </ToastProvider>
  );
}
