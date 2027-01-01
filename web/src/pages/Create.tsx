import { useEffect, useMemo, useState } from 'react';
import {
  TERMINAL,
  assetRef,
  assetURL,
  get,
  post,
  toolCall,
  type Asset,
  type ImageParamDef,
  type Job,
  type ModelEntry,
  type ParamDef,
  type ToolResult,
} from '../api';
import { RefList } from '../components/RefList';
import { errorText, useToast } from '../components/Toast';
import { Icon } from '../ui/icons';
import { useI18n } from '../ui/i18n';
import { Markdown } from '../ui/markdown';

type Cap = 'image' | 'video' | 'audio' | 'transcription' | 'text';

const CAPS: { id: Cap; label: string }[] = [
  { id: 'image', label: '图像' },
  { id: 'video', label: '视频' },
  { id: 'audio', label: '音频' },
  { id: 'transcription', label: '转写' },
  { id: 'text', label: '文本' },
];

const CAP_LABEL: Record<Cap, string> = {
  image: '图像',
  video: '视频',
  audio: '音频',
  transcription: '转写',
  text: '文本',
};

const SAMPLES: Record<Cap, string[]> = {
  image: ['清晨的手冲咖啡，窗边暖光，胶片质感', '雾里的一座山，极简海报构图', '一只戴着宇航头盔的柴犬，3D 卡通风格'],
  video: ['海边日落延时，镜头缓慢推进', '雨夜的城市街角，霓虹倒影', '咖啡液滴落入杯中的慢动作特写'],
  audio: ['温暖安静的女声旁白：欢迎来到 vivat', '轻快的清晨钢琴，三十秒'],
  transcription: [],
  text: ['把这段话润色得更简洁：'],
};

const ASPECTS = ['1:1', '4:3', '3:4', '16:9', '9:16'];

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

interface ResultAsset {
  id: string;
  asset?: Asset;
}

interface ResultItem {
  id: string;
  prompt: string;
  model?: string;
  cap: Cap;
  status: 'running' | 'succeeded' | 'failed' | 'canceled';
  assets?: ResultAsset[];
  text?: string;
  error?: string;
  createdAt: number;
  finishedAt?: number;
}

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
  const { t } = useI18n();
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
              setErr(t('需要 JSON 对象'));
              return;
            }
            setErr('');
            onChange(parsed);
          } catch (ex: any) {
            setErr(ex.message);
          }
        }}
      />
      {err && <span className="create-error">{err}</span>}
    </label>
  );
}

function AspectPicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { t } = useI18n();
  const preset = ASPECTS.includes(value);
  const [custom, setCustom] = useState(preset || !value ? '' : value);
  useEffect(() => {
    setCustom(value && !ASPECTS.includes(value) ? value : '');
  }, [value]);
  return (
    <div className="mini-field">
      <span>{t('比例')}</span>
      <div className="row nowrap gap-sm">
        <div className="aspect-chips" role="group" aria-label={t('画面比例')}>
          {ASPECTS.map((a) => (
            <button
              key={a}
              type="button"
              className={value === a ? 'on' : ''}
              onClick={() => onChange(value === a ? '' : a)}
              title={value === a ? t('{a}（再点一次清除）', { a }) : a}
            >
              {a}
            </button>
          ))}
        </div>
        <input
          className="w-custom"
          value={custom}
          placeholder={t('自定义')}
          onChange={(e) => {
            const v = e.target.value.trim();
            setCustom(v);
            onChange(v);
          }}
        />
      </div>
    </div>
  );
}

function StageAsset({ item }: { item: ResultAsset }) {
  const { t } = useI18n();
  const [a, setA] = useState<Asset | null>(item.asset ?? null);
  const [text, setText] = useState<string | null>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    if (item.asset) {
      setA(item.asset);
      return;
    }
    let cancel = false;
    get('/api/assets/' + encodeURIComponent(item.id))
      .then((r) => !cancel && setA(r.asset as Asset))
      .catch((e) => !cancel && setErr(errorText(e)));
    return () => {
      cancel = true;
    };
  }, [item.id, item.asset]);

  useEffect(() => {
    setText(null);
    if (!a || a.mediaType !== 'text') return;
    let cancel = false;
    fetch(assetURL(a.id))
      .then((r) => r.text())
      .then((t) => !cancel && setText(t))
      .catch(() => {});
    return () => {
      cancel = true;
    };
  }, [a]);

  if (err) return <div className="stage-placeholder">{t('无法读取作品：{err}', { err })}</div>;
  if (!a) return <div className="stage-placeholder">{t('正在载入作品…')}</div>;
  const url = assetURL(a.id);
  switch (a.mediaType) {
    case 'image':
      return <img src={url} alt={a.id} />;
    case 'video':
      return <video src={url} controls playsInline />;
    case 'audio':
      return <audio src={url} controls />;
    case 'text':
      return (
        <div className="stage-prose">
          <Markdown text={text ?? ''} />
        </div>
      );
    default:
      return (
        <div className="stage-placeholder">
          <a href={url} target="_blank" rel="noreferrer">{t('打开文件（{mime}）', { mime: a.mime || a.mediaType })}</a>
        </div>
      );
  }
}

function snakeCase(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2')
    .toLowerCase();
}

