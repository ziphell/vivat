import { useCallback, useEffect, useState } from 'react';
import { TERMINAL, fmtTime, get, post, taskCost, type Job } from '../api';
import { AssetResultCard } from '../components/MediaCard';
import { JsonView } from '../components/JsonView';
import { errorText, useToast } from '../components/Toast';

function statusBadge(s: string) {
  const cls = s === 'succeeded' ? 'ok' : s === 'failed' || s === 'canceled' || s === 'interrupted' ? 'err' : 'warn';
  return <span className={'badge ' + cls}>{s}</span>;
}

function Variance({ job }: { job: Job }) {
  const q = job.quote;
  const b = job.billing;
  if (!q || !b || !q.microcredits || !b.costMicrocredits) return null;
  const pct = ((b.costMicrocredits - q.microcredits) / q.microcredits) * 100;
  return (
    <span className="muted">
      actual vs quote: {pct >= 0 ? '+' : ''}
      {pct.toFixed(1)}%
    </span>
  );
}

export function TasksPage() {
  const push = useToast();
  const [list, setList] = useState<Job[]>([]);
  const [auto, setAuto] = useState(true);
  const [selId, setSelId] = useState('');
  const [detail, setDetail] = useState<Job | null>(null);
  const [busy, setBusy] = useState(false);

  const loadList = useCallback(() => {
    get('/api/tasks').then((r) => setList(r.tasks || [])).catch((e) => push(errorText(e), 'err'));
  }, [push]);

  const loadDetail = useCallback((id: string) => {
    if (!id) return;
    get('/api/tasks/' + encodeURIComponent(id))
      .then((r) => setDetail(r.task))
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);

  useEffect(() => {
    loadList();
  }, [loadList]);

  useEffect(() => {
    if (!auto) return;
    const t = setInterval(loadList, 2500);
    return () => clearInterval(t);
  }, [auto, loadList]);

  useEffect(() => {
    if (selId) loadDetail(selId);
    else setDetail(null);
  }, [selId, loadDetail]);

  useEffect(() => {
    if (!detail || TERMINAL.has(detail.status)) return;
    const t = setInterval(() => loadDetail(detail.id), 1500);
    return () => clearInterval(t);
  }, [detail, loadDetail]);

  const act = async (action: 'cancel' | 'resume') => {
    if (!detail) return;
    setBusy(true);
    try {
      const r = await post('/api/tasks/' + encodeURIComponent(detail.id), { action });
      if (r.ok === false) push(r.error || action + ' failed', 'err');
      else push(action + ' ok', 'ok');
      loadDetail(detail.id);
      loadList();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Tasks <span className="badge">{list.length}</span></h2>
        <div className="row">
          <label className="row gap-sm" style={{ fontSize: 12, color: 'var(--muted)' }}>
            <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} /> auto refresh
          </label>
          <button onClick={loadList}>Refresh</button>
        </div>
      </div>
      <div className="split">
        <div className="table-wrap" style={{ minWidth: 0 }}>
          <table>
            <thead>
              <tr><th>id / created</th><th>status</th><th>capability</th><th>model</th><th>cost</th></tr>
            </thead>
            <tbody>
              {list.map((t) => (
                <tr key={t.id} className={'clickable' + (selId === t.id ? ' selected' : '')} onClick={() => setSelId(t.id)}>
                  <td>
                    <div className="mono">{t.id}</div>
                    <div className="muted">{fmtTime(t.createdAt)}</div>
                  </td>
                  <td>{statusBadge(t.status)}</td>
                  <td>{t.capability || ''}</td>
                  <td>{(t.provider || '') + '/' + (t.model || '')}</td>
                  <td>{taskCost(t)}</td>
                </tr>
              ))}
              {list.length === 0 && (
                <tr><td colSpan={5} className="muted">no tasks yet</td></tr>
              )}
            </tbody>
          </table>
        </div>
        <div>
          {!detail ? (
            <div className="card muted">Select a task to see details{selId ? '…' : '.'}</div>
          ) : (
            <div className="card">
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <h3 style={{ margin: 0 }}>Task <span className="mono">{detail.id}</span></h3>
                <div className="row">
                  {statusBadge(detail.status)}
                  {detail.status === 'running' && (
                    <button className="sm danger" disabled={busy} onClick={() => act('cancel')}>cancel</button>
                  )}
                  {(detail.status === 'interrupted' || detail.status === 'failed') && (
                    <button className="sm" disabled={busy} onClick={() => act('resume')}>resume</button>
                  )}
                  <button className="sm" onClick={() => loadDetail(detail.id)}>refresh</button>
                </div>
              </div>
              {detail.error && <div className="card" style={{ borderColor: 'var(--err)', color: 'var(--err)', marginTop: 10 }}>{detail.error}</div>}
              <div className="kv" style={{ marginTop: 10 }}>
                <span className="k">capability</span><span className="v">{detail.capability || ''}</span>
                <span className="k">provider</span><span className="v">{detail.provider || ''}</span>
                <span className="k">protocol</span><span className="v">{detail.protocol || ''}</span>
                <span className="k">model</span><span className="v">{detail.model || ''}</span>
                <span className="k">stage</span><span className="v">{detail.stage || ''}</span>
                {detail.remoteTaskId && (<><span className="k">remote task</span><span className="v">{detail.remoteTaskId}</span></>)}
                <span className="k">created</span><span className="v">{fmtTime(detail.createdAt)}</span>
                {detail.finishedAt && (<><span className="k">finished</span><span className="v">{fmtTime(detail.finishedAt)}</span></>)}
                <span className="k">cost</span><span className="v">{taskCost(detail) || '—'} <Variance job={detail} /></span>
              </div>
              {detail.quote && (
                <details open>
                  <summary>quote</summary>
                  <JsonView value={detail.quote} />
                </details>
              )}
              {detail.billing && (
                <details>
                  <summary>billing</summary>
                  <JsonView value={detail.billing} />
                </details>
              )}
              {detail.result && (detail.result as any).text && (
                <>
                  <h3>Result text</h3>
                  <pre className="text">{(detail.result as any).text}</pre>
                </>
              )}
              {detail.assets && detail.assets.length > 0 && (
                <>
                  <h3>Assets</h3>
                  <div className="grid">
                    {detail.assets.map((id) => (
                      <AssetResultCard key={id} id={id} />
                    ))}
                  </div>
                </>
              )}
              <details>
                <summary>raw task JSON</summary>
                <JsonView value={detail} />
              </details>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
