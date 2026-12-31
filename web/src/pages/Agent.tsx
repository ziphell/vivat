import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react';
import { api, assetURL, get, type Asset } from '../api';
import { errorText, useToast } from '../components/Toast';
import { relTime, approxTokens } from '../ui/format';
import { Icon } from '../ui/icons';
import { useI18n } from '../ui/i18n';
import { Markdown } from '../ui/markdown';

const THINK_TOOL = '#thinking';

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
  reasoning?: string;
  toolCalls?: { id?: string; name: string; arguments?: Record<string, any> }[];
  callId?: string;
  name?: string;
  arguments?: Record<string, any>;
  isError?: boolean;
  content?: string;
  durationMs?: number;
  message?: string;
  status?: string;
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

type Block =
  | { kind: 'user'; entry: AgentEntry }
  | { kind: 'prose'; entry: AgentEntry }
  | { kind: 'activity'; key: string; entries: AgentEntry[] }
  | { kind: 'note'; entry: AgentEntry };

function buildBlocks(entries: AgentEntry[]): Block[] {
  const blocks: Block[] = [];
  let act: AgentEntry[] | null = null;
  const flush = () => {
    if (act && act.length) blocks.push({ kind: 'activity', key: 'act-' + (act[0]?.id || blocks.length), entries: act });
    act = null;
  };
  for (const e of entries) {
    if (e.type === 'message' && e.role === 'user') {
      flush();
      blocks.push({ kind: 'user', entry: e });
      continue;
    }
    if (e.type === 'message' && e.role === 'assistant') {
      const hasTools = (e.toolCalls?.length ?? 0) > 0;
      if (hasTools || !(e.content || '').trim()) {
        if (hasTools || e.reasoning) (act ??= []).push(e);
        continue;
      }
      flush();
      blocks.push({ kind: 'prose', entry: e });
      continue;
    }
    if (e.type === 'tool_result') {
      (act ??= []).push(e);
      continue;
    }
    if (e.type === 'interrupted') {
      flush();
      blocks.push({ kind: 'note', entry: e });
    }
  }
  flush();
  return blocks;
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
    if (Array.isArray(data.items)) data.items.forEach(push);
    return out;
  } catch {
    return [];
  }
}

