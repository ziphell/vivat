import { useCallback, useEffect, useRef, useState } from 'react';
import { api, fmtTime, get, type Asset } from '../api';
import { errorText, useToast } from '../components/Toast';
import { useI18n } from '../ui/i18n';
import { MediaPreview } from '../components/MediaCard';
import type { PlayheadStore } from './preview/playhead.tsx';
import type { NleSelection } from './selection.ts';
import type { ProjectContext } from '../project/types.ts';

interface SessionInfo {
  id: string;
  updatedAt: string;
  entries: number;
  title?: string;
  model?: string;
}

interface AgentDef {
  id: string;
  name?: string;
  description?: string;
  source?: string;
  error?: string;
}

interface AgentEntry {
  id: string;
  at?: string;
  type: string;
  role?: string;
  content?: string;
  reasoning?: string;
  toolCalls?: { id: string; name: string; arguments?: Record<string, any> }[];
  name?: string;
  isError?: boolean;
  durationMs?: number;
}

interface AgentEvent {
  type: string;
  step?: number;
  text?: string;
  toolCalls?: { id?: string; name: string; arguments?: Record<string, any> }[];
  name?: string;
  arguments?: Record<string, any>;
  isError?: boolean;
  content?: string;
  message?: string;
  status?: string;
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
  status: string;
  events?: AgentEvent[];
  pendingApproval?: PendingApproval | null;
  result?: {
    status: string;
    text: string;
    steps: number;
    toolCalls: number;
    provider?: string;
    model?: string;
    usage?: Record<string, any>;
    reportStatus?: string;
  } | null;
  error?: string;
}

export interface AgentSidebarProps {
  timelinePath: string;
  revision: number;
  selection: NleSelection | null;
  playheadStore: PlayheadStore;
  timelineId?: string;
  timelineTitle?: string;
  projectContext?: ProjectContext | null;
  onTimelineChanged: () => void;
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
    return out;
  } catch {
    return [];
  }
}

function describeSelection(selection: NleSelection | null, t: (key: string, vars?: Record<string, string | number>) => string): string {
  if (!selection) return t('当前没有选中对象');
  if (selection.kind === 'clip') return t('clip {id}（轨道 {track}）', { id: selection.id, track: selection.trackId });
  if (selection.kind === 'overlay') return t('overlay {id}（轨道 {track}）', { id: selection.id, track: selection.trackId });
  return t('轨道 {id}', { id: selection.id });
}

