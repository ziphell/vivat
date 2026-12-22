import { useCallback, useEffect, useState } from 'react';
import { api, fmtTime, get, type Asset } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { JsonView } from '../components/JsonView';
import { errorText, useToast } from '../components/Toast';

interface SessionInfo {
  id: string;
  updatedAt: string;
  entries: number;
  title?: string;
  model?: string;
}

interface AgentEntry {
  id: string;
  parentId?: string;
  at?: string;
  type: string;
  role?: string;
  content?: string;
  usage?: Record<string, any>;
  usageSource?: string;
  reasoning?: string;
  toolCalls?: { id: string; name: string; arguments?: Record<string, any> }[];
  toolCallId?: string;
  name?: string;
  isError?: boolean;
  durationMs?: number;
  model?: string;
}

interface AgentEvent {
  type: string;
  step?: number;
  text?: string;
  toolCalls?: { id?: string; name: string; arguments?: Record<string, any> }[];
  callId?: string;
  name?: string;
  arguments?: Record<string, any>;
  isError?: boolean;
  content?: string;
  durationMs?: number;
  message?: string;
  status?: string;
  format?: string;
  session?: string;
  steps?: number;
  toolCallsCount?: number;
  usage?: Record<string, any>;
  usageSource?: string;
}

interface RunResponse {
  ok: boolean;
  session: string;
  status: string;
  text: string;
  steps: number;
  toolCalls: number;
  reportStatus?: string;
  usage?: { inputTokens?: number; outputTokens?: number; estimated?: boolean };
  error?: string;
  events?: AgentEvent[];
}

interface PendingApproval {
  id: string;
  callId?: string;
  tool: string;
  action?: string;
  kind?: string;
  args?: Record<string, any>;
  summary?: string;
}

interface RunDetail {
  id: string;
  session: string;
  status: string; // running | waiting_approval | done | error | canceled
  events?: AgentEvent[];
  eventCount?: number;
  pendingApproval?: PendingApproval | null;
  result?: {
    status: string;
    text: string;
    steps: number;
    toolCalls: number;
    provider?: string;
    model?: string;
    usage?: RunResponse['usage'];
    reportStatus?: string;
  } | null;
  error?: string;
}

function entryBadge(e: AgentEntry) {
  if (e.type === 'interrupted') return <span className="badge warn">interrupted</span>;
  const cls = e.type === 'tool_result' ? (e.isError ? 'err' : '') : e.role === 'assistant' ? 'brand' : 'ok';
  const label = e.type === 'tool_result' ? `tool result · ${e.name || ''}` : e.role || e.type;
  return <span className={'badge ' + cls}>{label}</span>;
}

function extractAssets(content?: string): Asset[] {
  if (!content) return [];
  const text = content.trim();
  if (!text.startsWith('{') && !text.startsWith('[')) return [];
  try {
    const data = JSON.parse(text);
    const out: Asset[] = [];
    const push = (a: any) => {
      if (a && typeof a === 'object' && typeof a.id === 'string' && (a.mediaType || a.mime)) out.push(a as Asset);
    };
    if (Array.isArray(data.assets)) data.assets.forEach(push);
    if (data.asset) push(data.asset);
    if (data.job && Array.isArray(data.job.assets)) {
      /* job.assets are ids only; nothing to preview without metadata */
    }
    return out;
  } catch {
    return [];
  }
}