function fmtMs(ms?: number): string {
  if (ms == null) return '';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(ms < 10000 ? 1 : 0)}s`;
}

interface ActRow {
  key: string;
  tool: string;
  args?: Record<string, any>;
  flag?: string;
  done?: boolean;
  err?: boolean;
  result?: string;
  assets?: Asset[];
  reasoning?: string;
  narration?: string;
  thinking?: boolean;
}

function entryRows(entries: AgentEntry[]): { rows: ActRow[]; notes: string[] } {
  const rows: ActRow[] = [];
  const notes: string[] = [];
  for (const e of entries) {
    if (e.type === 'message' && e.role === 'assistant') {
      const calls = e.toolCalls || [];
      if (calls.length) {
        calls.forEach((call, i) => {
          rows.push({
            key: call.id || `${e.id}-${i}`,
            tool: call.name,
            args: call.arguments,
            reasoning: i === 0 ? e.reasoning : undefined,
            narration: i === 0 ? e.content || undefined : undefined,
          });
        });
      } else if (e.reasoning) {
        rows.push({ key: e.id, tool: THINK_TOOL, reasoning: e.reasoning, thinking: true, done: true });
      }
    } else if (e.type === 'tool_result') {
      const target =
        [...rows].reverse().find((r) => !r.done && r.tool !== THINK_TOOL && ((e.toolCallId && r.key === e.toolCallId) || (!e.toolCallId && r.tool === e.name))) ||
        [...rows].reverse().find((r) => !r.done && r.tool !== THINK_TOOL);
      if (target) {
        target.done = true;
        target.result = e.content || '';
        target.err = !!e.isError;
        target.flag = fmtMs(e.durationMs);
        target.assets = extractAssets(e.content);
      }
    } else if (e.type === 'interrupted') {
      notes.push(e.content || '');
    }
  }
  return { rows, notes };
}

function liveRows(events: AgentEvent[]): { rows: ActRow[]; notes: string[] } {
  const rows: ActRow[] = [];
  const notes: string[] = [];
  let pendingReasoning = '';
  let pendingText = '';
  for (const ev of events) {
    if (ev.type === 'assistant') {
      if (ev.reasoning) pendingReasoning += (pendingReasoning ? '\n' : '') + ev.reasoning;
      if (ev.text) pendingText += (pendingText ? '\n' : '') + ev.text;
    } else if (ev.type === 'tool_call') {
      rows.push({
        key: ev.callId || `${ev.name}-${rows.length}`,
        tool: ev.name || 'tool',
        args: ev.arguments,
        reasoning: pendingReasoning || undefined,
        narration: pendingText || undefined,
      });
      pendingReasoning = '';
      pendingText = '';
    } else if (ev.type === 'tool_result') {
      const target =
        [...rows].reverse().find((r) => !r.done && ev.callId && r.key === ev.callId) ||
        [...rows].reverse().find((r) => !r.done);
      if (target) {
        target.done = true;
        target.result = ev.content || '';
        target.err = !!ev.isError;
        target.flag = fmtMs(ev.durationMs);
        target.assets = extractAssets(ev.content);
      }
    } else if (ev.type === 'error' || ev.type === 'retry') {
      if (ev.message) notes.push(ev.message);
    }
  }
  if (!rows.length && (pendingReasoning || pendingText)) {
    return { rows, notes: [...notes, ...(pendingText ? [pendingText] : [])] };
  }
  return { rows, notes };
}

function argsPreview(args?: Record<string, any>): string {
  if (!args) return '';
  const parts: string[] = [];
  for (const [k, v] of Object.entries(args)) {
    let s = typeof v === 'string' ? v : JSON.stringify(v);
    if (s && s.length > 46) s = s.slice(0, 46) + '…';
    parts.push(`${k}: ${s}`);
    if (parts.join(', ').length > 90) break;
  }
  return parts.join(', ');
}

function ActivityBlock({
  rows,
  notes,
  live,
  open,
  onToggle,
}: {
  rows: ActRow[];
  notes: string[];
  live?: boolean;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useI18n();
  const tools = rows.filter((r) => !r.thinking);
  const failed = rows.some((r) => r.err) || notes.length > 0;
  const totalMs = rows.reduce((sum, r) => {
    const m = /^([\d.]+)(ms|s)$/.exec(r.flag || '');
    if (!m) return sum;
    return sum + (m[2] === 'ms' ? Number(m[1]) : Number(m[1]) * 1000);
  }, 0);
  const summary = live
    ? tools.length
      ? t('正在工作 · {n} 个工具', { n: tools.length })
      : t('正在工作')
    : `${tools.length ? t('活动 · {n} 个工具', { n: tools.length }) : t('活动')}${totalMs >= 1000 ? ` · ${(totalMs / 1000).toFixed(totalMs < 10000 ? 1 : 0)}s` : ''}${failed ? t(' · 有错误') : ''}`;
  return (
    <details
      className="activity"
      open={open}
      onToggle={(e) => {
        const next = (e.currentTarget as HTMLDetailsElement).open;
        if (next !== open) onToggle();
      }}
    >
      <summary>
        <span className={`act-summary-dot${live ? ' running' : failed ? ' err' : ''}`} />
        <span>{summary}</span>
      </summary>
      <div className="activity-body">
        {rows.map((r) => (
          <div className="act-step" key={r.key}>
            <div className="act-line">
              <span className="act-tool">{r.thinking ? t('思考') : r.tool}</span>
              <span className="act-args">{argsPreview(r.args)}</span>
              {r.err ? (
                <span className="act-flag err">{t('失败')}</span>
              ) : !r.done && !live && !r.thinking ? (
                <span className="act-flag">{t('未完成')}</span>
              ) : r.flag ? (
                <span className="act-flag">{r.flag}</span>
              ) : null}
            </div>
            {r.narration && <div className="act-reason" style={{ fontStyle: 'normal' }}>{r.narration}</div>}
            {r.reasoning && <div className="act-reason">{r.reasoning}</div>}
            {r.result && (
              <pre className="act-out">{r.result.length > 600 ? r.result.slice(0, 600) + '\n…' : r.result}</pre>
            )}
            {r.assets && r.assets.length > 0 && (
              <div className="act-assets">
                {r.assets.map((a) => (
                  <a key={a.id} href={assetURL(a.id)} target="_blank" rel="noreferrer" title={a.id}>
                    {a.mediaType === 'image' ? (
                      <img src={assetURL(a.id)} alt={a.id} />
                    ) : (
                      <span className="act-asset-tag">{a.mediaType || a.mime || 'file'}</span>
                    )}
                  </a>
                ))}
              </div>
            )}
          </div>
        ))}
        {notes.map((n, i) => (
          <div className="act-note" key={i}>{n}</div>
        ))}
      </div>
    </details>
  );
}

const SUGGESTIONS = [
  '生成一张 1024x1024 的极简海报：雾中的山',
  '看看我现在配置了哪些模型和供应商',
  '把作品库里最新的一张图做成 9:16 竖版视频',
];

export function AgentPage() {
  const push = useToast();
  const { t } = useI18n();
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [sessionId, setSessionId] = useState('');
  const [entries, setEntries] = useState<AgentEntry[]>([]);
  const [prompt, setPrompt] = useState('');
  const [attachments, setAttachments] = useState<{ id: string; filename?: string; mime_type?: string }[]>([]);
  const [attUploading, setAttUploading] = useState(false);
  const [yes, setYes] = useState(false);
  const [agentDefs, setAgentDefs] = useState<AgentDef[]>([]);
  const [agentId, setAgentId] = useState<string>(() => {
    try {
      return localStorage.getItem('vivat.agent') || '';
    } catch {
      return '';
    }
  });
  const [maxSteps, setMaxSteps] = useState('30');
  const [maxCost, setMaxCost] = useState('');
  const [optsOpen, setOptsOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [events, setEvents] = useState<AgentEvent[]>([]);
  const [final, setFinal] = useState<RunResponse | null>(null);
  const [err, setErr] = useState('');
  const [runId, setRunId] = useState('');
  const [runStatus, setRunStatus] = useState('');
  const [pendingApproval, setPendingApproval] = useState<PendingApproval | null>(null);
  const [approvalReason, setApprovalReason] = useState('');
  const [deciding, setDeciding] = useState(false);
  const [openActs, setOpenActs] = useState<Set<string>>(new Set());

  const sessionIdRef = useRef(sessionId);
  sessionIdRef.current = sessionId;
  const taRef = useRef<HTMLTextAreaElement>(null);
  const threadEndRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = taRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = Math.min(200, Math.max(44, el.scrollHeight)) + 'px';
  }, [prompt]);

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
      .catch((e) => push(errorText(e), 'err'));
  }, [push]);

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

  useEffect(() => {
    threadEndRef.current?.scrollIntoView({ block: 'end' });
  }, [entries, events, final]);

  const selectSession = (id: string) => {
    setSessionId(id);
    setEvents([]);
    setFinal(null);
    setErr('');
    setPendingApproval(null);
  };

  const newChat = () => selectSession('');

  const removeSession = async (s: SessionInfo, ev: MouseEvent) => {
    ev.stopPropagation();
    if (!confirm(t('删除这段对话？此操作不可撤销。'))) return;
    try {
      await api('/api/agent/sessions/' + encodeURIComponent(s.id), { method: 'DELETE' });
      push(t('已删除对话'), 'ok');
      if (sessionId === s.id) newChat();
      loadSessions();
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
      push(t('已从此处开启新分支'), 'ok');
      loadSessions();
      selectSession(r.id);
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const run = async () => {
    const text = prompt.trim();
    if (!text || busy) return;
    setBusy(true);
    setErr('');
    setEvents([]);
    setFinal(null);
    setPendingApproval(null);
    setApprovalReason('');
    setPrompt('');
    try {
      const body: Record<string, any> = { prompt: text, yes, background: true };
      if (attachments.length) body.attachments = attachments.map((a) => 'asset:' + a.id);
      if (sessionId) body.session = sessionId;
      if (agentId) body.agent = agentId;
      if (maxSteps.trim()) body.max_steps = Number(maxSteps);
      if (maxCost.trim()) body.max_cost = Number(maxCost);
      const r = await api('/api/agent/run', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      });
      setRunId(r.run);
      setRunStatus('running');
      setAttachments([]);
      if (r.session && r.session !== sessionIdRef.current) {
        setSessionId(r.session);
        loadSessions();
      }
    } catch (e) {
      setErr(errorText(e));
      setBusy(false);
    }
  };

  // Poll the background run until it finishes, showing live activity and approvals.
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
          setEvents([]);
          if (d.result) {
            setFinal({
              ok: true,
              session: d.session,
              status: d.result.status,
              text: '',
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
            push(t('已停止'), '');
          }
          loadSessions();
          if (d.session === sessionIdRef.current) loadDetail(d.session);
          return;
        }
        timer = window.setTimeout(tick, 600);
      } catch (e) {
        if (!stopped) {
          setErr(errorText(e));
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
      push(t('正在停止…'), '');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const blocks = useMemo(() => buildBlocks(entries), [entries]);
  const live = useMemo(() => liveRows(events), [events]);
  const current = sessions.find((s) => s.id === sessionId);
  const hasLive = !!runId && (live.rows.length > 0 || events.length > 0);
  const hasContent = blocks.length > 0 || hasLive;

  const toggleAct = (key: string) => {
    setOpenActs((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const onComposerKey = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      void run();
    }
  };

  const usageLine = final
    ? [
        t('{n} 步', { n: final.steps }),
        final.toolCalls ? t('{n} 个工具', { n: final.toolCalls }) : '',
        final.usage
          ? t('{in} 输入 · {out} 输出', { in: approxTokens(final.usage.inputTokens), out: approxTokens(final.usage.outputTokens) })
          : '',
        final.reportStatus && final.reportStatus !== 'ok' ? `report: ${final.reportStatus}` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    : '';

  let thread: ReactNode = null;
  if (!hasContent) {
    thread = (
      <div className="agent-empty">
        <h2>{t('有什么想做的？')}</h2>
        <p>{t('把目标告诉 vivat，它会自己挑选工具、生成作品、必要时先征求你的同意。')}</p>
        <div className="sample-prompts">
          {SUGGESTIONS.map((s) => (
            <button key={s} type="button" onClick={() => setPrompt(s)}>
              {t(s)}
            </button>
          ))}
        </div>
      </div>
    );
  } else {
    thread = (
      <div className="agent-thread">
        {blocks.map((b) => {
          if (b.kind === 'user') {
            return (
              <div className="chat-user-wrap" key={b.entry.id}>
                <div className="chat-user">{b.entry.content}</div>
                <div className="chat-meta">
                  <span>{relTime(b.entry.at)}</span>
                </div>
              </div>
            );
          }
          if (b.kind === 'prose') {
            return (
              <div className="chat-assistant" key={b.entry.id}>
                <Markdown text={b.entry.content || ''} />
                <div className="chat-meta">
                  <span>{relTime(b.entry.at)}</span>
                  {sessionId && (
                    <button type="button" className="link" onClick={() => void forkFromEntry(sessionId, b.entry.id)} title={t('从这条回复开始一段新对话')}>
                      {t('分支')}
                    </button>
                  )}
                </div>
              </div>
            );
          }
          if (b.kind === 'activity') {
            const built = entryRows(b.entries);
            return (
              <ActivityBlock
                key={b.key}
                rows={built.rows}
                notes={built.notes}
                open={openActs.has(b.key)}
                onToggle={() => toggleAct(b.key)}
              />
            );
          }
          return (
            <div className="chat-assistant" key={b.entry.id}>
              <div className="muted">{b.entry.content || t('本轮已中断')}</div>
            </div>
          );
        })}

        {hasLive && <ActivityBlock rows={live.rows} notes={live.notes} live open={openActs.has('live')} onToggle={() => toggleAct('live')} />}

        {final && (
          <div className="muted" style={{ fontSize: 11.5 }}>
            {final.status === 'ok' ? t('完成') : final.status}
            {usageLine ? ` · ${usageLine}` : ''}
            {final.status === 'ok' && final.toolCalls > 0 ? '' : ''}
          </div>
        )}
        <div ref={threadEndRef} />
      </div>
    );
  }

  return (
    <div className="agent-page">
      <aside className="agent-sessions">
        <div className="agent-sessions-head">
          <span className="agent-sessions-title">{t('对话')}</span>
          <button type="button" className="icon-btn sm" onClick={newChat} title={t('新对话')} aria-label={t('新对话')}>
            <Icon name="plus" size={15} />
          </button>
        </div>
        <div className="agent-session-list">
          {!sessionId && (
            <div className="session-item active">
              <span className="s-title">{t('新对话')}</span>
              <span className="s-meta">{t('发送第一条消息后保存')}</span>
            </div>
          )}
          {sessions.map((s) => (
            <div
              key={s.id}
              className={'session-item' + (sessionId === s.id ? ' active' : '')}
              onClick={() => selectSession(s.id)}
              role="button"
              tabIndex={0}
              onKeyDown={(e) => e.key === 'Enter' && selectSession(s.id)}
              title={s.title || s.id}
            >
              <span className="s-title">{s.title || t('未命名对话')}</span>
              <span className="s-meta">
                {relTime(s.updatedAt)}
                {s.model ? ` · ${s.model}` : ''}
              </span>
              <button type="button" className="s-del" onClick={(ev) => void removeSession(s, ev)} title={t('删除对话')} aria-label={t('删除对话')}>
                <Icon name="close" size={12} />
              </button>
            </div>
          ))}
        </div>
        <div className="agent-sessions-foot">{t('与 vivat agent 共用会话')}</div>
      </aside>

      <section className="agent-main">
        <header className="agent-head">
          <div style={{ minWidth: 0 }}>
            <div className="ah-title">{current?.title || (sessionId ? t('对话') : t('新对话'))}</div>
            <div className="ah-meta">
              {current?.model || 'vivat agent'}
              {sessionId && current?.updatedAt ? ` · ${relTime(current.updatedAt)}` : ''}
            </div>
          </div>
          {sessionId && (
            <button type="button" className="sm ghost" onClick={newChat} title={t('新对话')}>
              <Icon name="plus" size={14} /> {t('新对话')}
            </button>
          )}
        </header>

        <div className="agent-scroll">{thread}</div>

        <div className="agent-composer-wrap">
          {pendingApproval && (
            <div className="approval" style={{ marginBottom: 12 }}>
              <span className="approval-kicker">{t('需要你的许可')}</span>
              <div className="approval-title">
                <span className="mono">
                  {pendingApproval.tool}
                  {pendingApproval.action ? ` · ${pendingApproval.action}` : ''}
                </span>
                <span className="badge warn">{pendingApproval.kind === 'spend' ? t('付费操作') : t('写入操作')}</span>
              </div>
              {pendingApproval.summary && <div className="approval-summary">{pendingApproval.summary}</div>}
              <details>
                <summary>{t('查看参数')}</summary>
                <pre className="json" style={{ marginTop: 6 }}>{JSON.stringify(pendingApproval.args || {}, null, 2)}</pre>
              </details>
              <div className="approval-actions">
                <button type="button" className="primary sm" disabled={deciding} onClick={() => void decide('approve')}>
                  {t('允许一次')}
                </button>
                <button type="button" className="sm" disabled={deciding} onClick={() => void decide('always')}>
                  {t('本次运行始终允许')}
                </button>
                <button type="button" className="sm ghost danger" disabled={deciding} onClick={() => void decide('reject')}>
                  {t('拒绝')}
                </button>
                <span className="spacer" />
                <input value={approvalReason} onChange={(e) => setApprovalReason(e.target.value)} placeholder={t('备注（可选）')} aria-label={t('备注')} />
              </div>
            </div>
          )}

          {err && <div className="agent-error" style={{ padding: '0 0 8px' }}>{err}</div>}

          {(busy || runStatus) && !pendingApproval && (
            <div className="agent-status">
              <span className={`status-dot ${runStatus === 'waiting_approval' ? 'warn' : 'running'}`} />
              <span>{runStatus === 'waiting_approval' ? t('等待你的许可…') : t('正在工作…')}</span>
              {busy && (
                <button type="button" className="link" style={{ marginLeft: 'auto' }} onClick={() => void cancelRun()}>
                  {t('停止')}
                </button>
              )}
            </div>
          )}

          {optsOpen && (
            <div className="agent-opts" style={{ maxWidth: 760, margin: '0 auto 8px' }}>
              <label title={t('选择 Agent 定义')}>
                {t('Agent 定义')}
                <select
                  value={agentId}
                  aria-label={t('Agent 定义')}
                  onChange={(e) => {
                    const v = e.target.value;
                    setAgentId(v);
                    try {
                      if (v) localStorage.setItem('vivat.agent', v);
                      else localStorage.removeItem('vivat.agent');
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
              </label>
              <label title={t('自动批准付费与写入类工具调用')}>
                <input type="checkbox" checked={yes} onChange={(e) => setYes(e.target.checked)} /> {t('自动批准')}
              </label>
              <label>
                {t('步数上限')}
                <input type="number" value={maxSteps} onChange={(e) => setMaxSteps(e.target.value)} />
              </label>
              <label>
                {t('预算（元）')}
                <input type="text" value={maxCost} onChange={(e) => setMaxCost(e.target.value)} placeholder={t('不限')} />
              </label>
            </div>
          )}

          <div className="agent-composer">
            {attachments.length > 0 && (
              <div className="agent-attachments" style={{ display: 'flex', flexWrap: 'wrap', gap: 6, padding: '6px 8px', borderBottom: '1px solid var(--line)' }}>
                {attachments.map((a, i) => (
                  <span
                    key={a.id}
                    className="att-chip"
                    style={{ display: 'inline-flex', alignItems: 'center', gap: 6, padding: '2px 6px', borderRadius: 8, border: '1px solid var(--line)', fontSize: 12 }}
                  >
                    {(a.mime_type || '').startsWith('image/') ? (
                      <img src={'/api/assets/' + encodeURIComponent(a.id) + '/blob'} alt="" style={{ width: 24, height: 24, objectFit: 'cover', borderRadius: 4 }} />
                    ) : (
                      <span className="muted">{(a.mime_type || 'file').split('/')[0]}</span>
                    )}
                    {a.filename || a.id}
                    <button
                      type="button"
                      className="link"
                      title={t('移除')}
                      onClick={() => {
                        setAttachments((cur) => cur.filter((_, j) => j !== i));
                        void fetch('/api/assets/' + encodeURIComponent(a.id), { method: 'DELETE' });
                      }}
                    >
                      ✕
                    </button>
                  </span>
                ))}
              </div>
            )}
            <textarea
              ref={taRef}
              rows={1}
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              onKeyDown={onComposerKey}
              placeholder={t('告诉 vivat 你想做什么…')}
              aria-label={t('消息')}
            />
            <div className="agent-composer-foot">
              <button type="button" className="sm ghost" onClick={() => setOptsOpen((v) => !v)} aria-expanded={optsOpen}>
                {yes ? t('选项 · 自动批准') : t('选项')}
              </button>
              <label className="sm ghost" style={{ cursor: attUploading ? 'default' : 'pointer' }}>
                {attUploading ? t('上传中…') : t('附件')}
                <input
                  type="file"
                  hidden
                  multiple
                  disabled={attUploading}
                  onChange={async (e) => {
                    const files = Array.from(e.target.files || []);
                    e.target.value = '';
                    if (!files.length) return;
                    setAttUploading(true);
                    try {
                      for (const f of files) {
                        const fd = new FormData();
                        fd.append('file', f, f.name);
                        const res = await fetch('/api/assets?scope=attachment', { method: 'POST', body: fd });
                        const data = await res.json().catch(() => ({}));
                        if (!res.ok) throw new Error(data?.error || 'HTTP ' + res.status);
                        setAttachments((cur) => [...cur, data.asset]);
                      }
                    } catch (err) {
                      push(errorText(err), 'err');
                    } finally {
                      setAttUploading(false);
                    }
                  }}
                />
              </label>
              <span className="hint">{t('⌘/Ctrl + Enter 发送')}</span>
              <span className="spacer" />
              {busy ? (
                <button type="button" className="sm danger" onClick={() => void cancelRun()}>
                  <Icon name="stop" size={12} /> {t('停止')}
                </button>
              ) : (
                <button type="button" className="send-btn" disabled={!prompt.trim()} onClick={() => void run()} title={t('发送（⌘/Ctrl + Enter）')} aria-label={t('发送')}>
                  <Icon name="send" size={15} />
                </button>
              )}
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}
