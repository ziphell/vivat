import { useCallback, useEffect, useMemo, useState } from 'react';
import { ApiError, TERMINAL, get, post } from '../api';
import { errorText, useToast } from '../components/Toast';
import { useI18n } from '../ui/i18n';

/* ── types (mirror internal/story/shots*.go JSON) ─────────────────────── */

export type ShotTake = {
  job?: string;
  assets?: string[];
  asset?: string;
  note?: string;
  provider?: string;
  model?: string;
  prompt?: string;
  requirement?: string;
  createdAt?: string;
  stale?: boolean;
  explicit?: boolean;
  missing?: boolean;
};

export type ShotState = {
  block: string;
  scene?: string;
  status: string;
  fingerprint: string;
  selected?: string;
  selectedMissing?: boolean;
  approved?: boolean;
  stale?: boolean;
  takes?: ShotTake[];
  inflight?: number;
  failed?: number;
  note?: string;
};

export type ShotDangling = { block: string; reason: string; selected?: string; approved?: boolean; note?: string };

export type ShotsCounts = {
  total: number;
  produced: number;
  selected: number;
  approved: number;
  stale: number;
  unproduced: number;
  dangling: number;
};

export type ShotsBoard = {
  name?: string;
  revision: number;
  scriptFile?: string;
  counts: ShotsCounts;
  shots: ShotState[];
  dangling?: ShotDangling[];
};

export type ShotRequirement = {
  template?: string;
  block?: string;
  text?: string;
  intent?: string;
  framing?: string;
  movement?: string;
  durationSec?: number;
  intExt?: string;
  location?: string;
  timeOfDay?: string;
  pov?: string;
  cast?: string[];
  stylePrompt?: string;
  styleRefs?: string[];
  prompt?: string;
  refs?: string[];
  provider?: string;
  model?: string;
};

export type ShotEntry = {
  block: string;
  selected?: string;
  approved?: boolean;
  prompt?: string;
  refs?: string[];
  provider?: string;
  model?: string;
  durationSec?: number;
  note?: string;
  takes?: { asset: string; note?: string }[];
};

export type ShotDetail = {
  state: ShotState;
  requirement: ShotRequirement;
  genPrompt?: string;
  entry?: ShotEntry;
};

type ShotIssue = { severity: string; code: string; message: string; scene?: string; block?: string };

const STATUS_LABEL: Record<string, string> = {
  unproduced: '未生成',
  available: '有候选',
  selected: '已选定',
  approved: '已批准',
};

function takeValue(asset: string): string {
  return asset.includes(':') ? asset : 'asset:' + asset;
}

/* ── panel ────────────────────────────────────────────────────────────── */

