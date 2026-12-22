import { useEffect, useState } from 'react';
import { get, type Asset, type Job } from '../api';
import { JsonView } from '../components/JsonView';
import { errorText } from '../components/Toast';

type TabName = 'overview' | 'playground' | 'tools' | 'assets' | 'tasks' | 'timeline' | 'ops';

export function OverviewPage({ assets, onGoto }: { assets: Asset[]; onGoto: (tab: TabName) => void }) {
  const [status, setStatus] = useState<any>(null);
  const [doctor, setDoctor] = useState<any>(null);
  const [tasks, setTasks] = useState<Job[]>([]);
  const [err, setErr] = useState('');

  const load = () => {
    setErr('');
    get('/api/status').then(setStatus).catch((e) => setErr(errorText(e)));
    get('/api/tasks').then((r) => setTasks(r.tasks || [])).catch(() => {});
    get('/api/doctor').then(setDoctor).catch(() => {});
  };
  useEffect(load, []);

  const running = tasks.filter((t) => t.status === 'running').length;
  const failed = doctor && doctor.ok === false;

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 12 }}>
        <h2 style={{ margin: 0 }}>Overview</h2>
        <button onClick={load}>Refresh</button>
      </div>
      {err && <div className="card" style={{ color: 'var(--err)' }}>error: {err}</div>}
      {status && (
        <>
          <div className="stat-grid">
            <div className="stat"><div className="k">version</div><div className="v">{status.version}</div></div>
            <div className="stat"><div className="k">providers</div><div className="v">{status.providers}</div></div>
            <div className="stat"><div className="k">models</div><div className="v">{status.models}</div></div>
            <div className="stat"><div className="k">assets</div><div className="v">{assets.length}</div></div>
            <div className="stat"><div className="k">tasks</div><div className="v">{status.tasks}{running ? ` (${running} running)` : ''}</div></div>
            <div className="stat"><div className="k">mcp tools</div><div className="v">{status.mcpTools}</div></div>
            <div className="stat"><div className="k">browser</div><div className="v" style={{ fontSize: 13 }}>{status.browser || 'not found'}</div></div>
            {status.surface && <div className="stat"><div className="k">surface</div><div className="v">{status.surface}</div></div>}
          </div>
          <p className="muted" style={{ marginTop: 10 }}>
            home <code>{status.home}</code> · config <code>{status.configPath}</code>
          </p>
        </>
      )}
      <div className="card" style={{ marginTop: 14 }}>
        <h3>Quick actions</h3>
        <div className="row">
          <button className="primary" onClick={() => onGoto('playground')}>Generate media</button>
          <button onClick={() => onGoto('tools')}>Tools</button>
          <button onClick={() => onGoto('assets')}>Assets</button>
          <button onClick={() => onGoto('tasks')}>Tasks</button>
          <button onClick={() => onGoto('timeline')}>Timeline</button>
          <button onClick={() => onGoto('ops')}>Ops & Config</button>
        </div>
      </div>
      <div className="card">
        <h3>
          Doctor {doctor && (doctor.ok ? <span className="badge ok">ok</span> : <span className="badge err">problems</span>)}
        </h3>
        {doctor && Array.isArray(doctor.checks) ? (
          <div className="table-wrap" style={{ border: 0 }}>
            <table>
              <thead><tr><th>check</th><th>status</th><th>detail</th></tr></thead>
              <tbody>
                {doctor.checks.map((c: any, i: number) => (
                  <tr key={i}>
                    <td>{c.name}</td>
                    <td><span className={'badge ' + (c.status === 'ok' ? 'ok' : c.status === 'fail' ? 'err' : 'warn')}>{c.status}</span></td>
                    <td>{c.detail || ''}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="muted">{failed ? 'doctor reported problems' : 'loading…'}</div>
        )}
      </div>
      <details>
        <summary>Raw status</summary>
        <JsonView value={status || {}} />
      </details>
    </div>
  );
}