function imageParamApplies(p: ImageParamDef, model: string): boolean {
  if (p.enabled === false) return false;
  if (!p.models || p.models.length === 0) return true;
  const bare = model.replace(/^models\//, '');
  return p.models.includes(model) || p.models.includes(bare);
}

const HANDLED_PROTOCOL_PARAMS = new Set([
  'model', 'prompt', 'instructions', 'messages', 'images', 'videos', 'audios', 'subtitles',
  'image_refs', 'video_refs', 'audio_refs', 'srt_refs', 'first_frame_ref', 'last_frame_ref',
  'provideroptions', 'provider_options', 'aspectratio', 'aspect_ratio', 'resolution', 'quality',
  'duration', 'imagecount', 'count', 'generateaudio', 'generate_audio', 'watermark',
  'transcriptformat', 'transcript_format', 'stream', 'tools', 'tool_choice', 'response_format',
]);

function isDynamicProtocolParam(p: ParamDef): boolean {
  if (HANDLED_PROTOCOL_PARAMS.has(p.name.toLowerCase())) return false;
  const arg = (p.arg || '').toLowerCase();
  if (['model', 'prompt', 'image_refs', 'video_refs', 'audio_refs', 'srt_refs', 'provider_options'].includes(arg)) return false;
  const t = (p.type || '').toLowerCase();
  if (p.values && p.values.length > 0) return true;
  return t === 'string' || t === 'number' || t === 'integer' || t === 'boolean';
}

function protoParamTarget(p: ParamDef, protocol: string): { kind: 'extra' | 'provider_options'; ns?: string; key: string } {
  const arg = (p.arg || '').trim();
  if (arg.startsWith('extra.')) return { kind: 'extra', key: arg.slice('extra.'.length) };
  if (arg.startsWith('provider_options.')) {
    const parts = arg.split('.');
    if (parts.length >= 3) return { kind: 'provider_options', ns: parts[1], key: parts.slice(2).join('.') };
  }
  if (arg.startsWith('providerOptions.')) {
    const parts = arg.split('.');
    if (parts.length >= 3) return { kind: 'provider_options', ns: parts[1], key: parts.slice(2).join('.') };
  }
  return { kind: 'provider_options', ns: protocol, key: snakeCase(p.name) };
}

function modelJobStatus(job: Job): ResultItem['status'] {
  const s = (job.status || '').toLowerCase();
  if (s === 'succeeded') return 'succeeded';
  if (s === 'failed' || s === 'interrupted') return 'failed';
  if (s === 'canceled' || s === 'cancelled') return 'canceled';
  return 'running';
}

function refLabel(ref: string): string {
  if (ref.startsWith('asset:')) {
    const id = ref.slice(6);
    return id.length > 16 ? id.slice(0, 16) + '…' : id;
  }
  if (/^https?:\/\//.test(ref)) {
    try {
      return new URL(ref).hostname;
    } catch {
      return ref;
    }
  }
  const parts = ref.split(/[\\/]/);
  return parts[parts.length - 1] || ref;
}

function DynamicField({
  label,
  description,
  type,
  values,
  min,
  max,
  step,
  defaultValue,
  required,
  value,
  onChange,
}: {
  label: string;
  description?: string;
  type?: string;
  values?: any[];
  min?: number;
  max?: number;
  step?: number;
  defaultValue?: any;
  required?: boolean;
  value: any;
  onChange: (v: any) => void;
}) {
  const { t } = useI18n();
  const t2 = (type || '').toLowerCase();
  const defLabel = defaultValue !== undefined && defaultValue !== null ? `${t('默认')} (${String(defaultValue)})` : t('默认');
  if (values && values.length > 0) {
    return (
      <label className="mini-field" title={description || label}>
        <span>
          {t(label)}
          {required ? ' *' : ''}
        </span>
        <select
          value={value === undefined || value === null ? '' : String(value)}
          onChange={(e) => {
            const raw = e.target.value;
            if (raw === '') return onChange(undefined);
            onChange(t2 === 'number' || t2 === 'integer' ? Number(raw) : raw);
          }}
        >
          <option value="">{defLabel}</option>
          {values.map((v) => (
            <option key={String(v)} value={String(v)}>
              {String(v)}
            </option>
          ))}
        </select>
      </label>
    );
  }
  if (t2 === 'boolean') {
    return (
      <label className="mini-field" title={description || label}>
        <span>
          {t(label)}
          {required ? ' *' : ''}
        </span>
        <select
          value={value === undefined ? '' : String(value)}
          onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value === 'true')}
        >
          <option value="">{defLabel}</option>
          <option value="true">{t('是')}</option>
          <option value="false">{t('否')}</option>
        </select>
      </label>
    );
  }
  if (t2 === 'number' || t2 === 'integer') {
    return (
      <label className="mini-field" title={description || label}>
        <span>
          {t(label)}
          {required ? ' *' : ''}
        </span>
        <input
          type="number"
          value={value === undefined || value === null ? '' : value}
          min={min}
          max={max}
          step={step ?? (t2 === 'integer' ? 1 : 'any')}
          placeholder={defaultValue !== undefined && defaultValue !== null ? String(defaultValue) : ''}
          onChange={(e) => onChange(e.target.value === '' ? undefined : Number(e.target.value))}
        />
      </label>
    );
  }
  return (
    <label className="mini-field" title={description || label}>
      <span>
        {t(label)}
        {required ? ' *' : ''}
      </span>
      <input
        value={value === undefined || value === null ? '' : String(value)}
        placeholder={defaultValue !== undefined && defaultValue !== null ? String(defaultValue) : (description || '').slice(0, 80)}
        onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value)}
      />
    </label>
  );
}

