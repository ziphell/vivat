import { useEffect, useMemo, useState } from 'react';
import {
  TERMINAL,
  fmtTime,
  get,
  taskCost,
  toolCall,
  type Asset,
  type Job,
  type ModelEntry,
  type ToolResult,
} from '../api';
import { AssetResultCard } from '../components/MediaCard';
import { JsonView } from '../components/JsonView';
import { RefList } from '../components/RefList';
import { errorText, useToast } from '../components/Toast';

const CAPS = ['image', 'video', 'audio', 'transcription', 'text'] as const;
type Cap = (typeof CAPS)[number];

export interface PendingRef {
  accept: string;
  ref: string;
}

interface RefState {
  image_refs: string[];
  video_refs: string[];
  audio_refs: string[];
  srt_refs: string[];
}

const EMPTY_REFS: RefState = { image_refs: [], video_refs: [], audio_refs: [], srt_refs: [] };

function JsonObjectArea({
  label,
  value,
  onChange,
  placeholder,
}: {
  label: string;
  value: Record<string, any> | undefined;
  onChange: (v: Record<string, any> | undefined) => void;
  placeholder?: string;
}) {
  const [draft, setDraft] = useState(value ? JSON.stringify(value, null, 2) : '');
  const [err, setErr] = useState('');
  return (
    <label className="field">
      <span className="lab">{label}</span>
      <textarea
        rows={2}
        value={draft}
        placeholder={placeholder || '{}'}
        onChange={(e) => {
          const text = e.target.value;
          setDraft(text);
          if (!text.trim()) {
            setErr('');
            onChange(undefined);
            return;
          }
          try {
            const parsed = JSON.parse(text);
            if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
              setErr('must be a JSON object');
              return;
            }
            setErr('');
            onChange(parsed);
          } catch (ex: any) {
            setErr(ex.message);
          }
        }}
      />
      {err && <span style={{ color: 'var(--err)', fontSize: 11 }}>{err}</span>}
    </label>
  );
}

function statusBadge(s: string) {
  const cls = s === 'succeeded' ? 'ok' : s === 'failed' || s === 'canceled' || s === 'interrupted' ? 'err' : 'warn';
  return <span className={'badge ' + cls}>{s}</span>;
}