export function ShotsPanel({ path, revision }: { path: string; revision: number }) {
  const { t } = useI18n();
  const toast = useToast();
  const [board, setBoard] = useState<ShotsBoard | null>(null);
  const [shotsFile, setShotsFile] = useState('');
  const [boardErr, setBoardErr] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [blockId, setBlockId] = useState('');
  const [detail, setDetail] = useState<ShotDetail | null>(null);
  const [detailErr, setDetailErr] = useState('');
  const [issues, setIssues] = useState<ShotIssue[] | null>(null);
  const [capability, setCapability] = useState('video');
  const [producing, setProducing] = useState(false);
  const [produceJob, setProduceJob] = useState('');
  const [produceCancelBusy, setProduceCancelBusy] = useState(false);
  const [produceNote, setProduceNote] = useState('');

  const loadDetail = useCallback(
    async (b: string) => {
      if (!path || !b) {
        setDetail(null);
        return;
      }
      setDetailErr('');
      try {
        const r = await get(`/api/story/shots?path=${encodeURIComponent(path)}&block=${encodeURIComponent(b)}`);
        setDetail(r.detail as ShotDetail);
      } catch (e) {
        setDetailErr(errorText(e));
        setDetail(null);
      }
    },
    [path],
  );

  const refresh = useCallback(
    async (keep?: string) => {
      if (!path) return;
      setLoading(true);
      setBoardErr('');
      try {
        const r = await get(`/api/story/shots?path=${encodeURIComponent(path)}`);
        const b = r.board as ShotsBoard;
        setBoard(b);
        setShotsFile(r.shots || '');
        setIssues(null);
        const blocks = (b.shots || []).map((s) => s.block);
        const next = keep && blocks.includes(keep) ? keep : blockId && blocks.includes(blockId) ? blockId : blocks[0] || '';
        setBlockId(next);
        if (next) await loadDetail(next);
        else setDetail(null);
      } catch (e) {
        setBoard(null);
        setDetail(null);
        setBoardErr(errorText(e));
      } finally {
        setLoading(false);
      }
    },
    [path, blockId, loadDetail],
  );

  useEffect(() => {
    setBlockId('');
    setDetail(null);
    setBoard(null);
    setBoardErr('');
    setIssues(null);
    setProduceNote('');
    setDetailErr('');
    void refresh('');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path, revision]);

  const applyShot = async (ops: Record<string, unknown>[], okMsg: string) => {
    if (!path || !board) return;
    setBusy(true);
    try {
      await post('/api/story/shots/apply', { path, ops, expected_revision: board.revision });
      toast(okMsg, 'ok');
      await refresh(blockId);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        toast(t('版本冲突（revision 已变化），已刷新，请重试'), 'err');
        await refresh(blockId);
      } else {
        toast(errorText(e), 'err');
      }
    } finally {
      setBusy(false);
    }
  };

  const createLedger = async () => {
    if (!path) return;
    setBusy(true);
    try {
      await post('/api/story/shots/create', { path });
      toast(t('已创建镜头账本'), 'ok');
      await refresh('');
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const runCheck = async () => {
    if (!path) return;
    try {
      const r = await get(`/api/story/shots/check?path=${encodeURIComponent(path)}`);
      setIssues((r.issues || []) as ShotIssue[]);
    } catch (e) {
      toast(errorText(e), 'err');
    }
  };

  const cancelProduce = async () => {
    if (!produceJob) return;
    setProduceCancelBusy(true);
    try {
      await post('/api/tasks/' + encodeURIComponent(produceJob), { action: 'cancel' });
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setProduceCancelBusy(false);
    }
  };

  const produce = async () => {
    if (!path || !blockId) return;
    setProducing(true);
    setProduceJob('');
    setProduceNote(t('提交生成…'));
    try {
      const r = await post('/api/story/shots/produce', { path, block: blockId, capability, background: true });
      if (r.dryRun) {
        const note = `${t('已生成请求计划（dry-run）')} · ${t('提示词')}: ${String(r.prompt || '').split('\n')[0]}`;
        setProduceNote(note);
        toast(note, 'ok');
        return;
      }
      const jobId = r.job?.id || '';
      if (jobId) {
        setProduceJob(jobId);
        let done: any = null;
        for (let i = 0; i < 3600; i += 1) {
          await new Promise((res) => window.setTimeout(res, 1000));
          const tr = await get<{ task?: any }>('/api/tasks/' + encodeURIComponent(jobId));
          const task = tr.task;
          if (!task) continue;
          const parts = [`${t('任务')} ${jobId}`, task.status || ''];
          if (task.stage) parts.push(task.stage);
          if (typeof task.progress === 'number' && task.progress > 0) parts.push(`${Math.round(task.progress * 100)}%`);
          setProduceNote(parts.filter(Boolean).join(' · '));
          if (TERMINAL.has(task.status)) {
            done = task;
            break;
          }
        }
        if (!done) throw new Error(t('生成超时，请到任务页查看'));
        if (done.status === 'canceled') {
          setProduceNote(t('已取消'));
          return;
        }
        if (done.status !== 'succeeded') throw new Error(done.error || t('生成失败'));
        const assets: string[] = (done.assets || []).filter(Boolean);
        const msg = assets.length ? `${t('已生成')}: ${assets.join(', ')}` : t('已生成');
        setProduceNote(msg);
        toast(msg, 'ok');
        await refresh(blockId);
        return;
      }
      const assets: string[] = (r.assets || []).map((a: any) => (typeof a === 'string' ? a : a.id || '')).filter(Boolean);
      const msg = assets.length ? `${t('已生成')}: ${assets.join(', ')}` : t('已提交生成');
      setProduceNote(msg);
      toast(msg, 'ok');
      await refresh(blockId);
    } catch (e) {
      const msg = errorText(e);
      setProduceNote(msg);
      toast(msg, 'err');
    } finally {
      setProducing(false);
      setProduceJob('');
    }
  };

  const takeOptions = useMemo(() => {
    const out: { value: string; label: string }[] = [];
    for (const tk of detail?.state.takes || []) {
      if (tk.explicit && tk.asset) {
        out.push({
          value: tk.asset,
          label: `(explicit) ${tk.asset}${tk.note ? ' · ' + tk.note : ''}${tk.missing ? ' · missing' : ''}`,
        });
        continue;
      }
      for (const a of tk.assets || []) {
        out.push({
          value: takeValue(a),
          label: `${a} · ${tk.job || ''}${tk.stale ? ' · stale' : ''}${tk.provider || tk.model ? ` · ${tk.provider || ''}/${tk.model || ''}` : ''}`,
        });
      }
    }
    const cur = detail?.state.selected;
    if (cur && !out.some((o) => o.value === cur)) {
      out.unshift({ value: cur, label: `${cur} (${t('当前选定')})` });
    }
    return out;
  }, [detail, t]);

  if (!path) {
    return (
      <div className="story-panel">
        <div className="field-hint">{t('请先加载一集剧本')}</div>
      </div>
    );
  }

  return (
    <div className="story-panel">
      <div className="story-row">
        <span className="field-hint">
          {t('镜头制作账本 shots.xml（旁挂 script.xml，只存决策：选定/批准 take、需求覆盖、显式 take；候选 take 来自带 meta 的生成作业）。')}
        </span>
        <button type="button" disabled={loading || busy} onClick={() => void refresh(blockId)}>
          {t('刷新')}
        </button>
        {board && (
          <button type="button" disabled={loading || busy} onClick={() => void runCheck()}>
            {t('检查')}
          </button>
        )}
      </div>

      {boardErr && (
        <div className="story-row" style={{ marginTop: 10 }}>
          <span className="field-hint">{boardErr}</span>
          {boardErr.includes('no shots ledger') && (
            <button type="button" className="primary" disabled={busy} onClick={() => void createLedger()}>
              {t('创建镜头账本')}
            </button>
          )}
        </div>
      )}

      {board && (
        <>
          <div className="story-row" style={{ marginTop: 8 }}>
            <span className="muted">
              {t('{n} 个镜头', { n: board.counts.total })} · {t('已产出 {n}', { n: board.counts.produced })} · {t('已选定 {n}', { n: board.counts.selected })} ·{' '}
              {t('已批准 {n}/{total}', { n: board.counts.approved, total: board.counts.total })} · {t('过期 {n}', { n: board.counts.stale })} ·{' '}
              {t('未开始 {n}', { n: board.counts.unproduced })}
              {board.counts.dangling > 0 ? ` · ${t('悬空条目 {n}', { n: board.counts.dangling })}` : ''}
            </span>
            <span className="muted mono" title={shotsFile}>
              rev {board.revision}
            </span>
          </div>

          <div className="story-layout" style={{ gridTemplateColumns: '240px minmax(0,1fr)', marginTop: 8 }}>
            <div className="list">
              {board.shots.length === 0 && <div className="muted">{t('剧本里还没有镜头块（shot）')}</div>}
              {board.shots.map((st) => (
                <button
                  key={st.block}
                  type="button"
                  className={`list-item${blockId === st.block ? ' active' : ''}`}
                  style={{ textAlign: 'left', background: blockId === st.block ? 'var(--accent-soft)' : undefined }}
                  onClick={() => {
                    setBlockId(st.block);
                    setProduceNote('');
                    void loadDetail(st.block);
                  }}
                >
                  <div>
                    <span className="mono">{st.block}</span> <span className="badge">{t(STATUS_LABEL[st.status] || st.status)}</span>
                    {st.stale && <span className="badge">stale</span>}
                    {st.selectedMissing && <span className="badge">{t('缺失')}</span>}
                  </div>
                  <div className="muted" style={{ fontSize: 12 }}>
                    {st.selected ? `${t('选定')} ${st.selected}` : t('未选定')} · {(st.takes || []).length} take
                  </div>
                </button>
              ))}
              {(board.dangling || []).map((d) => (
                <div key={`d-${d.block}`} className="list-item">
                  <div>
                    <span className="mono">{d.block}</span> <span className="badge">dangling</span>
                  </div>
                  <div className="muted" style={{ fontSize: 12 }}>
                    {t(d.reason === 'not_shot_block' ? '不是镜头块' : '剧本中已无此块')}
                  </div>
                </div>
              ))}
            </div>

            <div>
              {detailErr && <div className="field-hint">{detailErr}</div>}
              {!detail && !detailErr && <div className="field-hint">{t('选择左侧镜头查看需求与候选 take')}</div>}
              {detail && (
                <>
                  <div className="story-row">
                    <b className="mono">{detail.state.block}</b>
                    <span className="badge">{t(STATUS_LABEL[detail.state.status] || detail.state.status)}</span>
                    {detail.state.stale && <span className="badge">stale</span>}
                    {detail.state.scene && <span className="muted">{detail.state.scene}</span>}
                    <span className="muted mono" title={t('需求指纹')}>
                      fp {detail.state.fingerprint}
                    </span>
                  </div>

                  <div className="story-grid" style={{ marginTop: 8 }}>
                    <div>
                      <b>{t('镜头文本')}</b>：{detail.requirement.text || '—'}
                      {detail.requirement.intent ? ` · ${t('意图')}：${detail.requirement.intent}` : ''}
                    </div>
                    <div>
                      <b>{t('镜头规格')}</b>：{[detail.requirement.framing, detail.requirement.movement, detail.requirement.durationSec ? `${detail.requirement.durationSec}s` : '']
                        .filter(Boolean)
                        .join(' · ') || '—'}
                    </div>
                    <div>
                      <b>{t('场景')}</b>：{[detail.requirement.intExt, detail.requirement.location, detail.requirement.timeOfDay].filter(Boolean).join(' ')}
                      {detail.requirement.pov ? ` · POV ${detail.requirement.pov}` : ''}
                      {(detail.requirement.cast || []).length ? ` · ${t('在场')} ${(detail.requirement.cast || []).join(', ')}` : ''}
                    </div>
                    {(detail.requirement.stylePrompt || (detail.requirement.styleRefs || []).length > 0) && (
                      <div>
                        <b>{t('风格')}</b>：{detail.requirement.stylePrompt || '—'}
                        {(detail.requirement.styleRefs || []).length > 0 ? ` · ${(detail.requirement.styleRefs || []).join(', ')}` : ''}
                      </div>
                    )}
                    {(detail.requirement.prompt || (detail.requirement.refs || []).length > 0) && (
                      <div>
                        <b>{t('需求覆盖')}</b>：{detail.requirement.prompt || '—'}
                        {(detail.requirement.refs || []).length > 0 ? ` · ${(detail.requirement.refs || []).join(', ')}` : ''}
                      </div>
                    )}
                    <div>
                      <b>{t('目标模型')}</b>：{detail.requirement.provider || '—'}/{detail.requirement.model || '—'}
                    </div>
                  </div>

                  {detail.genPrompt && (
                    <div style={{ marginTop: 8 }}>
                      <b>{t('生成提示词')}</b>
                      <pre className="mono" style={{ whiteSpace: 'pre-wrap', fontSize: 12, margin: '4px 0', padding: 8, background: 'var(--bg-soft, rgba(0,0,0,0.04))', borderRadius: 6 }}>
                        {detail.genPrompt}
                      </pre>
                    </div>
                  )}

                  <div className="story-row" style={{ marginTop: 8 }}>
                    <label className="story-field">
                      {t('选定 take')}
                      <select
                        value={detail.state.selected || ''}
                        disabled={busy}
                        onChange={(e) => {
                          const v = e.target.value;
                          void applyShot([{ op: 'update_shot', block: detail.state.block, selected: v }], v ? t('已选定 take') : t('已取消选定'));
                        }}
                      >
                        <option value="">{t('（未选定）')}</option>
                        {takeOptions.map((o) => (
                          <option key={o.value} value={o.value}>
                            {o.label}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label className="story-field" style={{ flexDirection: 'row', alignItems: 'center', gap: 6 }}>
                      <input
                        type="checkbox"
                        checked={!!detail.state.approved}
                        disabled={busy || !detail.state.selected}
                        onChange={(e) =>
                          void applyShot(
                            [{ op: 'update_shot', block: detail.state.block, approved: e.target.checked }],
                            e.target.checked ? t('已批准') : t('已取消批准'),
                          )
                        }
                      />
                      {t('批准')}
                    </label>
                  </div>

                  <div style={{ marginTop: 8 }}>
                    <b>takes</b> ({(detail.state.takes || []).length})
                    {detail.state.inflight ? ` · ${t('生成中 {n}', { n: detail.state.inflight })}` : ''}
                    {detail.state.failed ? ` · ${t('失败 {n}', { n: detail.state.failed })}` : ''}
                    {(detail.state.takes || []).map((tk, i) => (
                      <div key={i} className="story-row" style={{ marginTop: 4 }}>
                        <span className="mono">
                          {tk.explicit
                            ? `(explicit) ${tk.asset}`
                            : `${tk.job || ''} · ${tk.createdAt || ''} · ${tk.provider || ''}/${tk.model || ''} · ${(tk.assets || []).join(', ')}`}
                        </span>
                        {tk.stale && <span className="badge">stale</span>}
                        {tk.missing && <span className="badge">{t('缺失')}</span>}
                        {tk.requirement && <span className="muted mono">req {tk.requirement}</span>}
                        {tk.note && <span className="muted">{tk.note}</span>}
                      </div>
                    ))}
                  </div>

                  <div className="story-row" style={{ marginTop: 10 }}>
                    <label className="story-field">
                      {t('生成能力')}
                      <select value={capability} onChange={(e) => setCapability(e.target.value)}>
                        <option value="video">video</option>
                        <option value="image">image</option>
                      </select>
                    </label>
                    <button type="button" className="primary" disabled={producing || busy} onClick={() => void produce()}>
                      {producing ? t('生成中…') : t('生成 take')}
                    </button>
                    {producing && produceJob && (
                      <button type="button" className="sm ghost" disabled={produceCancelBusy} onClick={() => void cancelProduce()}>
                        {produceCancelBusy ? t('取消中…') : t('取消任务')}
                      </button>
                    )}
                    <span className="muted mono">
                      --meta shot={detail.state.block} · req {detail.state.fingerprint}
                    </span>
                  </div>
                  {produceNote && <div className="field-hint">{produceNote}</div>}
                  {detail.state.note && <div className="field-hint">{t('备注')}：{detail.state.note}</div>}
                </>
              )}

              {issues && (
                <div style={{ marginTop: 12 }}>
                  {issues.length === 0 ? (
                    <span className="field-hint">{t('无检查问题')}</span>
                  ) : (
                    issues.map((is, i) => (
                      <div key={i} className="field-hint">
                        <span className="mono">{is.code}</span> · {is.message}
                      </div>
                    ))
                  )}
                </div>
              )}
            </div>
          </div>
        </>
      )}
      {loading && !board && <div className="field-hint" style={{ marginTop: 8 }}>{t('加载中…')}</div>}
    </div>
  );
}