export function AgentSidebar({
  timelinePath,
  revision,
  selection,
  playheadStore,
  timelineId,
  timelineTitle,
  projectContext,
  onTimelineChanged,
}: AgentSidebarProps) {
  const push = useToast();
  const { t } = useI18n();
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [sessionId, setSessionId] = useState('');
  const [entries, setEntries] = useState<AgentEntry[]>([]);
  const [prompt, setPrompt] = useState('');
  const [yes, setYes] = useState(false);
  const [agentDefs, setAgentDefs] = useState<AgentDef[]>([]);
  const [agentId, setAgentId] = useState<string>(() => {
    try {
      return localStorage.getItem('vivat.nle.agent') || 'editor';
    } catch {
      return 'editor';
    }
  });
  const [busy, setBusy] = useState(false);
  const [events, setEvents] = useState<AgentEvent[]>([]);
  const [result, setResult] = useState<RunDetail['result']>(null);
  const [err, setErr] = useState('');
  const [runId, setRunId] = useState('');
  const [runStatus, setRunStatus] = useState('');
  const [pendingApproval, setPendingApproval] = useState<PendingApproval | null>(null);
  const [approvalReason, setApprovalReason] = useState('');
  const [deciding, setDeciding] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const contextRef = useRef({ path: timelinePath, revision, selection, playheadStore, timelineId, timelineTitle, projectContext });
  contextRef.current = { path: timelinePath, revision, selection, playheadStore, timelineId, timelineTitle, projectContext };
  const eventCursorRef = useRef(0);

  const loadSessions = useCallback(() => {
    get('/api/agent/sessions')
      .then((r) => setSessions(r.sessions || []))
      .catch(() => {});
  }, []);

  const loadDetail = useCallback((id: string) => {
    if (!id) {
      setEntries([]);
      return;
    }
    get('/api/agent/sessions/' + encodeURIComponent(id))
      .then((r) => setEntries(r.activePath || r.entries || []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    loadSessions();
  }, [loadSessions]);

  useEffect(() => {
    get('/api/agent/agents')
      .then((r) => setAgentDefs(r.agents || []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    loadDetail(sessionId);
  }, [sessionId, loadDetail]);

  const selectSession = (id: string) => {
    setSessionId(id);
    setEvents([]);
    setResult(null);
    setErr('');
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
    setResult(null);
    setPendingApproval(null);
    setApprovalReason('');
    eventCursorRef.current = 0;
    const ctx = contextRef.current;
    try {
      const timelineContext: Record<string, any> = {
        path: ctx.path,
        revision: ctx.revision,
        playhead: ctx.playheadStore.get(),
        ...(ctx.selection ? { selection: ctx.selection } : {}),
      };
      if (ctx.projectContext) {
        timelineContext.vivat_project = {
          root: ctx.projectContext.root,
          name: ctx.projectContext.name,
          manifest: ctx.projectContext.manifest,
          default_timeline: ctx.projectContext.defaultTimeline,
        };
        const activeId = ctx.timelineId || ctx.projectContext.defaultTimeline || ctx.projectContext.timelines[0]?.id || '';
        const activeTitle = ctx.timelineTitle
          || ctx.projectContext.timelines.find((item) => item.id === activeId)?.title
          || '';
        timelineContext.vivat_timeline = {
          id: activeId,
          title: activeTitle,
          path: ctx.path,
          revision: ctx.revision,
        };
        timelineContext.vivat_timelines = ctx.projectContext.timelines;
      }
      const body: Record<string, any> = {
        prompt: text,
        yes,
        background: true,
        timeline_context: timelineContext,
      };
      if (sessionId) body.session = sessionId;
      if (agentId) body.agent = agentId;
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
      const message = errorText(e);
      setErr(message);
      push(message, 'err');
      setBusy(false);
    }
  };

  useEffect(() => {
    if (!runId) return;
    let stopped = false;
    let timer: number | undefined;
    const tick = async () => {
      try {
        const detail = (await get('/api/agent/runs/' + encodeURIComponent(runId))) as RunDetail;
        if (stopped) return;
        const nextEvents = detail.events || [];
        setEvents(nextEvents);
        setRunStatus(detail.status);
        setPendingApproval(detail.pendingApproval || null);
        // A successful timeline tool write means the Go file changed: refresh the NLE
        // immediately instead of waiting for the 2.5s revision poll. Only inspect
        // events we have not processed yet — the endpoint returns the event list.
        const cursor = Math.min(eventCursorRef.current, nextEvents.length);
        const freshEvents = nextEvents.slice(cursor);
        eventCursorRef.current = nextEvents.length;
        for (const event of freshEvents) {
          if (event.type === 'tool_result' && event.name === 'vivat_timeline' && !event.isError) {
            onTimelineChanged();
            break;
          }
        }
        if (detail.status === 'done' || detail.status === 'error' || detail.status === 'canceled') {
          setBusy(false);
          setRunId('');
          setRunStatus('');
          setPendingApproval(null);
          if (detail.result) setResult(detail.result);
          else setResult(null);
          if (detail.error) {
            setErr(detail.error);
            push(detail.error, 'err');
          }
          if (detail.status === 'done') onTimelineChanged();
          loadSessions();
          loadDetail(detail.session);
          return;
        }
        timer = window.setTimeout(tick, 600);
      } catch (e) {
        if (!stopped) {
          const message = errorText(e);
          setErr(message);
          push(message, 'err');
          setBusy(false);
          setRunId('');
          setRunStatus('');
        }
      }
    };
    void tick();
    return () => {
      stopped = true;
      if (timer) window.clearTimeout(timer);
    };
  }, [runId, loadSessions, loadDetail, onTimelineChanged, push]);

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
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const askAboutSelection = () => {
    if (!selection) {
      push(t('先在时间线或预览里选择一个对象'), 'err');
      return;
    }
    setPrompt(t('请根据当前选中的{sel}修改：', { sel: describeSelection(selection, t) }));
  };

  if (collapsed) {
    return (
      <div className="nle-agent-collapsed">
        <button type="button" className="sm" onClick={() => setCollapsed(false)}>
          ▸ Agent
          {busy ? ' · running' : ''}
        </button>
      </div>
    );
  }

  const selectedLabel = describeSelection(selection, t);

  return (
    <div className="nle-agent">
      <div className="nle-agent-head">
        <div className="row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
          <strong>Agent</strong>
          <div className="row gap-sm">
            <button type="button" className="sm ghost" onClick={loadSessions}>↻</button>
            <button type="button" className="sm ghost" onClick={() => selectSession('')}>+ New</button>
            <button type="button" className="sm ghost" onClick={() => setCollapsed(true)}>✕</button>
          </div>
        </div>
        <div className="nle-agent-session-row">
          <select
            value={sessionId}
            onChange={(e) => selectSession(e.target.value)}
            title="Agent session"
          >
            <option value="">New session</option>
            {sessions.map((s) => (
              <option key={s.id} value={s.id}>
                {s.title || s.id} · {fmtTime(s.updatedAt)} · {s.entries}
              </option>
            ))}
          </select>
        </div>
        <div className="nle-agent-context muted">
          {projectContext ? `${projectContext.name} · ` : ''}{t('时间线 {title} rev {rev} · {sel}', { title: timelineTitle || timelineId || '', rev: revision, sel: selectedLabel })}
        </div>
      </div>

      <div className="nle-agent-log">
        {entries.slice(-4).map((entry) => (
          <div key={entry.id} className={`nle-agent-entry ${entry.type}`}>
            <span className="badge">{entry.type === 'tool_result' ? entry.name || 'tool' : entry.role || entry.type}</span>
            {entry.content && (
              <div className="nle-agent-text">
                {entry.content.length > 1800 ? entry.content.slice(0, 1800) + '…' : entry.content}
              </div>
            )}
            {extractAssets(entry.content).map((asset) => (
              <MediaPreview key={asset.id} asset={asset} />
            ))}
          </div>
        ))}
        {events.map((event, index) => (
          <div key={`${event.type}-${index}`} className={`nle-agent-event ${event.type}`}>
            {event.type === 'tool_call' && (
              <span className="badge">tool · {event.name}</span>
            )}
            {event.type === 'tool_result' && (
              <span className={`badge ${event.isError ? 'err' : ''}`}>
                {event.isError ? 'tool error' : 'tool ok'} · {event.name}
              </span>
            )}
            {event.type === 'approval_resolved' && (
              <span className="badge ok">✔ {event.message || 'approved'}</span>
            )}
            {event.type === 'usage' && (
              <span className="muted">usage in {event.message || ''}</span>
            )}
            {event.type === 'error' && <span className="badge err">{event.message}</span>}
            {event.type === 'text' && event.text && (
              <div className="nle-agent-text">{event.text}</div>
            )}
            {event.type === 'tool_call' && event.arguments && Object.keys(event.arguments).length > 0 && (
              <details>
                <summary>args</summary>
                <pre className="json">{JSON.stringify(event.arguments, null, 2)}</pre>
              </details>
            )}
          </div>
        ))}
        {result && (
          <div className="nle-agent-result">
            <div className="row gap-sm">
              <span className="badge ok">{result.status}</span>
              <span className="muted">
                {result.steps} steps · {result.toolCalls} tools
                {result.usage ? ` · ${result.usage.inputTokens ?? 0}/${result.usage.outputTokens ?? 0} tokens` : ''}
              </span>
            </div>
            {result.text && <div className="nle-agent-text">{result.text}</div>}
          </div>
        )}
        {err && <div className="nle-agent-error">{err}</div>}
      </div>

      {pendingApproval && (
        <div className="nle-approval">
          <div className="row" style={{ justifyContent: 'space-between' }}>
            <strong>Approval needed</strong>
            <span className="badge warn">{pendingApproval.kind === 'spend' ? 'paid tool' : 'write tool'}</span>
          </div>
          <div className="mono">
            {pendingApproval.tool}
            {pendingApproval.action ? ' · ' + pendingApproval.action : ''}
          </div>
          {pendingApproval.summary && <div>{pendingApproval.summary}</div>}
          <details open>
            <summary>arguments</summary>
            <pre className="json">{JSON.stringify(pendingApproval.args || {}, null, 2)}</pre>
          </details>
          <input
            value={approvalReason}
            onChange={(e) => setApprovalReason(e.target.value)}
            placeholder="reason (optional)"
          />
          <div className="row gap-sm">
            <button type="button" className="primary sm" disabled={deciding} onClick={() => decide('approve')}>
              Approve once
            </button>
            <button type="button" className="sm" disabled={deciding} onClick={() => decide('always')}>
              Always
            </button>
            <button type="button" className="danger sm" disabled={deciding} onClick={() => decide('reject')}>
              Reject
            </button>
          </div>
        </div>
      )}

      <div className="nle-agent-composer">
        <div className="nle-agent-quick">
          <button type="button" className="sm" onClick={askAboutSelection}>{t('修改选中内容')}</button>
          <button
            type="button"
            className="sm"
            onClick={() => setPrompt(t('请检查当前时间线（{path}）并告诉我有什么问题/建议：', { path: timelinePath }))}
          >
            {t('检查时间线')}
          </button>
        </div>
        <textarea
          rows={3}
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          placeholder={t('让 Agent 修改当前时间线，例如：把选中的片段裁到 3 秒，并加一行字幕')}
          onKeyDown={(e) => {
            if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') void run();
          }}
        />
        <div className="nle-agent-controls">
          <select
            className="nle-agent-select"
            value={agentId}
            title={t('选择 Agent 定义')}
            aria-label={t('Agent 定义')}
            onChange={(e) => {
              const v = e.target.value;
              setAgentId(v);
              try {
                if (v) localStorage.setItem('vivat.nle.agent', v);
                else localStorage.removeItem('vivat.nle.agent');
              } catch {
                /* ignore */
              }
            }}
          >
            <option value="">{t('跟随会话 / 默认')}</option>
            {agentDefs.filter((a) => !a.error).map((a) => (
              <option key={a.id} value={a.id} title={a.description}>
                {a.name || a.id}
              </option>
            ))}
          </select>
          <label className="nle-check" title="Allow paid generation and write tool calls without confirmation">
            <input type="checkbox" checked={yes} onChange={(e) => setYes(e.target.checked)} />
            <span>auto-approve</span>
          </label>
          <span className="nle-tl-hint muted">
            {runStatus === 'waiting_approval' ? t('等待批准…') : busy ? t('运行中…') : t('Ctrl+Enter 发送')}
          </span>
          <span className="spacer" />
          {busy && <button type="button" className="sm danger" onClick={cancelRun}>Cancel</button>}
          <button type="button" className="primary sm" disabled={busy} onClick={run}>
            {busy ? 'Running…' : 'Run'}
          </button>
        </div>
      </div>
    </div>
  );
}