export function PlaygroundPage({
  assets,
  refreshAssets,
  pendingRefs,
  consumePendingRefs,
}: {
  assets: Asset[];
  refreshAssets: () => void;
  pendingRefs: PendingRef[];
  consumePendingRefs: () => void;
}) {
  const push = useToast();
  const [cap, setCap] = useState<Cap>('image');
  const [models, setModels] = useState<ModelEntry[]>([]);
  const [modelId, setModelId] = useState('');

  const [prompt, setPrompt] = useState('');
  const [instructions, setInstructions] = useState('');
  const [refs, setRefs] = useState<RefState>(EMPTY_REFS);
  const [aspect, setAspect] = useState('');
  const [resolution, setResolution] = useState('');
  const [quality, setQuality] = useState('');
  const [duration, setDuration] = useState('');
  const [count, setCount] = useState('');
  const [genAudio, setGenAudio] = useState(false);
  const [watermark, setWatermark] = useState(false);
  const [transcriptFormat, setTranscriptFormat] = useState('');
  const [maxCost, setMaxCost] = useState('');
  const [idempotency, setIdempotency] = useState('');
  const [timeoutSec, setTimeoutSec] = useState('');
  const [providerOptions, setProviderOptions] = useState<Record<string, any> | undefined>(undefined);
  const [extra, setExtra] = useState<Record<string, any> | undefined>(undefined);
  const [background, setBackground] = useState(true);

  const [busy, setBusy] = useState(false);
  const [quote, setQuote] = useState<any>(null);
  const [plan, setPlan] = useState<any>(null);
  const [job, setJob] = useState<Job | null>(null);
  const [logPath, setLogPath] = useState('');
  const [syncResult, setSyncResult] = useState<ToolResult | null>(null);

  useEffect(() => {
    let cancel = false;
    get('/api/models?capability=' + cap)
      .then((r) => {
        if (cancel) return;
        const list: ModelEntry[] = r.models || [];
        setModels(list);
        setModelId((cur) => (list.some((m) => m.id === cur) ? cur : list[0]?.id || ''));
      })
      .catch((e) => push(errorText(e), 'err'));
    return () => {
      cancel = true;
    };
  }, [cap, push]);

  // Refs handed over from the Assets page.
  useEffect(() => {
    if (!pendingRefs.length) return;
    setRefs((cur) => {
      const next: RefState = { ...cur };
      for (const p of pendingRefs) {
        const field: keyof RefState =
          p.accept === 'video' ? 'video_refs' : p.accept === 'audio' ? 'audio_refs' : p.accept === 'srt' || p.accept === 'text' ? 'srt_refs' : 'image_refs';
        if (!next[field].includes(p.ref)) next[field] = [...next[field], p.ref];
      }
      return next;
    });
    push('added ' + pendingRefs.length + ' reference(s) from Assets', 'ok');
    consumePendingRefs();
  }, [pendingRefs, consumePendingRefs, push]);

  // Poll a background job until it reaches a terminal state.
  useEffect(() => {
    if (!job || TERMINAL.has(job.status)) return;
    let stop = false;
    const id = job.id;
    const timer = setInterval(async () => {
      try {
        const r = await get('/api/tasks/' + encodeURIComponent(id));
        if (stop) return;
        setJob(r.task);
        if (TERMINAL.has(r.task.status)) {
          clearInterval(timer);
          if (r.task.status === 'succeeded') {
            push('generation succeeded', 'ok');
            refreshAssets();
          } else {
            push('generation ' + r.task.status + (r.task.error ? ': ' + r.task.error : ''), 'err');
          }
        }
      } catch (e) {
        if (!stop) push(errorText(e), 'err');
      }
    }, 1500);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, [job?.id, job?.status, refreshAssets, push]);

  const model = useMemo(() => models.find((m) => m.id === modelId), [models, modelId]);
  const assetById = useMemo(() => new Map(assets.map((a) => [a.id, a])), [assets]);

  const buildArgs = (dryRun: boolean): Record<string, any> | null => {
    if (!model) return null;
    const args: Record<string, any> = { capability: cap, provider: model.provider, model: model.model };
    if (prompt.trim()) args.prompt = prompt;
    if (instructions.trim()) args.instructions = instructions;
    for (const key of Object.keys(refs) as (keyof RefState)[]) {
      if (refs[key].length) args[key] = refs[key];
    }
    if (aspect.trim()) args.aspect_ratio = aspect.trim();
    if (resolution.trim()) args.resolution = resolution.trim();
    if (quality.trim()) args.quality = quality.trim();
    if (duration.trim()) args.duration = Number(duration);
    if (count.trim()) args.count = Number(count);
    if (genAudio) args.generate_audio = true;
    if (watermark) args.watermark = true;
    if (transcriptFormat) args.transcript_format = transcriptFormat;
    if (maxCost.trim()) args.max_cost = Number(maxCost);
    if (idempotency.trim()) args.idempotency_key = idempotency.trim();
    if (timeoutSec.trim()) args.timeout_seconds = Number(timeoutSec);
    if (providerOptions && Object.keys(providerOptions).length) args.provider_options = providerOptions;
    if (extra && Object.keys(extra).length) args.extra = extra;
    if (dryRun) args.dry_run = true;
    else if (background) args.background = true;
    return args;
  };

  const dryRun = async () => {
    const args = buildArgs(true);
    if (!args) return push('pick a model first', 'err');
    setBusy(true);
    setQuote(null);
    setPlan(null);
    setSyncResult(null);
    try {
      const r = await toolCall('vivat_generate', args);
      if (r.isError) {
        push(r.data?.error || r.error || r.text || 'dry run failed', 'err');
        setSyncResult(r);
      } else {
        setPlan(r.data?.plan || null);
        setQuote(r.data?.plan?.quote || null);
        setSyncResult(r);
      }
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const run = async () => {
    const args = buildArgs(false);
    if (!args) return push('pick a model first', 'err');
    setBusy(true);
    setJob(null);
    setLogPath('');
    setSyncResult(null);
    setQuote(null);
    setPlan(null);
    try {
      const r = await toolCall('vivat_generate', args);
      if (background) {
        if (r.isError) {
          setSyncResult(r);
          push(r.data?.error || r.error || r.text || 'generation failed', 'err');
          return;
        }
        const j = r.data?.job as Job | undefined;
        if (j?.id) {
          setJob(j);
          setLogPath(r.data?.log || '');
          push('job ' + j.id + ' started', 'ok');
        } else {
          setSyncResult(r);
        }
      } else {
        setSyncResult(r);
        if (r.isError) push(r.data?.error || r.error || r.text || 'generation failed', 'err');
        else push('generation finished', 'ok');
        refreshAssets();
      }
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const jobSucceeded = job && job.status === 'succeeded';

  return (
    <div>
      <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Playground</h2>
        <div className="chips">
          {CAPS.map((c) => (
            <button key={c} className={cap === c ? 'active' : ''} onClick={() => setCap(c)}>
              {c}
            </button>
          ))}
        </div>
      </div>

      <div className="split">
        {/* left: form */}
        <div className="card" style={{ display: 'grid', gap: 10 }}>
          <label className="field">
            <span className="lab">Model <span className="badge">{models.length}</span></span>
            <select value={modelId} onChange={(e) => setModelId(e.target.value)}>
              {models.length === 0 && <option value="">no {cap} models configured</option>}
              {models.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.id}
                </option>
              ))}
            </select>
          </label>

          {model && (
            <div style={{ display: 'grid', gap: 4 }}>
              <div className="pill-row">
                <span className="badge brand">{model.protocolName || model.protocol}</span>
                {(model.capabilities || []).map((c) => (
                  <span className="badge" key={c}>{c}</span>
                ))}
                {model.requiresPublicUrl && <span className="badge warn">needs public media URLs</span>}
              </div>
              {(model.modes || []).length > 0 && (
                <div className="muted">modes: {(model.modes || []).map((m) => m.id).join(' · ')}</div>
              )}
              <details>
                <summary>protocol parameters ({model.protocol || ''})</summary>
                <div className="table-wrap" style={{ border: 0 }}>
                  <table>
                    <thead><tr><th>name</th><th>type</th><th>req</th><th>description</th></tr></thead>
                    <tbody>
                      {(model.protocolParams || []).map((p) => (
                        <tr key={p.name}>
                          <td className="mono">{p.name}</td>
                          <td>{p.type}</td>
                          <td>{p.required ? 'yes' : ''}</td>
                          <td>{p.description || ''}{(p.values || []).length ? ' · values: ' + (p.values || []).join('/') : ''}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </details>
            </div>
          )}

          <label className="field">
            <span className="lab">Prompt</span>
            <textarea rows={4} value={prompt} onChange={(e) => setPrompt(e.target.value)} placeholder="describe what to generate / ask" />
          </label>
          {cap === 'text' && (
            <label className="field">
              <span className="lab">Instructions (system)</span>
              <textarea rows={2} value={instructions} onChange={(e) => setInstructions(e.target.value)} />
            </label>
          )}

          <details>
            <summary>References ({refs.image_refs.length + refs.video_refs.length + refs.audio_refs.length + refs.srt_refs.length})</summary>
            <div style={{ display: 'grid', gap: 10 }}>
              <RefList label="image_refs" values={refs.image_refs} onChange={(v) => setRefs({ ...refs, image_refs: v })} assets={assets} accept="image" />
              <RefList label="video_refs" values={refs.video_refs} onChange={(v) => setRefs({ ...refs, video_refs: v })} assets={assets} accept="video" />
              <RefList label="audio_refs" values={refs.audio_refs} onChange={(v) => setRefs({ ...refs, audio_refs: v })} assets={assets} accept="audio" />
              <RefList label="srt_refs" values={refs.srt_refs} onChange={(v) => setRefs({ ...refs, srt_refs: v })} assets={assets} accept="srt" />
            </div>
          </details>

          <div className="row top-align">
            <label className="field grow">Aspect ratio<input value={aspect} onChange={(e) => setAspect(e.target.value)} placeholder="16:9" /></label>
            <label className="field grow">Resolution<input value={resolution} onChange={(e) => setResolution(e.target.value)} placeholder="1080p / 2K" /></label>
            <label className="field grow">Quality<input value={quality} onChange={(e) => setQuality(e.target.value)} /></label>
          </div>
          <div className="row top-align">
            <label className="field grow">Duration (s)<input type="number" min={0} value={duration} onChange={(e) => setDuration(e.target.value)} /></label>
            <label className="field grow">Count<input type="number" min={0} value={count} onChange={(e) => setCount(e.target.value)} /></label>
            <label className="field grow">
              Transcript format
              <select value={transcriptFormat} onChange={(e) => setTranscriptFormat(e.target.value)}>
                <option value="">(default)</option>
                <option value="both">both</option>
                <option value="text">text</option>
                <option value="srt">srt</option>
              </select>
            </label>
          </div>
          <div className="row">
            <label className="row gap-sm"><input type="checkbox" checked={genAudio} onChange={(e) => setGenAudio(e.target.checked)} /> generate_audio</label>
            <label className="row gap-sm"><input type="checkbox" checked={watermark} onChange={(e) => setWatermark(e.target.checked)} /> watermark</label>
            <label className="row gap-sm"><input type="checkbox" checked={background} onChange={(e) => setBackground(e.target.checked)} /> background job</label>
          </div>

          <details>
            <summary>Advanced (budget, provider options, extra)</summary>
            <div style={{ display: 'grid', gap: 10 }}>
              <div className="row top-align">
                <label className="field grow">Max cost (budget gate, e.g. 2.5)<input value={maxCost} onChange={(e) => setMaxCost(e.target.value)} placeholder="0 = no limit" /></label>
                <label className="field grow">Idempotency key<input value={idempotency} onChange={(e) => setIdempotency(e.target.value)} placeholder="auto" /></label>
                <label className="field grow">Timeout (s)<input type="number" value={timeoutSec} onChange={(e) => setTimeoutSec(e.target.value)} /></label>
              </div>
              <JsonObjectArea label='provider_options {"<provider>": {<key>: value}}' value={providerOptions} onChange={setProviderOptions} />
              <JsonObjectArea label="extra (request.extra.*)" value={extra} onChange={setExtra} />
            </div>
          </details>

          <div className="row">
            <button className="primary" disabled={busy || !model} onClick={run}>{busy ? 'running…' : 'Run'}</button>
            <button disabled={busy || !model} onClick={dryRun}>Dry run / quote</button>
          </div>
        </div>

        {/* right: result */}
        <div style={{ display: 'grid', gap: 12 }}>
          {quote && (
            <div className="card">
              <h3>Quote {statusBadge(quote.status)}</h3>
              <div className="kv">
                <span className="k">cost</span><span className="v">{quote.cost ?? '—'} {quote.currency || ''}</span>
                {quote.highMicrocredits ? (<><span className="k">high bound</span><span className="v">{(quote.highMicrocredits / 1e6).toFixed(4)} {quote.currency || ''}</span></>) : null}
                {quote.mode && (<><span className="k">mode</span><span className="v">{quote.mode}</span></>)}
                {(quote.missing || []).length > 0 && (<><span className="k">missing</span><span className="v">{(quote.missing || []).join(', ')}</span></>)}
              </div>
              {(quote.components || []).length > 0 && <JsonView value={quote.components} />}
            </div>
          )}
          {plan && (
            <details>
              <summary>Dry-run plan</summary>
              <JsonView value={plan} />
            </details>
          )}

          {job && (
            <div className="card">
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <h3 style={{ margin: 0 }}>Job <span className="mono">{job.id}</span></h3>
                {statusBadge(job.status)}
              </div>
              {job.error && <div style={{ color: 'var(--err)' }}>{job.error}</div>}
              <div className="kv" style={{ marginTop: 8 }}>
                <span className="k">stage</span><span className="v">{job.stage || ''}</span>
                {job.remoteTaskId && (<><span className="k">remote task</span><span className="v">{job.remoteTaskId}</span></>)}
                <span className="k">created</span><span className="v">{fmtTime(job.createdAt)}</span>
                <span className="k">cost</span><span className="v">{taskCost(job) || '—'}</span>
                {quote && job.billing?.costMicrocredits && quote.microcredits ? (
                  <>
                    <span className="k">vs quote</span>
                    <span className="v">{(((job.billing.costMicrocredits - quote.microcredits) / quote.microcredits) * 100).toFixed(1)}%</span>
                  </>
                ) : null}
              </div>
              {jobSucceeded && (job.result as any)?.text && (
                <>
                  <h3>Result</h3>
                  <pre className="text">{(job.result as any).text}</pre>
                </>
              )}
              {jobSucceeded && (job.assets || []).length > 0 && (
                <>
                  <h3>Assets</h3>
                  <div className="grid">
                    {(job.assets || []).map((id) => (
                      <AssetResultCard key={id} id={id} asset={assetById.get(id)} />
                    ))}
                  </div>
                </>
              )}
              <details>
                <summary>raw job JSON{logPath ? ' · log: ' + logPath : ''}</summary>
                <JsonView value={job} />
              </details>
            </div>
          )}

          {syncResult && (
            <div className="card">
              <h3>Response {syncResult.isError ? statusBadge('failed') : statusBadge('succeeded')}</h3>
              {syncResult.data?.assets && (
                <div className="grid">
                  {(syncResult.data.assets as Asset[]).map((a) => (
                    <AssetResultCard key={a.id} id={a.id} asset={a} />
                  ))}
                </div>
              )}
              {syncResult.data?.text && <pre className="text">{syncResult.data.text}</pre>}
              {syncResult.isError && <div style={{ color: 'var(--err)' }}>{syncResult.data?.error || syncResult.error || syncResult.text}</div>}
              <details>
                <summary>raw response</summary>
                <JsonView value={syncResult.data ?? syncResult} />
              </details>
            </div>
          )}

          {!job && !syncResult && !quote && (
            <div className="card">
              <h3>What runs here</h3>
              <p className="muted">
                Pick a capability and a configured model, fill the form, then <b>Dry run / quote</b> to inspect the outgoing request and the estimated cost
                (from installed price packs) or <b>Run</b> to start a generation job. Background jobs report through the task record —
                asset previews, billing, usage and errors are all on the job.
              </p>
              <p className="muted">
                CLI equivalents: <code>vivat gen image|video|audio|transcription|text …</code> · <code>vivat gen … --dry-run</code> · <code>vivat gen … --max-cost 2.5</code>
              </p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