export function AgentPage() {
  const push = useToast();
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [sessionId, setSessionId] = useState('');
  const [entries, setEntries] = useState<AgentEntry[]>([]);
  const [prompt, setPrompt] = useState('');
  const [yes, setYes] = useState(false);
  const [maxSteps, setMaxSteps] = useState('30');
  const [maxCost, setMaxCost] = useState('');
  const [busy, setBusy] = useState(false);
  const [events, setEvents] = useState<AgentEvent[]>([]);
  const [final, setFinal] = useState<RunResponse | null>(null);
  const [err, setErr] = useState('');
  const [runId, setRunId] = useState('');
  const [runStatus, setRunStatus] = useState('');
  const [pendingApproval, setPendingApproval] = useState<PendingApproval | null>(null);
  const [approvalReason, setApprovalReason] = useState('');
  const [deciding, setDeciding] = useState(false);

  const loadSessions = useCallback(() => {
    get('/api/agent/sessions')
      .then((r) => setSessions(r.sessions || []))
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);

  const loadDetail = useCallback((id: string) => {
    if (!id) {
      setEntries([]);
      return;
    }
    get('/api/agent/sessions/' + encodeURIComponent(id))
      .then((r) => setEntries(r.activePath || r.entries || []))
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  useEffect(() => {
    if (sessionId) loadDetail(sessionId);
    else setEntries([]);
  }, [sessionId, loadDetail]);

  const selectSession = (id: string) => {
    setSessionId(id);
    setEvents([]);
    setFinal(null);
    setErr('');
  };

  const removeSession = async (s: SessionInfo) => {
    if (!confirm('Delete session ' + s.id + '? This cannot be undone.')) return;
    try {
      await api('/api/agent/sessions/' + encodeURIComponent(s.id), { method: 'DELETE' });
      push('deleted ' + s.id, 'ok');
      if (sessionId === s.id) selectSession('');
      loadSessions();
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const cloneSession = async (id: string) => {
    try {
      const r = await api('/api/agent/sessions/' + encodeURIComponent(id) + '/clone', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: '{}',
      });
      push('cloned to ' + r.id, 'ok');
      loadSessions();
      selectSession(r.id);
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const forkFromEntry = async (session: string, entryId: string) => {
    try {
      const r = await api('/api/agent/sessions/' + encodeURIComponent(session) + '/fork', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ entry: entryId }),
      });
      push('forked to ' + r.id, 'ok');
      loadSessions();
      selectSession(r.id);
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const run = async () => {
    const text = prompt.trim();
    if (!text) {
      push('enter a prompt first', 'err');
      return;
    }
    setBusy(true);
    setErr('');
    setEvents([]);
    setFinal(null);
    setPendingApproval(null);
    setApprovalReason('');
    try {
      const body: Record<string, any> = { prompt: text, yes, background: true };
      if (sessionId) body.session = sessionId;
      if (maxSteps.trim()) body.max_steps = Number(maxSteps);
      if (maxCost.trim()) body.max_cost = Number(maxCost);
      const r = await api('/api/agent/run', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      });
      setRunId(r.run);
      setRunStatus('running');
      if (r.session && r.session !== sessionId) setSessionId(r.session);
      setPrompt('');
      loadSessions();
    } catch (e) {
      setErr(errorText(e));
      push(errorText(e), 'err');
      setBusy(false);
    }
  };

  // Poll the background run until it finishes, showing events and approvals.
  useEffect(() => {
    if (!runId) return;
    let stopped = false;
    let timer: number | undefined;
    const tick = async () => {
      try {
        const d = (await get('/api/agent/runs/' + encodeURIComponent(runId))) as RunDetail;
        if (stopped) return;
        setEvents(d.events || []);
        setRunStatus(d.status);
        setPendingApproval(d.pendingApproval || null);
        if (d.status === 'done' || d.status === 'error' || d.status === 'canceled') {
          setBusy(false);
          setRunId('');
          setRunStatus('');
          setPendingApproval(null);
          if (d.result) {
            setFinal({
              ok: true,
              session: d.session,
              status: d.result.status,
              text: d.result.text,
              steps: d.result.steps,
              toolCalls: d.result.toolCalls,
              reportStatus: d.result.reportStatus,
              usage: d.result.usage,
            });
          }
          if (d.error) {
            setErr(d.error);
            push(d.error, 'err');
          } else if (d.status === 'canceled') {
            push('run canceled', 'err');
          } else if (d.result && d.result.status === 'ok') {
            push('run finished', 'ok');
          }
          loadSessions();
          loadDetail(d.session);
          return;
        }
        timer = window.setTimeout(tick, 600);
      } catch (e) {
        if (!stopped) {
          setErr(errorText(e));
          push(errorText(e), 'err');
          setBusy(false);
          setRunId('');
          setRunStatus('');
        }
      }
    };
    tick();
    return () => {
      stopped = true;
      if (timer) window.clearTimeout(timer);
    };
  }, [runId, loadSessions, loadDetail, push]);

  const decide = async (decision: 'approve' | 'always' | 'reject') => {
    if (!runId || !pendingApproval) return;
    setDeciding(true);
    try {
      const body: Record<string, any> = { decision };
      if (approvalReason.trim()) body.reason = approvalReason.trim();
      await api(
        '/api/agent/runs/' + encodeURIComponent(runId) + '/approvals/' + encodeURIComponent(pendingApproval.id) + '/decision',
        { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) },
      );
      setPendingApproval(null);
      setApprovalReason('');
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setDeciding(false);
    }
  };

  const cancelRun = async () => {
    if (!runId) return;
    try {
      await api('/api/agent/runs/' + encodeURIComponent(runId) + '/cancel', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: '{}',
      });
      push('cancel requested', 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Agent</h2>
        <div className="row">
          <button onClick={loadSessions}>Refresh sessions</button>
          <button className="primary" onClick={() => selectSession('')}>New session</button>
        </div>
      </div>
      <div className="split">
        {/* sessions sidebar */}
        <div className="list">
          {sessionId === '' && (
            <div className="list-item active">
              <span className="name">New session</span>
              <span className="meta">created when you send the first prompt</span>
            </div>
          )}
          {sessions.map((s) => (
            <div
              key={s.id}
              className={'list-item' + (sessionId === s.id ? ' active' : '')}
              style={{ cursor: 'pointer' }}
              onClick={() => selectSession(s.id)}
            >
              <div className="row" style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
                <span className="name">{s.title || s.id}</span>
                <span className="row gap-sm" onClick={(ev) => ev.stopPropagation()}>
                  <button className="sm ghost" title="clone session" onClick={() => cloneSession(s.id)}>⧉</button>
                  <button className="sm ghost" title="delete session" onClick={() => removeSession(s)}>✕</button>
                </span>
              </div>
              <span className="meta">
                {s.id} · {fmtTime(s.updatedAt)} · {s.entries} entries{s.model ? ' · ' + s.model : ''}
              </span>
            </div>
          ))}
          {sessions.length === 0 && <div className="muted">No sessions yet.</div>}
        </div>

        <div style={{ display: 'grid', gap: 12 }}>
          {/* composer */}
          <div className="card">
            <h3 style={{ marginTop: 0 }}>{sessionId ? 'Continue ' + sessionId : 'New session'}</h3>
            <label className="field">
              <span className="lab">Prompt</span>
              <textarea
                rows={3}
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                placeholder='e.g. "生成一段 8 秒竖版海边落日视频，配一行中文字幕，导出成片"'
              />
            </label>
            <div className="row top-align" style={{ marginTop: 8 }}>
              <label className="row gap-sm" style={{ marginTop: 18 }} title="Allow paid generation and write tool calls without confirmation">
                <input type="checkbox" checked={yes} onChange={(e) => setYes(e.target.checked)} /> auto-approve paid/write tools
              </label>
              <label className="field" style={{ maxWidth: 110 }}>
                <span className="lab">max_steps</span>
                <input type="number" value={maxSteps} onChange={(e) => setMaxSteps(e.target.value)} />
              </label>
              <label className="field" style={{ maxWidth: 130 }}>
                <span className="lab">max_cost (元)</span>
                <input type="number" value={maxCost} onChange={(e) => setMaxCost(e.target.value)} placeholder="no cap" />
              </label>
              <button className="primary" style={{ marginTop: 18 }} disabled={busy} onClick={run}>
                {runStatus === 'waiting_approval' ? 'waiting approval…' : busy ? 'running…' : 'Run'}
              </button>
              {busy && (
                <button className="sm danger" style={{ marginTop: 24 }} onClick={cancelRun}>cancel</button>
              )}
            </div>
            <p className="muted" style={{ marginTop: 6 }}>
              Same loop as <code>vivat agent</code>. Without auto-approve, paid/write tool calls pause the run for your approval below
              (approve once / always for this run / reject — a rejection is returned to the model).
            </p>
          </div>

          {pendingApproval && (
            <div className="card" style={{ borderColor: 'var(--warn)', background: '#fdf6e7' }}>
              <div className="row" style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
                <h3 style={{ margin: 0 }}>
                  Approval needed{' '}
                  <span className="badge warn">{pendingApproval.kind === 'spend' ? 'paid tool' : 'write tool'}</span>
                </h3>
                <span className="mono">
                  {pendingApproval.tool}
                  {pendingApproval.action ? ' · ' + pendingApproval.action : ''}
                </span>
              </div>
              {pendingApproval.summary && <p style={{ margin: '6px 0' }}>{pendingApproval.summary}</p>}
              <details open>
                <summary>arguments</summary>
                <pre className="json">{JSON.stringify(pendingApproval.args || {}, null, 2)}</pre>
              </details>
              <label className="field" style={{ marginTop: 8 }}>
                <span className="lab">reason (optional, recorded in the trace)</span>
                <input
                  value={approvalReason}
                  onChange={(e) => setApprovalReason(e.target.value)}
                  placeholder="e.g. yes, this is the shot I want"
                />
              </label>
              <div className="row" style={{ marginTop: 8 }}>
                <button className="primary" disabled={deciding} onClick={() => decide('approve')}>
                  Approve once
                </button>
                <button disabled={deciding} onClick={() => decide('always')}>
                  Always allow (this run)
                </button>
                <button className="danger" disabled={deciding} onClick={() => decide('reject')}>
                  Reject
                </button>
              </div>
              <p className="muted" style={{ marginTop: 6 }}>
                Approving runs the tool call and continues the run; rejecting returns “approval denied” to the model so it can adapt.
                “Always” auto-approves the remaining paid/write calls in this run.
              </p>
            </div>
          )}

          {err && <div className="card" style={{ color: 'var(--err)' }}>{err}</div>}

          {/* this run's events */}
          {(events.length > 0 || final) && (
            <div className="card">
              <h3 style={{ marginTop: 0 }}>
                Run{' '}
                {final ? (
                  <span className={'badge ' + (final.status === 'ok' ? 'ok' : 'warn')}>{final.status}</span>
                ) : runStatus ? (
                  <span className={'badge ' + (runStatus === 'waiting_approval' ? 'warn' : '')}>{runStatus.replace('_', ' ')}</span>
                ) : null}
              </h3>
              {final?.text && <pre className="text">{final.text}</pre>}
              {final && (
                <div className="muted" style={{ marginTop: 4 }}>
                  {final.steps} steps · {final.toolCalls} tool calls
                  {final.usage ? ` · tokens ${final.usage.inputTokens ?? 0} in / ${final.usage.outputTokens ?? 0} out${final.usage.estimated ? ' (estimated)' : ''}` : ''}
                  {final.reportStatus && final.reportStatus !== 'ok' ? ` · report: ${final.reportStatus}` : ''}
                  {final.session ? ' · session ' + final.session : ''}
                </div>
              )}
              <div style={{ display: 'grid', gap: 6, marginTop: 10 }}>
                {events.map((ev, i) => {
                  if (ev.type === 'tool_call') {
                    return (
                      <div key={i} className="mono" style={{ fontSize: 12 }}>
                        → <b>{ev.name}</b> {ev.arguments ? JSON.stringify(ev.arguments) : ''}
                      </div>
                    );
                  }
                  if (ev.type === 'tool_result') {
                    return (
                      <details key={i}>
                        <summary>
                          ← <b>{ev.name}</b> {ev.isError ? 'error' : 'ok'} {ev.durationMs != null ? ev.durationMs + 'ms' : ''}{' '}
                          {(ev.content || '').slice(0, 80)}
                        </summary>
                        <pre className="json">{ev.content || ''}</pre>
                        {extractAssets(ev.content).length > 0 && (
                          <div className="grid" style={{ marginTop: 6 }}>
                            {extractAssets(ev.content).map((a) => (
                              <MediaPreview key={a.id} asset={a} />
                            ))}
                          </div>
                        )}
                      </details>
                    );
                  }
                  if (ev.type === 'usage' && (ev as any).usage) {
                    const u = (ev as any).usage;
                    return (
                      <div key={i} className="muted mono" style={{ fontSize: 11 }}>
                        usage step {ev.step}: {JSON.stringify(u)} {ev.usageSource ? '(' + ev.usageSource + ')' : ''}
                      </div>
                    );
                  }
                  if (ev.type === 'approval_resolved') {
                    return (
                      <div key={i} className="mono" style={{ fontSize: 12 }}>
                        ✔ <b>{ev.name}</b> {ev.message}
                      </div>
                    );
                  }
                  if (ev.type === 'approval_request') {
                    return (
                      <div key={i} className="badge warn">
                        approval requested: {ev.message || ev.name}
                      </div>
                    );
                  }
                  if (ev.type === 'error') {
                    return (
                      <div key={i} style={{ color: 'var(--err)' }}>
                        error: {ev.message}
                      </div>
                    );
                  }
                  return null;
                })}
              </div>
              <details>
                <summary>raw events</summary>
                <JsonView value={events} />
              </details>
            </div>
          )}

          {/* session transcript */}
          <div className="card">
            <h3 style={{ marginTop: 0 }}>
              Transcript {sessionId && <span className="mono" style={{ fontWeight: 400 }}>{sessionId}</span>}
            </h3>
            {entries.length === 0 ? (
              <div className="muted">No entries yet{sessionId ? '' : ' — new session starts on your first prompt.'}</div>
            ) : (
              <div style={{ display: 'grid', gap: 8 }}>
                {entries.map((e) => (
                  <div key={e.id} className="card" style={{ background: 'var(--surface)' }}>
                    <div className="row" style={{ justifyContent: 'space-between' }}>
                      <span className="row gap-sm">
                        {entryBadge(e)} <span className="mono muted">{e.id}</span>
                      </span>
                      <span className="row gap-sm">
                        <span className="muted">{fmtTime(e.at)}</span>
                        {sessionId && e.type !== 'interrupted' && (
                          <button
                            className="sm ghost"
                            title="fork a new session from this entry"
                            onClick={() => forkFromEntry(sessionId, e.id)}
                          >
                            fork
                          </button>
                        )}
                      </span>
                    </div>
                    {e.toolCalls && e.toolCalls.length > 0 && (
                      <div className="chips" style={{ marginTop: 6 }}>
                        {e.toolCalls.map((c) => (
                          <span key={c.id} className="badge">
                            {c.name} {JSON.stringify(c.arguments || {})}
                          </span>
                        ))}
                      </div>
                    )}
                    {e.content && (
                      <pre className="text" style={{ marginTop: 6, background: 'var(--paper)' }}>
                        {e.content}
                      </pre>
                    )}
                    {e.type === 'tool_result' && e.isError && (
                      <span className="badge err" style={{ marginTop: 4 }}>error · {e.durationMs}ms</span>
                    )}
                    {e.type === 'tool_result' && extractAssets(e.content).length > 0 && (
                      <div className="grid" style={{ marginTop: 6 }}>
                        {extractAssets(e.content).map((a) => (
                          <MediaPreview key={a.id} asset={a} />
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