export function CreatePage({
  assets,
  refreshAssets,
  pendingRefs,
  consumePendingRefs,
  onGotoSettings,
}: {
  assets: Asset[];
  refreshAssets: () => void;
  pendingRefs: PendingRef[];
  consumePendingRefs: () => void;
  onGotoSettings: () => void;
}) {
  const push = useToast();
  const { t } = useI18n();
  const capLabel = (c: Cap) => t(CAP_LABEL[c]);
  const [cap, setCap] = useState<Cap>('image');
  const [models, setModels] = useState<ModelEntry[]>([]);
  const [modelId, setModelId] = useState('');

  const [prompt, setPrompt] = useState('');
  const [instructions, setInstructions] = useState('');
  const [refs, setRefs] = useState<RefState>(EMPTY_REFS);
  const [refsOpen, setRefsOpen] = useState(false);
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
  const [trace, setTrace] = useState(false);
  const [providerOptions, setProviderOptions] = useState<Record<string, any> | undefined>(undefined);
  const [extra, setExtra] = useState<Record<string, any> | undefined>(undefined);
  const [background, setBackground] = useState(true);
  const [mode, setMode] = useState('');
  const [protoValues, setProtoValues] = useState<Record<string, any>>({});
  const [imageValues, setImageValues] = useState<Record<string, any>>({});

  const [busy, setBusy] = useState(false);
  const [quote, setQuote] = useState('');
  const [error, setError] = useState('');
  const [results, setResults] = useState<ResultItem[]>([]);
  const [activeId, setActiveId] = useState('');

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

  // References handed over from the library page.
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
    setRefsOpen(true);
    push(t('已加入 {n} 个参考', { n: pendingRefs.length }), 'ok');
    consumePendingRefs();
  }, [pendingRefs, consumePendingRefs, push]);

  const model = useMemo(() => models.find((m) => m.id === modelId), [models, modelId]);
  const assetById = useMemo(() => new Map(assets.map((a) => [a.id, a])), [assets]);
  const selectableModes = useMemo(
    () => (model?.modes || []).filter((m) => m.selectable === true || (m.selectable === undefined && !!m.preset)),
    [model],
  );
  const imageParams = useMemo(
    () => (model?.imageParameters || []).filter((p) => imageParamApplies(p, model?.model || '')),
    [model],
  );
  const dynamicParams = useMemo(
    () => (model?.protocolParams || []).filter(isDynamicProtocolParam),
    [model],
  );
  const useDynamicImageParams = cap === 'image' && imageParams.length > 0;
  const refHint = useMemo(() => {
    if (!model) return '';
    const bits: string[] = [];
    if (model.referenceInputs?.length) bits.push(t('参考支持') + ': ' + model.referenceInputs.join(' / '));
    const limits = model.referenceLimits;
    if (limits?.maxImages) bits.push(t('图片') + ` ≤ ${limits.maxImages}`);
    else if (model.inputCaps?.maxImages) bits.push(t('图片') + ` ≤ ${model.inputCaps.maxImages}`);
    if (limits?.maxVideos) bits.push(t('视频') + ` ≤ ${limits.maxVideos}`);
    if (limits?.maxAudios) bits.push(t('音频') + ` ≤ ${limits.maxAudios}`);
    if (limits?.promptMaxChars) bits.push(t('提示词') + ` ≤ ${limits.promptMaxChars}`);
    if (model.limitations?.length) bits.push(...model.limitations);
    return bits.join(' · ');
  }, [model, t]);

  useEffect(() => {
    setMode('');
    setProtoValues({});
    const defaults: Record<string, any> = {};
    for (const p of imageParams) {
      if (p.default !== undefined && p.default !== null) defaults[p.name] = p.default;
    }
    setImageValues(defaults);
  }, [modelId, imageParams]);

  // Restore recent generation tasks so refreshing or returning to the page
  // does not lose the result list and background jobs keep being tracked.
  useEffect(() => {
    let cancelled = false;
    get('/api/tasks?kind=generate&limit=12')
      .then((r) => {
        if (cancelled) return;
        const allowed = new Set(['image', 'video', 'audio', 'transcription', 'text']);
        const list: ResultItem[] = ((r.tasks || []) as Job[])
          .filter((j) => j.kind === 'generate' && allowed.has((j.capability || '').toLowerCase()))
          .slice(0, 12)
          .map((j) => {
            const status = modelJobStatus(j);
            const result = j.result as any;
            return {
              id: j.id,
              prompt: j.prompt || '',
              model: j.model ? `${j.provider ? j.provider + '://' : ''}${j.model}` : undefined,
              cap: (j.capability || 'image') as Cap,
              status,
              assets: (j.assets || []).map((id) => ({ id })),
              text: result?.text || '',
              error: status === 'succeeded' ? '' : j.error || (status === 'canceled' ? t('已取消') : status === 'failed' ? t('生成失败') : ''),
              createdAt: j.createdAt ? new Date(j.createdAt).getTime() : Date.now(),
              finishedAt: j.finishedAt ? new Date(j.finishedAt).getTime() : undefined,
            };
          });
        if (!list.length) return;
        setResults((prev) => (prev.length ? prev : list));
        setActiveId((cur) => cur || list[0].id);
        for (const item of list) {
          for (const ra of item.assets || []) {
            get('/api/assets/' + encodeURIComponent(ra.id))
              .then((res) => {
                if (cancelled) return;
                setResults((prev) =>
                  prev.map((it) =>
                    it.id !== item.id
                      ? it
                      : {
                          ...it,
                          assets: (it.assets || []).map((a) => (a.id === ra.id ? { ...a, asset: res.asset as Asset } : a)),
                        },
                  ),
                );
              })
              .catch(() => {});
          }
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [t]);

  // Poll running background jobs.
  const runningKey = results
    .filter((r) => r.status === 'running' && r.id.startsWith('job_'))
    .map((r) => r.id)
    .join(',');
  useEffect(() => {
    if (!runningKey) return;
    const ids = runningKey.split(',');
    let stopped = false;
    let timer = 0;
    const tick = async () => {
      for (const id of ids) {
        if (stopped) return;
        try {
          const r = await get('/api/tasks/' + encodeURIComponent(id));
          const job = r.task as Job;
          if (!job || !TERMINAL.has(job.status)) continue;
          const idsOut = job.assets || [];
          const metas = await Promise.all(
            idsOut.map((aid) =>
              get('/api/assets/' + encodeURIComponent(aid))
                .then((x) => ({ id: aid, asset: x.asset as Asset }))
                .catch(() => ({ id: aid })),
            ),
          );
          if (stopped) return;
          setResults((prev) =>
            prev.map((it) =>
              it.id !== id
                ? it
                : {
                    ...it,
                    status: job.status === 'succeeded' ? 'succeeded' : job.status === 'canceled' ? 'canceled' : 'failed',
                    assets: metas,
                    text: (job.result as any)?.text || '',
                    error: job.status === 'succeeded' ? '' : job.error || (job.status === 'canceled' ? t('已取消') : t('生成失败')),
                    finishedAt: Date.now(),
                  },
            ),
          );
          if (job.status === 'succeeded') {
            push(t('生成完成'), 'ok');
            refreshAssets();
          } else if (job.status !== 'canceled') {
            push(t('生成失败：{err}', { err: job.error || job.status }), 'err');
          }
        } catch {
          /* keep polling; the next tick retries */
        }
      }
      if (!stopped) timer = window.setTimeout(() => void tick(), 1500);
    };
    timer = window.setTimeout(() => void tick(), 1000);
    return () => {
      stopped = true;
      window.clearTimeout(timer);
    };
  }, [runningKey, refreshAssets, push, t]);

  const buildArgs = (dryRun: boolean): Record<string, any> | null => {
    if (!model) return null;
    const args: Record<string, any> = { capability: cap, provider: model.provider, model: model.model };
    if (prompt.trim()) args.prompt = prompt;
    if (instructions.trim()) args.instructions = instructions;
    for (const key of Object.keys(refs) as (keyof RefState)[]) {
      if (refs[key].length) args[key] = refs[key];
    }
    if (!useDynamicImageParams) {
      if (aspect.trim()) args.aspect_ratio = aspect.trim();
      if (resolution.trim()) args.resolution = resolution.trim();
      if (quality.trim()) args.quality = quality.trim();
      if (duration.trim()) args.duration = Number(duration);
      if (count.trim()) args.count = Number(count);
    }
    if (useDynamicImageParams) {
      const imageParameters: Record<string, any> = {};
      for (const p of imageParams) {
        if (!Object.prototype.hasOwnProperty.call(imageValues, p.name)) continue;
        const v = imageValues[p.name];
        if (v === undefined || v === '') continue;
        imageParameters[p.name] = v;
      }
      if (Object.keys(imageParameters).length) args.image_parameters = imageParameters;
    }
    if (genAudio) args.generate_audio = true;
    if (watermark) args.watermark = true;
    if (transcriptFormat) args.transcript_format = transcriptFormat;
    if (mode.trim()) args.mode = mode.trim();
    if (maxCost.trim()) args.max_cost = Number(maxCost);
    if (idempotency.trim()) args.idempotency_key = idempotency.trim();
    if (timeoutSec.trim()) args.timeout_seconds = Number(timeoutSec);
    if (trace) args.trace = true;
    const mergedOptions: Record<string, any> = providerOptions ? JSON.parse(JSON.stringify(providerOptions)) : {};
    const mergedExtra: Record<string, any> = extra ? JSON.parse(JSON.stringify(extra)) : {};
    for (const p of dynamicParams) {
      if (!Object.prototype.hasOwnProperty.call(protoValues, p.name)) continue;
      const raw = protoValues[p.name];
      if (raw === undefined || raw === '') continue;
      const target = protoParamTarget(p, model.protocol || model.provider);
      if (target.kind === 'extra') {
        mergedExtra[target.key] = raw;
      } else {
        const ns = target.ns || model.protocol || model.provider;
        if (!mergedOptions[ns] || typeof mergedOptions[ns] !== 'object' || Array.isArray(mergedOptions[ns])) mergedOptions[ns] = {};
        mergedOptions[ns][target.key] = raw;
      }
    }
    if (Object.keys(mergedOptions).length) args.provider_options = mergedOptions;
    if (Object.keys(mergedExtra).length) args.extra = mergedExtra;
    if (dryRun) args.dry_run = true;
    else if (background) args.background = true;
    return args;
  };

  const toolError = (r: ToolResult) => (r.data && (r.data.error || r.data.message)) || r.error || r.text || t('请求失败');

  const dryRun = async () => {
    const args = buildArgs(true);
    if (!args) return;
    setBusy(true);
    setQuote('');
    setError('');
    try {
      const r = await toolCall('vivat_generate', args);
      if (r.isError) {
        setQuote(t('无法预估'));
        setError(toolError(r));
      } else {
        const q = r.data?.plan?.quote || null;
        if (q && q.cost) setQuote(t('预估 {cost} {cur}', { cost: q.cost, cur: q.currency || '' }) + (q.status === 'partial' ? t('（部分）') : ''));
        else if (q) setQuote(t('无法估价（{status}）', { status: q.status || 'unpriced' }));
        else setQuote(t('已生成请求计划'));
      }
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const patchResult = (id: string, patch: Partial<ResultItem>) => {
    setResults((prev) => prev.map((it) => (it.id === id ? { ...it, ...patch } : it)));
  };

  const cancelTask = async (id: string) => {
    try {
      await post('/api/tasks/' + encodeURIComponent(id), { action: 'cancel' });
      const r = await get('/api/tasks/' + encodeURIComponent(id));
      const job = r.task as Job | undefined;
      if (job) {
        const status = modelJobStatus(job);
        patchResult(id, {
          status,
          error: status === 'succeeded' ? '' : job.error || (status === 'canceled' ? t('已取消') : status === 'failed' ? t('生成失败') : ''),
          finishedAt: TERMINAL.has(job.status) ? Date.now() : undefined,
        });
      }
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const run = async () => {
    const args = buildArgs(false);
    if (!model || !args) return;
    setBusy(true);
    setError('');
    setQuote('');
    const localId = 'local-' + Date.now();
    const item: ResultItem = {
      id: localId,
      prompt: prompt.trim(),
      model: model.id,
      cap,
      status: 'running',
      createdAt: Date.now(),
    };
    setResults((prev) => [item, ...prev].slice(0, 12));
    setActiveId(localId);
    try {
      const r = await toolCall('vivat_generate', args);
      if (background) {
        if (r.isError) {
          patchResult(localId, { status: 'failed', error: toolError(r), finishedAt: Date.now() });
          push(t('生成失败'), 'err');
          return;
        }
        const j = r.data?.job as Job | undefined;
        if (j?.id) {
          setResults((prev) => prev.map((it) => (it.id === localId ? { ...it, id: j.id } : it)));
          setActiveId((cur) => (cur === localId ? j.id : cur));
        } else {
          const list: Asset[] = r.data?.assets || [];
          patchResult(localId, {
            status: 'succeeded',
            assets: list.map((a) => ({ id: a.id, asset: a })),
            text: r.data?.text || '',
            finishedAt: Date.now(),
          });
          refreshAssets();
        }
      } else {
        if (r.isError) {
          patchResult(localId, { status: 'failed', error: toolError(r), finishedAt: Date.now() });
          push(t('生成失败'), 'err');
          return;
        }
        const list: Asset[] = r.data?.assets || [];
        patchResult(localId, {
          status: 'succeeded',
          assets: list.map((a) => ({ id: a.id, asset: a })),
          text: r.data?.text || '',
          finishedAt: Date.now(),
        });
        push(t('生成完成'), 'ok');
        refreshAssets();
      }
    } catch (e) {
      patchResult(localId, { status: 'failed', error: errorText(e), finishedAt: Date.now() });
      push(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const addRef = (accept: string, ref: string) => {
    setRefs((cur) => {
      const field: keyof RefState =
        accept === 'video' ? 'video_refs' : accept === 'audio' ? 'audio_refs' : accept === 'srt' || accept === 'text' ? 'srt_refs' : 'image_refs';
      if (cur[field].includes(ref)) return cur;
      return { ...cur, [field]: [...cur[field], ref] };
    });
  };

  const removeRef = (field: keyof RefState, ref: string) => {
    setRefs((cur) => ({ ...cur, [field]: cur[field].filter((x) => x !== ref) }));
  };

  const refEntries = (Object.keys(refs) as (keyof RefState)[]).flatMap((field) =>
    refs[field].map((ref) => ({ field, ref })),
  );
  const refCount = refEntries.length;

  const active = results.find((r) => r.id === activeId) || results[0] || null;
  const activeAsset = active?.assets?.[0]?.asset;
  const activeAssetId = active?.assets?.[0]?.id;

  const useResultAsRef = (item: ResultItem) => {
    const a = item.assets?.[0]?.asset;
    if (!a) return;
    const accept = a.mediaType === 'text' ? 'srt' : a.mediaType;
    addRef(accept, assetRef(a.id));
    setRefsOpen(true);
    push(t('已加入参考'), 'ok');
  };

  const copyText = (text: string, label: string) => {
    navigator.clipboard?.writeText(text).then(
      () => push(t('已复制{label}', { label }), 'ok'),
      () => push(t('复制失败'), 'err'),
    );
  };

  const statusText = (item: ResultItem): string => {
    if (item.status === 'running') return t('生成中');
    if (item.status === 'failed') return t('失败');
    if (item.status === 'canceled') return t('已取消');
    const parts: string[] = [];
    if (item.model) parts.push(item.model);
    const a = item.assets?.[0]?.asset;
    if (a) {
      parts.push(t(a.mediaType === 'image' ? '图像' : a.mediaType === 'video' ? '视频' : a.mediaType === 'audio' ? '音频' : '文件'));
      parts.push(fmtBytesShort(a.size));
    }
    if (item.finishedAt && item.createdAt) {
      const s = (item.finishedAt - item.createdAt) / 1000;
      if (s >= 0.5) parts.push(`${s.toFixed(s < 10 ? 1 : 0)}s`);
    }
    return parts.join(' · ');
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1 className="page-title">{t('生成')}</h1>
          <div className="page-sub">{t('写下你想看到的画面、声音或文字。')}</div>
        </div>
      </div>

      <div className="create-grid">
        <div className="create-left">
          <div className="seg" role="tablist" aria-label={t('能力')}>
            {CAPS.map((c) => (
              <button
                key={c.id}
                type="button"
                role="tab"
                aria-selected={cap === c.id}
                className={cap === c.id ? 'active' : ''}
                onClick={() => {
                  setCap(c.id);
                  setQuote('');
                  setError('');
                }}
              >
                {t(c.label)}
              </button>
            ))}
          </div>

          {models.length === 0 ? (
            <div className="panel empty">
              <div className="empty-title">{t('还没有可用于{cap}的模型', { cap: capLabel(cap) })}</div>
              <div className="empty-hint">{t('在设置里添加供应商，或在配置中为这个能力指定一个模型。')}</div>
              <button type="button" className="sm" onClick={onGotoSettings}>{t('去设置')}</button>
            </div>
          ) : (
            <>
              <div className="composer-box">
                <div>
                  <select
                    aria-label={t('模型')}
                    value={modelId}
                    onChange={(e) => {
                      setModelId(e.target.value);
                      setQuote('');
                    }}
                    style={{ height: 28, fontSize: 12, background: 'var(--sunken)', borderColor: 'transparent', borderRadius: 8, color: 'var(--ink-2)' }}
                  >
                    {models.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.id}
                      </option>
                    ))}
                  </select>
                </div>
                {selectableModes.length > 0 && (
                  <div>
                    <select
                      aria-label={t('模式')}
                      value={mode}
                      onChange={(e) => {
                        setMode(e.target.value);
                        setQuote('');
                      }}
                      title={selectableModes.find((m) => m.id === mode)?.description || t('任务模式')}
                      style={{ height: 28, fontSize: 12, background: 'var(--sunken)', borderColor: 'transparent', borderRadius: 8, color: 'var(--ink-2)' }}
                    >
                      <option value="">{t('模式')}{model?.defaultMode ? `（${t('默认')}: ${model.defaultMode}）` : `（${t('默认')}）`}</option>
                      {selectableModes.map((m) => (
                        <option key={m.id} value={m.id}>
                          {m.label ? `${m.label} (${m.id})` : m.id}
                        </option>
                      ))}
                    </select>
                  </div>
                )}

                <textarea
                  className="prompt-area"
                  value={prompt}
                  onChange={(e) => setPrompt(e.target.value)}
                  placeholder={
                    cap === 'image'
                      ? t('描述你想生成的画面…')
                      : cap === 'video'
                        ? t('描述镜头、动作与氛围…')
                        : cap === 'audio'
                          ? t('输入要朗读的文字，或描述想要的音乐…')
                          : cap === 'transcription'
                            ? t('转写会读取下面的音频或视频参考；可以在更多选项里调整输出格式。')
                            : t('写下你想问或想写的内容…')
                  }
                  rows={4}
                />

                <div className="ref-strip">
                  {refEntries.map(({ field, ref }) => {
                    const aid = ref.startsWith('asset:') ? ref.slice(6) : '';
                    const a = aid ? assetById.get(aid) : undefined;
                    return (
                      <span className="ref-chip" key={field + ref} title={ref}>
                        {a?.mediaType === 'image' && <img src={assetURL(a.id)} alt="" />}
                        <span>{refLabel(ref)}</span>
                        <button type="button" onClick={() => removeRef(field, ref)} aria-label={t('移除参考')}>
                          <Icon name="close" size={12} />
                        </button>
                      </span>
                    );
                  })}
                  <button type="button" className="ref-add" onClick={() => setRefsOpen((v) => !v)}>
                    {refCount ? t('＋ 参考（{n}）', { n: refCount }) : t('＋ 参考')}
                  </button>
                </div>

                {refsOpen && (
                  <div className="refs-panel">
                    <div className="ref-block">
                      <span className="ref-block-title">{t('图像参考')}</span>
                      <RefList values={refs.image_refs} onChange={(v) => setRefs({ ...refs, image_refs: v })} assets={assets} accept="image" uploadScope="attachment" />
                    </div>
                    <div className="ref-block">
                      <span className="ref-block-title">{t('视频参考')}</span>
                      <RefList values={refs.video_refs} onChange={(v) => setRefs({ ...refs, video_refs: v })} assets={assets} accept="video" uploadScope="attachment" />
                    </div>
                    <div className="ref-block">
                      <span className="ref-block-title">{t('音频参考')}</span>
                      <RefList values={refs.audio_refs} onChange={(v) => setRefs({ ...refs, audio_refs: v })} assets={assets} accept="audio" uploadScope="attachment" />
                    </div>
                    <div className="ref-block">
                      <span className="ref-block-title">{t('字幕 / 文本参考')}</span>
                      <RefList values={refs.srt_refs} onChange={(v) => setRefs({ ...refs, srt_refs: v })} assets={assets} accept="srt" uploadScope="attachment" />
                    </div>
                    {refHint && <div className="muted small" style={{ marginTop: 6 }}>{refHint}</div>}
                  </div>
                )}

                {useDynamicImageParams && (
                  <div className="composer-params">
                    {imageParams.map((p) => (
                      <DynamicField
                        key={p.name}
                        label={p.label || p.name}
                        description={p.description}
                        type={p.type}
                        values={p.values}
                        min={p.min}
                        max={p.max}
                        step={p.step}
                        defaultValue={p.default}
                        required={p.required}
                        value={imageValues[p.name]}
                        onChange={(v) =>
                          setImageValues((cur) => {
                            const next = { ...cur };
                            if (v === undefined) delete next[p.name];
                            else next[p.name] = v;
                            return next;
                          })
                        }
                      />
                    ))}
                  </div>
                )}
                {(cap === 'video' || (cap === 'image' && !useDynamicImageParams)) && (
                  <div className="composer-params">
                    <AspectPicker value={aspect} onChange={setAspect} />
                    <label className="mini-field">
                      <span>{t('尺寸')}</span>
                      <input className="w-mid" value={resolution} onChange={(e) => setResolution(e.target.value)} placeholder={cap === 'image' ? '1024x1024' : '720p'} />
                    </label>
                    {cap === 'image' ? (
                      <label className="mini-field">
                        <span>{t('数量')}</span>
                        <input className="w-num" type="number" min={1} value={count} onChange={(e) => setCount(e.target.value)} placeholder="1" />
                      </label>
                    ) : (
                      <label className="mini-field">
                        <span>{t('时长（秒）')}</span>
                        <input className="w-num" type="number" min={0} value={duration} onChange={(e) => setDuration(e.target.value)} placeholder="5" />
                      </label>
                    )}
                  </div>
                )}
                {dynamicParams.length > 0 && (
                  <div className="composer-params">
                    {dynamicParams.map((p) => (
                      <DynamicField
                        key={p.name}
                        label={p.name}
                        description={p.description}
                        type={p.type}
                        values={p.values}
                        required={p.required}
                        value={protoValues[p.name]}
                        onChange={(v) =>
                          setProtoValues((cur) => {
                            const next = { ...cur };
                            if (v === undefined) delete next[p.name];
                            else next[p.name] = v;
                            return next;
                          })
                        }
                      />
                    ))}
                  </div>
                )}
                {cap === 'transcription' && (
                  <div className="composer-params">
                    <label className="mini-field">
                      <span>{t('输出格式')}</span>
                      <select value={transcriptFormat} onChange={(e) => setTranscriptFormat(e.target.value)}>
                        <option value="">{t('全部（文本 + SRT）')}</option>
                        <option value="text">{t('仅文本')}</option>
                        <option value="srt">{t('仅 SRT')}</option>
                      </select>
                    </label>
                  </div>
                )}

                <div className="composer-foot">
                  <button type="button" className="link" onClick={dryRun} disabled={busy || !model} title={t('只计算请求与费用，不调用上游')}>
                    {t('预估')}
                  </button>
                  {quote && <span className="quote">{quote}</span>}
                  <span className="spacer" />
                  <button type="button" className="primary" disabled={busy || !model} onClick={run}>
                    {busy ? t('提交中…') : t('生成')}
                  </button>
                </div>
              </div>

              {error && <div className="create-error">{error}</div>}

              <details className="panel" style={{ padding: '12px 14px' }}>
                <summary>{t('更多选项')}</summary>
                <div className="adv" style={{ marginTop: 10 }}>
                  {cap === 'text' && (
                    <label className="field">
                      <span className="lab">{t('系统指令')}</span>
                      <textarea rows={2} value={instructions} onChange={(e) => setInstructions(e.target.value)} placeholder={t('可选')} />
                    </label>
                  )}
                  <div className="adv-grid">
                    {(cap === 'image' || cap === 'video') && (
                      <label className="mini-field">
                        <span>{t('质量')}</span>
                        <input value={quality} onChange={(e) => setQuality(e.target.value)} placeholder="standard / high" />
                      </label>
                    )}
                    <label className="mini-field">
                      <span>{t('预算上限')}</span>
                      <input value={maxCost} onChange={(e) => setMaxCost(e.target.value)} placeholder={t('不限（默认币种）')} />
                    </label>
                    <label className="mini-field">
                      <span>{t('超时（秒）')}</span>
                      <input type="number" value={timeoutSec} onChange={(e) => setTimeoutSec(e.target.value)} placeholder={t('默认')} />
                    </label>
                  </div>
                  <div className="row gap-sm" style={{ gap: 14 }}>
                    <label className="row gap-sm">
                      <input type="checkbox" checked={background} onChange={(e) => setBackground(e.target.checked)} /> {t('后台任务')}
                    </label>
                    <label className="row gap-sm" title={t('记录脱敏后的上游 HTTP Trace，可在任务页点 Trace 查看（含媒体内容）')}>
                      <input type="checkbox" checked={trace} onChange={(e) => setTrace(e.target.checked)} /> {t('记录 Trace')}
                    </label>
                    {cap === 'video' && (
                      <label className="row gap-sm">
                        <input type="checkbox" checked={genAudio} onChange={(e) => setGenAudio(e.target.checked)} /> {t('生成音频')}
                      </label>
                    )}
                    {(cap === 'image' || cap === 'video') && (
                      <label className="row gap-sm">
                        <input type="checkbox" checked={watermark} onChange={(e) => setWatermark(e.target.checked)} /> {t('水印')}
                      </label>
                    )}
                  </div>
                  <JsonObjectArea
                    label={t('provider_options（高级）')}
                    value={providerOptions}
                    onChange={setProviderOptions}
                    placeholder={'{"<protocol-id>": {"<key>": "value"}}'}
                  />
                  <JsonObjectArea label={t('extra（高级）')} value={extra} onChange={setExtra} />
                  <label className="mini-field">
                    <span>{t('幂等键')}</span>
                    <input value={idempotency} onChange={(e) => setIdempotency(e.target.value)} placeholder={t('相同键 + 相同请求会复用已有任务')} />
                  </label>
                </div>
              </details>
            </>
          )}
        </div>

        <div className="stage">
          {!active ? (
            <div className="stage-empty">
              <div className="kicker">{t('{cap} · 第一件作品', { cap: capLabel(cap) })}</div>
              <h2>{t('写下一句话，剩下的交给 vivat。')}</h2>
              <p>{t('写好后按「生成」。你可以随时回来调整参数，或从作品库里挑一个参考。')}</p>
              {(SAMPLES[cap] || []).length > 0 && (
                <div className="sample-prompts">
                  {SAMPLES[cap].map((s) => (
                    <button key={s} type="button" onClick={() => setPrompt(s)}>
                      {t(s)}
                    </button>
                  ))}
                </div>
              )}
            </div>
          ) : (
            <>
              <div className="stage-frame">
                {active.status === 'running' ? (
                  <div className="stage-running">
                    <div className="bar"><i /></div>
                    <span>{t('正在生成…')}</span>
                  </div>
                ) : active.status === 'failed' || active.status === 'canceled' ? (
                  <div className="stage-failed">
                    {active.status === 'canceled' ? t('已取消') : t('生成失败')}
                    {active.error ? `：${active.error}` : ''}
                  </div>
                ) : active.assets && active.assets.length > 0 ? (
                  <StageAsset item={active.assets[0]!} />
                ) : active.text ? (
                  <div className="stage-prose">
                    <Markdown text={active.text} />
                  </div>
                ) : (
                  <div className="stage-placeholder">{t('已完成，但没有返回媒体')}</div>
                )}
              </div>

              <div className="stage-meta">
                <div className="grow">
                  {active.prompt && <div className="stage-prompt">{active.prompt}</div>}
                  <div className="stage-info">{statusText(active)}</div>
                  {active.status === 'succeeded' && (active.assets?.length || 0) > 1 && (
                    <div className="row gap-sm" style={{ marginTop: 6 }}>
                      {active.assets!.map((a, i) => (
                        <a key={a.id} className="btn sm ghost" href={assetURL(a.id)} target="_blank" rel="noreferrer">
                          {t('文件 {i}', { i: i + 1 })}
                        </a>
                      ))}
                    </div>
                  )}
                </div>
                {active.status === 'running' && active.id.startsWith('job_') && (
                  <div className="stage-actions">
                    <button type="button" className="sm ghost" onClick={() => void cancelTask(active.id)}>
                      {t('取消')}
                    </button>
                  </div>
                )}
                {active.status === 'succeeded' && (
                  <div className="stage-actions">
                    {activeAsset && (
                      <button type="button" className="sm" onClick={() => useResultAsRef(active)} title={t('把这个结果加入下一轮的参考')}>
                        {t('用作参考')}
                      </button>
                    )}
                    {activeAssetId && (
                      <a className="btn sm" href={assetURL(activeAssetId)} target="_blank" rel="noreferrer">
                        <Icon name="external" size={13} /> {t('打开')}
                      </a>
                    )}
                    {activeAssetId && (
                      <button type="button" className="sm ghost" onClick={() => copyText(activeAssetId, ` ${t('资产 ID')}`)} title={activeAssetId}>
                        {t('复制 ID')}
                      </button>
                    )}
                  </div>
                )}
              </div>

              {results.length > 1 && (
                <div className="filmstrip" aria-label={t('本次结果')}>
                  {results.map((item) => {
                    const a = item.assets?.[0]?.asset;
                    const id = item.assets?.[0]?.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        className={active && active.id === item.id ? 'active' : ''}
                        onClick={() => setActiveId(item.id)}
                        title={item.prompt || item.id}
                      >
                        {a?.mediaType === 'image' && <img src={assetURL(a.id)} alt="" />}
                        {a?.mediaType === 'video' && <video src={assetURL(a.id)} muted playsInline preload="metadata" />}
                        {!a && id && <span className="fs-icon"><Icon name="image" size={18} /></span>}
                        {!a && !id && (
                          <span className="fs-icon">
                            <Icon name={item.status === 'running' ? 'spark' : item.status === 'failed' ? 'close' : 'text'} size={18} />
                          </span>
                        )}
                      </button>
                    );
                  })}
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function fmtBytesShort(n?: number): string {
  if (!n) return '';
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + ' KB';
  return (n / (1024 * 1024)).toFixed(1) + ' MB';
}
