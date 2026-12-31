// Token bootstrap: `vivat serve` prints /?token=…; keep it in a SameSite
// cookie (so <img>/<video> src requests authenticate) and clean the address bar.
(function bootstrapToken() {
  const params = new URLSearchParams(location.search);
  const t = params.get('token');
  if (!t) return;
  document.cookie = 'vivat_token=' + encodeURIComponent(t) + '; SameSite=Strict; Path=/';
  params.delete('token');
  const q = params.toString();
  history.replaceState(null, '', location.pathname + (q ? '?' + q : '') + location.hash);
})();

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export async function api<T = any>(path: string, opts?: RequestInit): Promise<T> {
  const res = await fetch(path, opts);
  const text = await res.text();
  let data: any = text;
  try {
    data = JSON.parse(text);
  } catch {
    /* non-JSON body */
  }
  if (!res.ok) {
    const msg = (data && typeof data === 'object' && data.error) || res.status + ' ' + text.slice(0, 300);
    throw new ApiError(res.status, String(msg));
  }
  return data as T;
}

export const get = <T = any>(path: string) => api<T>(path);
const jsonBody = (body: unknown): RequestInit => ({
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify(body ?? {}),
});
export const post = <T = any>(path: string, body?: unknown) => api<T>(path, jsonBody(body));
export const put = <T = any>(path: string, body?: unknown) => api<T>(path, { ...jsonBody(body), method: 'PUT' });
export const patch = <T = any>(path: string, body?: unknown) => api<T>(path, { ...jsonBody(body), method: 'PATCH' });
export const del = <T = any>(path: string) => api<T>(path, { method: 'DELETE' });

export const assetURL = (id: string) => '/api/assets/' + encodeURIComponent(id) + '/blob';
export const assetRef = (id: string) => 'asset:' + id;
export const extractAssetId = (ref: string) => (ref.startsWith('asset:') ? ref.slice('asset:'.length) : ref);

export interface ToolResult {
  ok: boolean;
  isError: boolean;
  text: string;
  data?: any;
  blocks?: any[];
  error?: string;
}

export const toolCall = (name: string, args: Record<string, any> = {}) =>
  post<ToolResult>('/api/tool/' + encodeURIComponent(name), { args });

export interface ParamDef {
  name: string;
  type: string;
  required?: boolean;
  description?: string;
  values?: string[];
  mapping?: string;
  arg?: string;
}

export interface ImageParamDef {
  name: string;
  label: string;
  type: string;
  description?: string;
  values?: any[];
  min?: number;
  max?: number;
  step?: number;
  maxLength?: number;
  default?: any;
  required?: boolean;
  pricing?: boolean;
  binding?: string;
  encoding?: string;
  models?: string[];
  enabled?: boolean;
}

export interface ModeDef {
  id: string;
  label?: string;
  description?: string;
  when?: any;
  estimate?: Record<string, string>;
  selectable?: boolean;
  preset?: any;
  constraints?: string[];
}

export interface ReferenceLimits {
  promptMaxChars?: number;
  maxImages?: number;
  maxImageBytes?: number;
  maxVideos?: number;
  maxVideoBytes?: number;
  maxAudios?: number;
  maxAudioBytes?: number;
}

export interface ModelEntry {
  id: string;
  provider: string;
  model: string;
  protocol: string;
  protocolName?: string;
  kind?: string;
  capabilities?: string[];
  requiresPublicUrl?: boolean;
  protocolParams?: ParamDef[];
  imageParameters?: ImageParamDef[];
  modes?: ModeDef[];
  defaultMode?: string;
  referenceInputs?: string[];
  referenceLimits?: ReferenceLimits;
  referenceRoles?: string[];
  audioOperations?: string[];
  inputCaps?: { inputs?: string[]; maxImages?: number };
  limitations?: string[];
  usageSkills?: string[];
}

export interface ToolRow {
  name: string;
  pack: string;
  title?: string;
  description: string;
  source: string;
  bytes: number;
  enabled: boolean;
  inputSchema: any;
  writesConfig?: boolean;
  requires?: string;
  gateReason?: string;
}

export interface Asset {
  id: string;
  mediaType: string;
  mime?: string;
  size: number;
  sha256: string;
  createdAt: string;
  source?: { kind?: string; name?: string; provider?: string; model?: string; jobId?: string };
}

export interface Billing {
  status: string;
  currency?: string;
  cost?: string;
  costMicrocredits?: number;
  mode?: string;
  missing?: string[];
}

export interface Quote {
  status: string;
  currency?: string;
  microcredits?: number;
  cost?: string;
  lowMicrocredits?: number;
  highMicrocredits?: number;
  mode?: string;
  missing?: string[];
}

export interface Job {
  id: string;
  kind: string;
  capability?: string;
  status: string;
  provider?: string;
  protocol?: string;
  model?: string;
  prompt?: string;
  createdAt: string;
  updatedAt?: string;
  finishedAt?: string;
  assets?: string[];
  usage?: Record<string, any>;
  error?: string;
  remoteTaskId?: string;
  stage?: string;
  billing?: Billing;
  quote?: Quote;
  result?: any;
  /** Background export tasks (kind "export") carry their preset and output path. */
  preset?: string;
  out?: string;
  progress?: number;
}

export const TERMINAL = new Set(['succeeded', 'failed', 'canceled', 'interrupted']);

export function taskCost(t: Job): string {
  if (t.billing) {
    if (t.billing.status === 'unpriced') return 'unpriced';
    return (t.billing.cost || '0') + ' ' + (t.billing.currency || '') + (t.billing.status === 'partial' ? ' (partial)' : '');
  }
  if (t.quote) return '~' + (t.quote.cost || '?') + ' ' + (t.quote.currency || '') + ' (' + t.quote.status + ')';
  return '';
}

export function fmtBytes(n: number): string {
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
  if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + ' MB';
  return (n / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
}

export function fmtTime(s?: string): string {
  if (!s) return '';
  const d = new Date(s);
  if (isNaN(d.getTime())) return s;
  return d.toLocaleString();
}
