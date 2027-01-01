import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ApiError, get, post } from '../api';
import { errorText, useToast } from '../components/Toast';
import { Icon } from '../ui/icons';
import { useI18n } from '../ui/i18n';
import { ArcSection, RelationForm, StateForm } from './StoryForms';
import { ShotsPanel } from './ShotsPanel';
import type { ProjectInfo } from '../project/types';

/* ── types ─────────────────────────────────────────────────────────────── */

type Shot = { framing?: string; movement?: string; durationSec?: number; ref?: string };
type Block = {
  id: string;
  kind: string;
  character?: string;
  parenthetical?: string;
  intent?: string;
  text?: string;
  mentions?: string[];
  reveals?: string[];
  shot?: Shot;
};
type Beat = {
  id: string;
  role?: string;
  summary?: string;
  device?: string;
  payoff?: string;
  tags?: string[];
  covers?: string[];
  characters?: string[];
  when?: string[];
  sets?: string[];
  clears?: string[];
  blocks?: Block[];
};
type Scene = {
  id: string;
  intExt?: string;
  location?: string;
  timeOfDay?: string;
  pov?: string;
  storyTime?: string;
  characters?: string[];
  notes?: string;
  goal?: string;
  conflict?: string;
  outcome?: string;
  valueShift?: string;
  targetSeconds?: number;
  beats?: Beat[];
};
type Character = {
  id: string;
  name?: string;
  goal?: string;
  voice?: string;
  notes?: string;
  want?: string;
  need?: string;
  lie?: string;
  truth?: string;
  wound?: string;
};
type CharState = { character: string; at: string; goal?: string; mask?: string; tension?: string };
type ArcDef = { id: string; character: string; from: string; to: string; want?: string; need?: string; lie?: string; truth?: string; turns?: string[] };
type RelationDef = { from: string; to: string; at?: string; kind?: string; stance?: string };
type PovRelation = { to: string; name?: string; at?: string; kind?: string; stance?: string };
type Fact = { id: string; text: string; public?: boolean };
type Flag = { id: string; desc?: string; initial?: boolean };
export type StoryDoc = {
  version: number;
  name?: string;
  form?: string;
  revision?: number;
  characters?: Character[];
  facts?: Fact[];
  flags?: Flag[];
  states?: CharState[];
  arcs?: ArcDef[];
  relations?: RelationDef[];
  ip?: string;
  omits?: string[];
  adds?: string[];
  targetSeconds?: number;
  scenes?: Scene[];
};
type Counts = { characters: number; facts: number; flags: number; scenes: number; beats: number; blocks: number; shots: number };
type Issue = { severity: string; code: string; message: string; scene?: string; beat?: string; block?: string };
type SceneRuntime = { scene: string; seconds: number; pages: number; targetSeconds?: number };
type RuntimeReport = { targetSeconds?: number; totalSeconds: number; pages: number; scenes: SceneRuntime[] };
type CheckReport = {
  ok: boolean;
  name?: string;
  form?: string;
  revision: number;
  characters: number;
  facts: number;
  flags: number;
  kernel?: string;
  scenes: number;
  beats: number;
  blocks: number;
  shots: number;
  errors: number;
  warnings: number;
  runtime?: RuntimeReport;
  issues: Issue[];
};
type SimStep = { scene: string; beat: string; when?: string[]; met: boolean; unmet?: string[]; applied?: string[] };
type SimReport = {
  ok: boolean;
  name?: string;
  revision: number;
  flags: number;
  beats: number;
  reachable: number;
  unreachable: number;
  initial: string[];
  final: string[];
  errors: number;
  warnings: number;
  issues: Issue[];
  steps: SimStep[];
  arcs?: { id: string; character: string; changed: number; total: number; turns: { beat: string; changed: boolean; reasons?: string[] }[] }[];
};
type PovKnow = { fact: string; text: string; public?: boolean; belief?: string; learnedAt?: string; via?: string };
type PovMemory = {
  at: string;
  scene?: string;
  text: string;
  feeling?: string;
  salience?: number;
  distortion?: string;
  event?: string;
  via?: string;
  derived?: boolean;
};
type PovCast = { id: string; name?: string; voice?: string };
type PovBeat = { id: string; role?: string; summary?: string };
type PovSceneCard = {
  id: string;
  intExt?: string;
  location?: string;
  timeOfDay?: string;
  storyTime?: string;
  notes?: string;
  goal?: string;
  conflict?: string;
  outcome?: string;
  valueShift?: string;
  beats?: PovBeat[];
};
type AudienceFact = { fact: string; text: string; at?: string };
type PovArc = { id: string; from: string; to: string; want?: string; need?: string; lie?: string; truth?: string; turns?: string[] };
type PovContext = {
  scene: string;
  character: string;
  name?: string;
  goal?: string;
  voice?: string;
  want?: string;
  need?: string;
  lie?: string;
  truth?: string;
  wound?: string;
  state?: { at: string; goal?: string; mask?: string; tension?: string };
  present?: string[];
  cast?: PovCast[];
  sceneCard?: PovSceneCard;
  knows: PovKnow[];
  learns?: PovKnow[];
  secrets?: PovKnow[];
  audience?: AudienceFact[];
  irony?: AudienceFact[];
  arcs?: PovArc[];
  memories?: PovMemory[];
  relations?: PovRelation[];
};
type DeviceParam = { key: string; label?: string; type?: string; default?: unknown; options?: string[]; min?: number; max?: number };
type Device = {
  id: string;
  version: number;
  category: string;
  label: string;
  when?: string;
  guidance?: string;
  params?: DeviceParam[];
  source?: string;
};
type KernelEvent = {
  id: string;
  title?: string;
  summary?: string;
  storyTime?: string;
  characters?: string[];
  requires?: string[];
  variant?: boolean;
};
type Kernel = {
  version: number;
  name?: string;
  revision?: number;
  characters?: { id: string; name?: string }[];
  facts?: { id: string; text: string; public?: boolean }[];
  events?: KernelEvent[];
};
type ToTimelineResult = {
  path: string;
  duration: number;
  revision: number;
  scenes: number;
  beats: number;
  shots: number;
  cards: number;
  clips: number;
  captions: number;
  markers: number;
};

type Tab = 'doc' | 'shots' | 'pov' | 'check' | 'export' | 'devices' | 'kernel';
export type Tr = (key: string, vars?: Record<string, string | number>) => string;

const ROLES = ['', 'setup', 'develop', 'obstacle', 'complication', 'decision', 'turn', 'reversal', 'reveal', 'payoff', 'hook', 'cliffhanger', 'resolve'];
const KINDS = ['prose', 'action', 'dialogue', 'shot', 'transition', 'note'];
const CSV = (list?: string[]) => (list || []).join(', ');
const splitCSV = (s: string) => s.split(',').map((x) => x.trim()).filter(Boolean);
const kernelPathFor = (p: string) => p.replace(/[\\/]script\.xml$/i, '');
const STORAGE_KEY = 'vivat.story.path';

/* ── block editor ──────────────────────────────────────────────────────── */

function BlockRow({
  block,
  busy,
  tr,
  onSave,
  onDelete,
  onMoveUp,
  onMoveDown,
}: {
  block: Block;
  busy: boolean;
  tr: Tr;
  onSave: (op: Record<string, unknown>) => void;
  onDelete: () => void;
  onMoveUp?: () => void;
  onMoveDown?: () => void;
}) {
  const [text, setText] = useState(block.text || '');
  const [character, setCharacter] = useState(block.character || '');
  const [parenthetical, setParenthetical] = useState(block.parenthetical || '');
  const [intent, setIntent] = useState(block.intent || '');
  const [mentions, setMentions] = useState(CSV(block.mentions));
  const [reveals, setReveals] = useState(CSV(block.reveals));
  const [framing, setFraming] = useState(block.shot?.framing || '');
  const [movement, setMovement] = useState(block.shot?.movement || '');
  const [duration, setDuration] = useState(block.shot?.durationSec ? String(block.shot.durationSec) : '');
  const [ref, setRef] = useState(block.shot?.ref || '');
  useEffect(() => {
    setText(block.text || '');
    setCharacter(block.character || '');
    setParenthetical(block.parenthetical || '');
    setIntent(block.intent || '');
    setMentions(CSV(block.mentions));
    setReveals(CSV(block.reveals));
    setFraming(block.shot?.framing || '');
    setMovement(block.shot?.movement || '');
    setDuration(block.shot?.durationSec ? String(block.shot.durationSec) : '');
    setRef(block.shot?.ref || '');
  }, [block]);

  const save = () => {
    const op: Record<string, unknown> = {
      op: 'update_block',
      block: block.id,
      text,
      mentions: splitCSV(mentions),
      reveals: splitCSV(reveals),
    };
    if (block.kind === 'dialogue') {
      op.character = character;
      op.parenthetical = parenthetical;
      op.intent = intent;
    }
    if (block.kind === 'shot') {
      op.framing = framing;
      op.movement = movement;
      op.ref = ref;
      const d = Number(duration);
      op.durationSec = Number.isFinite(d) && d > 0 ? d : 0;
    }
    onSave(op);
  };

  return (
    <div className="block-row">
      <div className="story-row">
        <span className="badge">{block.kind}</span>
        <span className="mono muted">{block.id}</span>
        {block.kind === 'dialogue' && (
          <input
            style={{ width: 110 }}
            value={character}
            placeholder={tr('角色')}
            onChange={(e) => setCharacter(e.target.value)}
            aria-label={tr('角色')}
          />
        )}
        {block.kind === 'dialogue' && (
          <input
            style={{ width: 110 }}
            value={parenthetical}
            placeholder={tr('括号提示')}
            onChange={(e) => setParenthetical(e.target.value)}
            aria-label={tr('括号提示')}
          />
        )}
        <span className="grow" />
        {onMoveUp && (
          <button type="button" className="sm ghost" disabled={busy} title={tr('上移')} onClick={onMoveUp}>
            ↑
          </button>
        )}
        {onMoveDown && (
          <button type="button" className="sm ghost" disabled={busy} title={tr('下移')} onClick={onMoveDown}>
            ↓
          </button>
        )}
        <button type="button" className="sm" disabled={busy} onClick={save}>
          {tr('保存块')}
        </button>
        <button type="button" className="sm ghost" disabled={busy} title={tr('删除块')} onClick={onDelete}>
          <Icon name="trash" size={14} />
        </button>
      </div>
      {block.kind === 'dialogue' && (
        <label className="story-field" style={{ marginTop: 6 }}>
          {tr('intent（这句台词想拿到什么，潜台词）')}
          <input value={intent} placeholder={tr('如：把话题岔开，试探对方知道多少')} onChange={(e) => setIntent(e.target.value)} />
        </label>
      )}
      {block.kind === 'shot' && (
        <div className="story-grid" style={{ marginTop: 6 }}>
          <label className="story-field">
            {tr('景别')}
            <input value={framing} onChange={(e) => setFraming(e.target.value)} />
          </label>
          <label className="story-field">
            {tr('运镜')}
            <input value={movement} onChange={(e) => setMovement(e.target.value)} />
          </label>
          <label className="story-field">
            {tr('时长（秒）')}
            <input type="number" step="0.1" min="0" value={duration} onChange={(e) => setDuration(e.target.value)} />
          </label>
          <label className="story-field">
            {tr('素材引用（asset:<id> 或路径）')}
            <input value={ref} onChange={(e) => setRef(e.target.value)} />
          </label>
        </div>
      )}
      <textarea
        style={{ marginTop: 6, width: '100%' }}
        rows={Math.min(5, Math.max(1, Math.ceil(text.length / 60)))}
        value={text}
        placeholder={tr('正文…')}
        onChange={(e) => setText(e.target.value)}
      />
      <div className="story-grid" style={{ marginTop: 6 }}>
        <label className="story-field">
          {tr('mentions（事实 id，逗号分隔）')}
          <input value={mentions} onChange={(e) => setMentions(e.target.value)} placeholder="fact:betray" />
        </label>
        <label className="story-field">
          {tr('reveals（揭示的事实 id）')}
          <input value={reveals} onChange={(e) => setReveals(e.target.value)} />
        </label>
      </div>
    </div>
  );
}

/* ── virtualized scene tree ────────────────────────────────────────────── */

const TREE_SCENE_H = 34;
const TREE_BEAT_H = 28;
const TREE_OVERSCAN = 320;

type TreeRow =
  | { key: string; type: 'scene'; sceneId: string; sceneIdx: number }
  | { key: string; type: 'beat'; sceneId: string; beatId: string; sceneIdx: number; beatIdx: number };

/**
 * The scene/beat tree as a fixed-row-height virtual list: only the rows inside
 * the viewport (± overscan) are in the DOM, so a 5000-scene document renders a
 * few dozen rows instead of tens of thousands of buttons.
 */
function SceneTreeList({
  scenes,
  currentSceneId,
  currentBeatId,
  busy,
  tr,
  onSelectScene,
  onSelectBeat,
  onMoveScene,
}: {
  scenes: Scene[];
  currentSceneId: string;
  currentBeatId: string;
  busy: boolean;
  tr: Tr;
  onSelectScene: (id: string) => void;
  onSelectBeat: (sceneId: string, beatId: string) => void;
  onMoveScene: (index: number, dir: -1 | 1) => void;
}) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewH, setViewH] = useState(480);

  const rows = useMemo(() => {
    const out: TreeRow[] = [];
    scenes.forEach((sc, si) => {
      out.push({ key: `s:${sc.id}`, type: 'scene', sceneId: sc.id, sceneIdx: si });
      (sc.beats || []).forEach((b, bi) => {
        out.push({ key: `b:${b.id}`, type: 'beat', sceneId: sc.id, beatId: b.id, sceneIdx: si, beatIdx: bi });
      });
    });
    return out;
  }, [scenes]);

  const offsets = useMemo(() => {
    const off = new Array<number>(rows.length + 1);
    let y = 0;
    for (let i = 0; i < rows.length; i++) {
      off[i] = y;
      y += rows[i].type === 'scene' ? TREE_SCENE_H : TREE_BEAT_H;
    }
    off[rows.length] = y;
    return off;
  }, [rows]);
  const total = offsets[rows.length] || 0;

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const measure = () => setViewH(el.clientHeight || 480);
    measure();
    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(measure);
      ro.observe(el);
      return () => ro.disconnect();
    }
    return undefined;
  }, []);

  // Keep the selected row in view when the selection changes.
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    let idx = rows.findIndex((r) => r.type === 'beat' && r.sceneId === currentSceneId && r.beatId === currentBeatId);
    if (idx < 0) idx = rows.findIndex((r) => r.type === 'scene' && r.sceneId === currentSceneId);
    if (idx < 0) return;
    const top = offsets[idx];
    const h = rows[idx].type === 'scene' ? TREE_SCENE_H : TREE_BEAT_H;
    const view = el.clientHeight || viewH;
    if (top < el.scrollTop) el.scrollTop = top;
    else if (top + h > el.scrollTop + view) el.scrollTop = top + h - view;
  }, [currentSceneId, currentBeatId, rows, offsets, viewH]);

  const firstVisible = (y: number) => {
    let lo = 0;
    let hi = rows.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (offsets[mid + 1] <= y) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  };
  const start = Math.max(0, firstVisible(Math.max(0, scrollTop - TREE_OVERSCAN)));
  const end = Math.min(rows.length, firstVisible(scrollTop + viewH + TREE_OVERSCAN) + 1);
  const visible = rows.slice(start, end);

  return (
    <div
      ref={containerRef}
      className="story-tree-list"
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
      role="tree"
      aria-label={tr('场景与节拍')}
    >
      <div style={{ height: total, position: 'relative' }}>
        {visible.map((r, i) => {
          const idx = start + i;
          const top = offsets[idx];
          if (r.type === 'scene') {
            const sc = scenes[r.sceneIdx];
            return (
              <div
                key={r.key}
                style={{ position: 'absolute', top, left: 0, right: 0, height: TREE_SCENE_H, display: 'flex', gap: 4, alignItems: 'stretch' }}
              >
                <button
                  type="button"
                  className={`story-scene-btn${currentSceneId === sc.id ? ' active' : ''}`}
                  style={{ flex: 1, minWidth: 0, height: '100%' }}
                  onClick={() => onSelectScene(sc.id)}
                  title={`${sc.id} ${sc.location || ''}`}
                >
                  <span className="mono">{sc.id}</span>
                  <span className="story-scene-title">
                    {(sc.intExt || '') + ' ' + (sc.location || '') + (sc.timeOfDay ? ' · ' + sc.timeOfDay : '')}
                  </span>
                  {sc.pov && <span className="badge">POV {sc.pov}</span>}
                  {(sc.goal || sc.conflict || sc.outcome) && <span className="badge" title={tr('场卡')}>{tr('场卡')}</span>}
                </button>
                <button
                  type="button"
                  className="sm ghost"
                  disabled={busy || r.sceneIdx === 0}
                  title={tr('上移')}
                  onClick={() => onMoveScene(r.sceneIdx, -1)}
                >
                  ↑
                </button>
                <button
                  type="button"
                  className="sm ghost"
                  disabled={busy || r.sceneIdx === scenes.length - 1}
                  title={tr('下移')}
                  onClick={() => onMoveScene(r.sceneIdx, 1)}
                >
                  ↓
                </button>
              </div>
            );
          }
          const beat = (scenes[r.sceneIdx].beats || [])[r.beatIdx];
          return (
            <div
              key={r.key}
              style={{ position: 'absolute', top, left: 0, right: 0, height: TREE_BEAT_H, display: 'flex', alignItems: 'stretch' }}
            >
              <button
                type="button"
                className={`story-beat-btn${currentBeatId === beat.id ? ' active' : ''}`}
                style={{ height: '100%' }}
                onClick={() => onSelectBeat(r.sceneId, beat.id)}
              >
                <span className="mono">{beat.id}</span>
                {beat.role && <span className="badge">{beat.role}</span>}
                <span className="story-beat-title">{beat.summary || ''}</span>
              </button>
            </div>
          );
        })}
      </div>
    </div>
  );
}

/* ── story page ────────────────────────────────────────────────────────── */

export function StoryPage() {
  const { t } = useI18n();
  const toast = useToast();
  const [projects, setProjects] = useState<ProjectInfo[]>([]);
  const [projectRef, setProjectRef] = useState('');
  const [storyRef, setStoryRef] = useState('');
  const [pathInput, setPathInput] = useState('');
  const [path, setPath] = useState('');
  const [doc, setDoc] = useState<StoryDoc | null>(null);
  const [counts, setCounts] = useState<Counts | null>(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [tab, setTab] = useState<Tab>('doc');
  const [sceneId, setSceneId] = useState('');
  const [beatId, setBeatId] = useState('');

  const [pov, setPov] = useState<PovContext | null>(null);
  const [povChar, setPovChar] = useState('');
  const [povErr, setPovErr] = useState('');

  const [check, setCheck] = useState<CheckReport | null>(null);
  const [sim, setSim] = useState<SimReport | null>(null);

  const [exportForm, setExportForm] = useState('script');
  const [exportText, setExportText] = useState('');
  const [tlOut, setTlOut] = useState('');
  const [tlRefs, setTlRefs] = useState('auto');
  const [tlResult, setTlResult] = useState<ToTimelineResult | null>(null);
  const [reprojTimeline, setReprojTimeline] = useState('');
  const [reprojForce, setReprojForce] = useState(false);
  const [reprojResult, setReprojResult] = useState<any>(null);

  const [devices, setDevices] = useState<Device[]>([]);
  const [deviceId, setDeviceId] = useState('');
  const [deviceParams, setDeviceParams] = useState<Record<string, string>>({});
  const [instScene, setInstScene] = useState('');

  const [kernel, setKernel] = useState<Kernel | null>(null);
  const [kernelCheck, setKernelCheck] = useState<CheckReport | null>(null);
  const [kernelErr, setKernelErr] = useState('');
  const [docTarget, setDocTarget] = useState('');

  useEffect(() => {
    setDocTarget(doc?.targetSeconds ? String(doc.targetSeconds) : '');
  }, [doc?.targetSeconds, doc?.revision]);

  const scenes = doc?.scenes || [];
  const scene = scenes.find((s) => s.id === sceneId) || scenes[0];
  const beats = scene?.beats || [];
  const beat = beats.find((b) => b.id === beatId) || beats[0];

  const load = useCallback(
    async (target?: string, keep?: { scene?: string; beat?: string }) => {
      const p = (target ?? pathInput).trim();
      if (!p) return;
      setLoading(true);
      setErr('');
      try {
        const r = await get(`/api/story/doc?path=${encodeURIComponent(p)}`);
        const d: StoryDoc = r.document;
        setDoc(d);
        setCounts(r.counts || null);
        setPath(r.path || p);
        setTlOut((cur) => cur || d.name || '');
        try {
          localStorage.setItem(STORAGE_KEY, p);
        } catch {
          /* ignore */
        }
        const nextScene = keep?.scene || sceneId || d.scenes?.[0]?.id || '';
        const sc = d.scenes?.find((s) => s.id === nextScene) || d.scenes?.[0];
        setSceneId(sc?.id || '');
        const nextBeat = keep?.beat || beatId || sc?.beats?.[0]?.id || '';
        const bt = sc?.beats?.find((b) => b.id === nextBeat) || sc?.beats?.[0];
        setBeatId(bt?.id || '');
        setCheck(null);
        setSim(null);
        setPov(null);
        setExportText('');
        setKernel(null);
        setKernelCheck(null);
        setKernelErr('');
      } catch (e) {
        setErr(errorText(e));
        setDoc(null);
      } finally {
        setLoading(false);
      }
    },
    [pathInput, sceneId, beatId],
  );

  const selectedProject = useMemo(
    () => projects.find((p) => p.name === projectRef || p.id === projectRef) || null,
    [projects, projectRef],
  );
  const projectStories = selectedProject?.stories || [];
  const projectTimelines = selectedProject?.timelines || [];

  useEffect(() => {
    if (projectTimelines.length === 0) {
      setReprojTimeline('');
      return;
    }
    setReprojTimeline((cur) => {
      if (cur && projectTimelines.some((tl) => tl.id === cur)) return cur;
      const linked = projectTimelines.find((tl) => storyRef && tl.storyId === storyRef);
      return (linked || projectTimelines[0]).id;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedProject, storyRef]);

  const loadProjects = useCallback(async () => {
    try {
      const r = await get<{ projects: ProjectInfo[] }>('/api/projects');
      setProjects(r.projects || []);
    } catch {
      setProjects([]);
    }
  }, []);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useEffect(() => {
    if (projectRef || projects.length === 0) return;
    let savedProject = '';
    try {
      savedProject = localStorage.getItem('vivat.story.project') || '';
    } catch {
      savedProject = '';
    }
    const pick = projects.find((p) => p.name === savedProject) || projects.find((p) => (p.stories || []).length > 0) || projects[0];
    if (pick) {
      setProjectRef(pick.name);
      const stories = pick.stories || [];
      if (stories.length > 0) {
        setStoryRef(stories[0].id);
        setPathInput(stories[0].path);
        void load(stories[0].path);
      }
    }
  }, [projects, projectRef, load]);

  const selectProject = (name: string) => {
    setProjectRef(name);
    setStoryRef('');
    setDoc(null);
    setPath('');
    setErr('');
    try {
      localStorage.setItem('vivat.story.project', name);
    } catch {
      /* ignore */
    }
    const p = projects.find((x) => x.name === name);
    const stories = p?.stories || [];
    if (stories.length > 0) {
      setStoryRef(stories[0].id);
      setPathInput(stories[0].path);
      void load(stories[0].path);
    }
  };

  const selectStory = (id: string) => {
    setStoryRef(id);
    const story = projectStories.find((st) => st.id === id);
    if (story) {
      setPathInput(story.path);
      void load(story.path);
    }
  };

  useEffect(() => {
    if (!scene) return;
    setInstScene((cur) => cur || scene.id);
  }, [scene]);

  useEffect(() => {
    if (tab === 'pov' && scene) void refreshPov(scene.id, povChar);
    if (tab === 'devices') void refreshDevices();
    if (tab === 'kernel' && path) void refreshKernel();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, sceneId]);

  const applyOps = useCallback(
    async (ops: Record<string, unknown>[], okMsg: string, select?: { scene?: string; beat?: string }) => {
      if (!doc || !path) return;
      setBusy(true);
      try {
        await post('/api/story/apply', { path, ops, expected_revision: doc.revision ?? 0 });
        toast(okMsg, 'ok');
        await load(path, select);
      } catch (e) {
        if (e instanceof ApiError && e.status === 409) {
          toast(t('版本冲突（revision 已变化），已刷新，请重试'), 'err');
          await load(path);
        } else {
          toast(errorText(e), 'err');
        }
      } finally {
        setBusy(false);
      }
    },
    [doc, path, load, toast, t],
  );

  const moveScene = useCallback(
    (index: number, dir: -1 | 1) => {
      const sc = scenes[index];
      const target = index + dir;
      if (!sc || target < 0 || target >= scenes.length) return;
      void applyOps([{ op: 'move_scene', scene: sc.id, index: target }], t('已移动场景'), { scene: sc.id });
    },
    [scenes, applyOps, t],
  );

  const moveBeat = useCallback(
    (sceneId: string, index: number, dir: -1 | 1) => {
      const sc = scenes.find((x) => x.id === sceneId);
      const b = sc?.beats?.[index];
      const target = index + dir;
      if (!sc || !b || !sc.beats || target < 0 || target >= sc.beats.length) return;
      void applyOps([{ op: 'move_beat', beat: b.id, scene: sc.id, index: target }], t('已移动节拍'), { scene: sc.id, beat: b.id });
    },
    [scenes, applyOps, t],
  );

  const moveBlock = useCallback(
    (sc: Scene, b: Beat, index: number, dir: -1 | 1) => {
      const blk = (b.blocks || [])[index];
      const target = index + dir;
      if (!blk || !b.blocks || target < 0 || target >= b.blocks.length) return;
      void applyOps([{ op: 'move_block', block: blk.id, beat: b.id, index: target }], t('已移动块'), { scene: sc.id, beat: b.id });
    },
    [applyOps, t],
  );

  const createStory = async () => {
    if (!projectRef) {
      toast(t('请先选择项目'), 'err');
      return;
    }
    const name = window.prompt(t('新故事名称（留空自动命名）'), '') ?? '';
    setBusy(true);
    try {
      const r = await post<{ ok: boolean; story?: { id: string; name: string; path: string } }>('/api/project/story/create', {
        project: projectRef, name: name.trim(),
      });
      toast(t('已创建故事文档'), 'ok');
      await loadProjects();
      if (r.story) {
        setStoryRef(r.story.id);
        setPathInput(r.story.path);
        await load(r.story.path);
      }
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const refreshPov = async (sceneArg?: string, characterArg?: string) => {
    if (!path || !doc) return;
    const sid = sceneArg || scene?.id;
    if (!sid) return;
    setPovErr('');
    try {
      const c = characterArg || povChar || '';
      const r = await get(`/api/story/pov?path=${encodeURIComponent(path)}&scene=${encodeURIComponent(sid)}${c ? `&character=${encodeURIComponent(c)}` : ''}`);
      setPov(r.context as PovContext);
    } catch (e) {
      setPovErr(errorText(e));
      setPov(null);
    }
  };

  const runCheck = async () => {
    if (!path) return;
    setBusy(true);
    try {
      const r = await get<CheckReport>(`/api/story/check?path=${encodeURIComponent(path)}&runtime_scenes=1`);
      setCheck(r);
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const runSim = async () => {
    if (!path) return;
    setBusy(true);
    try {
      const r = await get<SimReport>(`/api/story/simulate?path=${encodeURIComponent(path)}`);
      setSim(r);
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const runExport = async (form?: string) => {
    if (!path) return;
    const f = form || exportForm;
    try {
      const r = await get(`/api/story/export?path=${encodeURIComponent(path)}&form=${encodeURIComponent(f)}`);
      setExportText(r.content || '');
    } catch (e) {
      toast(errorText(e), 'err');
    }
  };

  const runToTimeline = async () => {
    if (!projectRef || !storyRef || !tlOut.trim()) return;
    setBusy(true);
    try {
      const r = await post('/api/story/to-timeline', {
        project: projectRef,
        story: storyRef,
        name: tlOut.trim(),
        refs: tlRefs,
      });
      setTlResult(r.result as ToTimelineResult);
      toast(t('已投影为项目时间线'), 'ok');
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const runReproject = async () => {
    if (!projectRef || !storyRef || !reprojTimeline) return;
    setBusy(true);
    try {
      const r = await post('/api/story/reproject', {
        project: projectRef,
        timeline: reprojTimeline,
        story: storyRef,
        refs: tlRefs,
        force: reprojForce,
      });
      setReprojResult(r);
      if (r.skipped) toast(t('时间线已是最新故事版本（勾选强制可重新投影）'), 'ok');
      else toast(t('已重投影时间线 {name}', { name: r.timeline?.name || reprojTimeline }), 'ok');
      await loadProjects();
    } catch (e) {
      toast(errorText(e), 'err');
    } finally {
      setBusy(false);
    }
  };

  const refreshDevices = async () => {
    try {
      const r = await get('/api/story/devices');
      const list: Device[] = r.devices || [];
      setDevices(list);
      if (!deviceId && list.length) {
        const first = list[0];
        setDeviceId(first.id);
        setDeviceParams(defaultParams(first));
      }
    } catch (e) {
      toast(errorText(e), 'err');
    }
  };

  const refreshKernel = async () => {
    if (!path) return;
    setKernelErr('');
    try {
      const r = await get(`/api/story/kernel?path=${encodeURIComponent(kernelPathFor(path))}`);
      setKernel(r.kernel as Kernel);
    } catch (e) {
      setKernel(null);
      setKernelErr(errorText(e));
    }
  };

  const runKernelCheck = async () => {
    if (!path) return;
    try {
      const r = await get<CheckReport>(`/api/story/kernel/check?path=${encodeURIComponent(kernelPathFor(path))}`);
      setKernelCheck(r);
    } catch (e) {
      toast(errorText(e), 'err');
    }
  };

  const selectScene = (id: string) => {
    setSceneId(id);
    const sc = scenes.find((s) => s.id === id);
    setBeatId(sc?.beats?.[0]?.id || '');
    setPov(null);
    setPovChar('');
  };

  const selectDevice = (id: string) => {
    const dev = devices.find((d) => d.id === id);
    setDeviceId(id);
    setDeviceParams(dev ? defaultParams(dev) : {});
  };

  const selectedDevice = useMemo(() => devices.find((d) => d.id === deviceId), [devices, deviceId]);
  const sceneChoices = scenes.map((s) => s.id);
  const characterChoices = useMemo(() => {
    const ids = new Set<string>();
    (doc?.characters || []).forEach((c) => ids.add(c.id));
    (scene?.characters || []).forEach((c) => ids.add(c));
    if (scene?.pov) ids.add(scene.pov);
    return Array.from(ids);
  }, [doc, scene]);

  return (
    <div className="page story-page">
      <div className="page-head">
        <div>
          <div className="page-title">{doc?.name || t('故事')}</div>
          <div className="page-sub">
            {doc
              ? `${t('剧本/故事文档（script.xml）')} · revision ${doc.revision ?? 0} · ${counts?.scenes ?? 0} ${t('场')} · ${counts?.beats ?? 0} ${t('节拍')} · ${counts?.blocks ?? 0} ${t('块')}${counts?.flags ? ` · ${counts.flags} flags` : ''}`
              : t('编辑故事/剧本：场景 → 节拍 → 块（prose/action/dialogue/shot），POV 过滤、检查、装置与时间线投影')}
          </div>
        </div>
        <div className="page-actions">
          <select value={projectRef} onChange={(e) => selectProject(e.target.value)} aria-label={t('项目')} style={{ minWidth: 140 }}>
            <option value="">{t('选择项目…')}</option>
            {projects.map((p) => (
              <option key={p.id || p.name} value={p.name}>{p.name}</option>
            ))}
          </select>
          <select value={storyRef} onChange={(e) => selectStory(e.target.value)} disabled={!projectRef} aria-label={t('故事')} style={{ minWidth: 160 }}>
            <option value="">{projectStories.length ? t('选择故事…') : t('项目里还没有故事')}</option>
            {projectStories.map((st) => (
              <option key={st.id} value={st.id}>{st.name}</option>
            ))}
          </select>
          <button type="button" className="primary" disabled={loading || busy || !projectRef} onClick={() => void createStory()}>
            {t('新建故事')}
          </button>
          <button type="button" className="ghost" disabled={!doc || loading} title={t('刷新')} onClick={() => void load(path)}>
            <Icon name="refresh" size={15} />
          </button>
        </div>
      </div>

      {err && (
        <div className="panel" style={{ marginBottom: 10 }}>
          <div className="mono" style={{ color: 'var(--err)' }}>{err}</div>
          <div className="field-hint">{t('请选择项目后新建故事；故事位于项目 stories/<id>/script.xml，随项目同步。')}</div>
        </div>
      )}

      {!doc && !err && (
        <div className="empty">
          <div className="empty-title">{t('还没有打开故事文档')}</div>
          <div className="empty-hint">{t('选择项目和故事，或点击「新建故事」在项目中创建。')}</div>
        </div>
      )}

      {doc && (
        <div className="story-layout">
          <aside className="story-tree">
            <div className="story-row">
              <span className="badge brand">{doc.form || 'script'}</span>
              <span className="muted mono">rev {doc.revision ?? 0}</span>
            </div>
            <SceneTreeList
              scenes={scenes}
              currentSceneId={scene?.id || ''}
              currentBeatId={beat?.id || ''}
              busy={busy}
              tr={t}
              onSelectScene={selectScene}
              onSelectBeat={(sid, bid) => {
                setSceneId(sid);
                setBeatId(bid);
              }}
              onMoveScene={moveScene}
            />
            <AddSceneForm busy={busy} tr={t} onAdd={(op) => void applyOps([op], t('已添加场景'))} />
          </aside>

          <section className="story-main">
            <div className="story-tabs">
              <span className="seg">
                {(
                  [
                    ['doc', '剧本'],
                    ['shots', '镜头'],
                    ['pov', 'POV'],
                    ['check', '检查'],
                    ['export', '导出/投影'],
                    ['devices', '装置'],
                    ['kernel', 'IP 内核'],
                  ] as [Tab, string][]
                ).map(([id, label]) => (
                  <button key={id} type="button" className={tab === id ? 'active' : ''} onClick={() => setTab(id)}>
                    {t(label)}
                  </button>
                ))}
              </span>
            </div>

            {tab === 'doc' && scene && (
              <div className="story-panel">
                <div className="story-row" style={{ marginBottom: 8 }}>
                  <label className="story-field" style={{ flexDirection: 'row', alignItems: 'center', gap: 6 }}>
                    <span className="muted">{t('整集目标时长（秒，0=不设）')}</span>
                    <input type="number" min="0" step="1" style={{ width: 90 }} value={docTarget} onChange={(e) => setDocTarget(e.target.value)} />
                  </label>
                  <button
                    type="button"
                    className="sm"
                    disabled={busy}
                    onClick={() => void applyOps([{ op: 'set_meta', targetSeconds: Number(docTarget) > 0 ? Number(docTarget) : 0 }], t('已保存节奏目标'))}
                  >
                    {t('保存目标')}
                  </button>
                  <span className="field-hint">{t('设了整集目标后，检查会校验估算时长、开场钩子与结尾钩子。')}</span>
                </div>
                <SceneForm
                  key={scene.id}
                  scene={scene}
                  busy={busy}
                  tr={t}
                  onSave={(op) => void applyOps([op], t('已保存场景'), { scene: scene.id })}
                  onDelete={() => {
                    if (window.confirm(t('删除场景 {id} 及其节拍？', { id: scene.id }))) {
                      void applyOps([{ op: 'remove_scene', scene: scene.id }], t('已删除场景'));
                    }
                  }}
                />

                {beats.map((b, bIdx) => (
                  <div key={b.id} className={`beat-card${beat?.id === b.id ? ' active' : ''}`} onClick={() => setBeatId(b.id)}>
                    <BeatHeader
                      beat={b}
                      busy={busy}
                      tr={t}
                      onSave={(op) => void applyOps([op], t('已保存节拍'), { scene: scene.id, beat: b.id })}
                      onDelete={() => {
                        if (window.confirm(t('删除节拍 {id}？', { id: b.id }))) {
                          void applyOps([{ op: 'remove_beat', beat: b.id }], t('已删除节拍'), { scene: scene.id });
                        }
                      }}
                      onMoveUp={bIdx > 0 ? () => moveBeat(scene.id, bIdx, -1) : undefined}
                      onMoveDown={bIdx < beats.length - 1 ? () => moveBeat(scene.id, bIdx, 1) : undefined}
                    />
                    {(b.blocks || []).map((blk, kIdx) => (
                      <BlockRow
                        key={blk.id}
                        block={blk}
                        busy={busy}
                        tr={t}
                        onSave={(op) => void applyOps([op], t('已保存块'), { scene: scene.id, beat: b.id })}
                        onDelete={() => void applyOps([{ op: 'remove_block', block: blk.id }], t('已删除块'), { scene: scene.id, beat: b.id })}
                        onMoveUp={kIdx > 0 ? () => moveBlock(scene, b, kIdx, -1) : undefined}
                        onMoveDown={kIdx < (b.blocks || []).length - 1 ? () => moveBlock(scene, b, kIdx, 1) : undefined}
                      />
                    ))}
                    <AddBlockForm
                      key={`add-${b.id}`}
                      busy={busy}
                      tr={t}
                      onAdd={(op) => void applyOps([{ ...op, beat: b.id }], t('已添加块'), { scene: scene.id, beat: b.id })}
                    />
                  </div>
                ))}
                {beats.length === 0 && <div className="field-hint" style={{ marginTop: 8 }}>{t('这个场景还没有节拍。')}</div>}
                <AddBeatForm busy={busy} tr={t} onAdd={(op) => void applyOps([{ ...op, scene: scene.id }], t('已添加节拍'), { scene: scene.id })} />
              </div>
            )}

            {tab === 'shots' && path && <ShotsPanel path={path} revision={doc?.revision ?? 0} />}

            {tab === 'pov' && scene && (
              <div className="story-panel">
                <div className="story-row">
                  <label className="story-field">
                    {t('场景')}
                    <select value={scene.id} onChange={(e) => selectScene(e.target.value)}>
                      {sceneChoices.map((id) => (
                        <option key={id} value={id}>
                          {id}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="story-field">
                    {t('角色（默认场景 POV）')}
                    <select value={povChar} onChange={(e) => setPovChar(e.target.value)}>
                      <option value="">{t('场景 POV') + (scene.pov ? ` (${scene.pov})` : '')}</option>
                      {characterChoices.map((id) => (
                        <option key={id} value={id}>
                          {id}
                        </option>
                      ))}
                    </select>
                  </label>
                  <button type="button" className="primary" style={{ alignSelf: 'flex-end' }} onClick={() => void refreshPov(scene.id, povChar)}>
                    {t('取 POV 包')}
                  </button>
                </div>
                <div className="field-hint" style={{ marginTop: 6 }}>
                  {t('POV 包是写作现场简报：场景卡（目标/冲突/结果/节拍）、在场者、已知与本场学到、红线（还不能知道的事）、观众已知与戏剧反讽、记忆、关系、状态与弧光。')}
                </div>
                {povErr && <div style={{ color: 'var(--err)', marginTop: 8 }}>{povErr}</div>}
                {pov && (
                  <div style={{ marginTop: 10 }}>
                    <div className="story-row">
                      <span className="badge brand">POV {pov.character}</span>
                      {pov.name && <span>{pov.name}</span>}
                      {pov.present && pov.present.length > 0 && <span className="muted">{t('在场')}：{pov.present.join(', ')}</span>}
                    </div>
                    {pov.sceneCard && (
                      <div style={{ marginTop: 6 }}>
                        <b>{t('场景卡')}</b>
                        <span className="muted">
                          {' '}
                          {[pov.sceneCard.intExt, pov.sceneCard.location, pov.sceneCard.timeOfDay, pov.sceneCard.storyTime, pov.sceneCard.notes]
                            .filter(Boolean)
                            .join(' · ')}
                        </span>
                        <div className="muted">
                          {[
                            pov.sceneCard.goal && `${t('目标')}：${pov.sceneCard.goal}`,
                            pov.sceneCard.conflict && `${t('冲突')}：${pov.sceneCard.conflict}`,
                            pov.sceneCard.outcome && `${t('结果')}：${pov.sceneCard.outcome}`,
                            pov.sceneCard.valueShift && `${t('价值翻转')}：${pov.sceneCard.valueShift}`,
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </div>
                        {(pov.sceneCard.beats || []).length > 0 && (
                          <div className="muted mono" style={{ fontSize: 11.5 }}>
                            {(pov.sceneCard.beats || []).map((bt) => `${bt.id}${bt.role ? ' ' + bt.role : ''}${bt.summary ? ' ' + bt.summary : ''}`).join(' | ')}
                          </div>
                        )}
                      </div>
                    )}
                    {(pov.cast || []).length > 0 && (
                      <div style={{ marginTop: 4 }} className="muted">
                        {t('在场者')}：
                        {(pov.cast || []).map((c) => `${c.id}${c.name ? ` (${c.name})` : ''}${c.voice ? ` · ${c.voice}` : ''}`).join('；')}
                      </div>
                    )}
                    {pov.goal && <div style={{ marginTop: 6 }}><b>{t('目标')}</b>：{pov.goal}</div>}
                    {pov.voice && <div style={{ marginTop: 4 }}><b>{t('口吻')}</b>：{pov.voice}</div>}
                    {(pov.want || pov.need || pov.lie || pov.truth || pov.wound) && (
                      <div style={{ marginTop: 4 }} className="muted">
                        {[
                          pov.want && `want ${pov.want}`,
                          pov.need && `need ${pov.need}`,
                          pov.lie && `lie ${pov.lie}`,
                          pov.truth && `truth ${pov.truth}`,
                          pov.wound && `wound ${pov.wound}`,
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </div>
                    )}
                    {pov.state && (
                      <div style={{ marginTop: 4 }}>
                        <b>{t('当前状态')}</b> <span className="mono">@{pov.state.at}</span>
                        {pov.state.goal && <> · {t('目标')}：{pov.state.goal}</>}
                        {pov.state.mask && <> · {t('面具')}：{pov.state.mask}</>}
                        {pov.state.tension && <> · {t('矛盾')}：{pov.state.tension}</>}
                      </div>
                    )}
                    <div style={{ marginTop: 8 }}>
                      <b>{t('已知事实')}（{pov.knows.length}）</b>
                      <ul className="knows-list">
                        {pov.knows.map((kf) => (
                          <li key={kf.fact}>
                            <span className="mono">{kf.fact}</span> — {kf.text}
                            {kf.belief && <span style={{ color: 'var(--warn)' }}>（{t('误信')}：{kf.belief}）</span>}
                            <span className="muted">
                              {kf.public ? ` [${t('公开')}]` : ''}
                              {kf.learnedAt ? ` [${t('获知于')} ${kf.learnedAt}]` : ''}
                              {kf.via ? ` [${kf.via}]` : ''}
                            </span>
                          </li>
                        ))}
                        {pov.knows.length === 0 && <li className="muted">{t('（此刻什么都不知道）')}</li>}
                      </ul>
                    </div>
                    {(pov.learns || []).length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b>{t('本场学到')}（{(pov.learns || []).length}）</b>
                        <ul className="knows-list">
                          {(pov.learns || []).map((kf) => (
                            <li key={`learn-${kf.fact}`}>
                              <span className="mono">{kf.fact}</span> — {kf.text}
                              {kf.belief && <span style={{ color: 'var(--warn)' }}>（{t('误信')}：{kf.belief}）</span>}
                              <span className="muted">
                                {kf.learnedAt ? ` [${kf.learnedAt}]` : ''}
                                {kf.via ? ` [${kf.via}]` : ''}
                              </span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                    {(pov.secrets || []).length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b style={{ color: 'var(--warn)' }}>{t('红线（此刻还不能知道）')}（{(pov.secrets || []).length}）</b>
                        <ul className="knows-list">
                          {(pov.secrets || []).map((kf) => (
                            <li key={`secret-${kf.fact}`}>
                              <span className="mono">{kf.fact}</span> — {kf.text}
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                    {(pov.audience || []).length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b>{t('观众已知')}（{(pov.audience || []).length}）</b>
                        <ul className="knows-list">
                          {(pov.audience || []).map((af) => (
                            <li key={`aud-${af.fact}`}>
                              <span className="mono">{af.fact}</span> — {af.text}
                              <span className="muted"> [{af.at ? `${t('揭示于')} ${af.at}` : t('公开')}]</span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                    {(pov.irony || []).length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b>{t('戏剧反讽（观众知、角色暂不知）')}（{(pov.irony || []).length}）</b>
                        <ul className="knows-list">
                          {(pov.irony || []).map((af) => (
                            <li key={`irony-${af.fact}`}>
                              <span className="mono">{af.fact}</span> — {af.text}
                              <span className="muted"> [{af.at ? `${t('揭示于')} ${af.at}` : t('公开')}]</span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                    {(pov.arcs || []).length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b>{t('弧光')}（{(pov.arcs || []).length}）</b>
                        <ul className="knows-list">
                          {(pov.arcs || []).map((a) => (
                            <li key={`arc-${a.id}`}>
                              <span className="mono">{a.id}</span>：{a.from} → {a.to}
                              <span className="muted">
                                {[a.want && ` want ${a.want}`, a.need && ` need ${a.need}`, a.lie && ` lie ${a.lie}`, a.truth && ` truth ${a.truth}`]
                                  .filter(Boolean)
                                  .join(' ·')}
                                {(a.turns || []).length > 0 ? ` [${t('转折')} ${(a.turns || []).join(', ')}]` : ''}
                              </span>
                            </li>
                          ))}
                        </ul>
                      </div>
                    )}
                    <div style={{ marginTop: 8 }}>
                      <b>{t('情景记忆')}（{(pov.memories || []).length}）</b>
                      <ul className="knows-list">
                        {(pov.memories || []).map((mm) => (
                          <li key={`${mm.at}-${mm.text}`}>
                            <span className="mono">{mm.at}{mm.scene ? ` · ${mm.scene}` : ''}</span> — {mm.text}
                            {mm.feeling && <span style={{ color: 'var(--accent-ink)' }}>（{mm.feeling}）</span>}
                            {mm.distortion && <span style={{ color: 'var(--warn)' }}>（{t('记成了')}：{mm.distortion}）</span>}
                            <span className="muted">
                              {mm.via ? ` [${mm.via}]` : ''}
                              {mm.derived ? ` [${t('派生')}]` : ''}
                            </span>
                          </li>
                        ))}
                        {(pov.memories || []).length === 0 && <li className="muted">{t('（还没有记忆）')}</li>}
                      </ul>
                    </div>
                  </div>
                )}
                <AddKnowledgeForm
                  key={scene.id}
                  busy={busy}
                  tr={t}
                  sceneId={scene.id}
                  characters={(doc.characters || []).map((c) => c.id)}
                  facts={doc.facts || []}
                  onAdd={(op) => {
                    void applyOps([op], t('已记录获知'), { scene: scene.id });
                    setTimeout(() => void refreshPov(scene.id, povChar), 300);
                  }}
                />
                <StateForm
                  key={`state-${povChar || scene.pov}-${scene.id}`}
                  doc={doc}
                  character={povChar || scene.pov || pov?.character || ''}
                  sceneId={scene.id}
                  busy={busy}
                  tr={t}
                  onApply={(ops, msg) => {
                    void applyOps(ops, msg, { scene: scene.id });
                    setTimeout(() => void refreshPov(scene.id, povChar), 300);
                  }}
                />
                <RelationForm
                  key={`rel-${povChar || scene.pov}-${scene.id}`}
                  doc={doc}
                  from={povChar || scene.pov || pov?.character || ''}
                  sceneId={scene.id}
                  busy={busy}
                  tr={t}
                  onApply={(ops, msg) => {
                    void applyOps(ops, msg, { scene: scene.id });
                    setTimeout(() => void refreshPov(scene.id, povChar), 300);
                  }}
                />
                <ArcSection
                  doc={doc}
                  defaultCharacter={povChar || scene.pov || pov?.character || ''}
                  busy={busy}
                  tr={t}
                  onApply={(ops, msg) => void applyOps(ops, msg, { scene: scene.id })}
                />
              </div>
            )}

            {tab === 'check' && (
              <div className="story-panel">
                <div className="story-row">
                  <button type="button" className="primary" disabled={busy} onClick={() => void runCheck()}>
                    {t('运行检查')}
                  </button>
                  <button type="button" disabled={busy} onClick={() => void runSim()}>
                    {t('运行重放（flags）')}
                  </button>
                  <span className="field-hint">
                    {t('检查：场头/POV/说话人、场卡（目标/冲突/结果）、场转折、伏笔回收、分镜覆盖、知识泄露、节奏估算（集/场目标、开场与结尾钩子）、装置、内核锚定与 flags 重放。')}
                  </span>
                </div>

                {check && (
                  <div style={{ marginTop: 10 }}>
                    <div className="story-row">
                      <span className={`badge ${check.ok ? 'ok' : 'err'}`}>{check.ok ? 'OK' : 'FAIL'}</span>
                      <span className="muted">
                        {t('修订')} {check.revision} · {check.issues.filter((i) => i.severity === 'error').length} {t('错误')} ·{' '}
                        {check.issues.filter((i) => i.severity === 'warning').length} {t('警告')}
                        {check.kernel ? ` · kernel ${check.kernel}` : ''}
                      </span>
                    </div>
                    {check.runtime && (
                      <div className="story-row" style={{ marginTop: 6 }}>
                        <span className="muted">
                          {t('预计时长')} ~{check.runtime.totalSeconds.toFixed(1)}s（{check.runtime.pages.toFixed(1)} {t('页')}）
                          {check.runtime.targetSeconds ? ` / ${t('目标')} ${check.runtime.targetSeconds}s` : ''}
                        </span>
                        <span className="muted mono" style={{ fontSize: 11.5 }}>
                          {(check.runtime.scenes || []).map((rs) => `${rs.scene} ${rs.seconds.toFixed(1)}s`).join(' · ')}
                        </span>
                      </div>
                    )}
                    <IssueList issues={check.issues} tr={t} />
                  </div>
                )}

                {sim && (
                  <div style={{ marginTop: 14 }}>
                    <div className="story-row">
                      <span className={`badge ${sim.ok ? 'ok' : 'err'}`}>{sim.ok ? 'OK' : 'FAIL'}</span>
                      <span className="muted">
                        {t('重放')}：{sim.reachable}/{sim.beats} {t('可达')} · flags [{sim.initial.join(', ')}] → [{sim.final.join(', ')}]
                      </span>
                    </div>
                    <IssueList issues={sim.issues} tr={t} />
                    <div className="table-wrap" style={{ marginTop: 8 }}>
                      <table>
                        <thead>
                          <tr>
                            <th>{t('场景/节拍')}</th>
                            <th>{t('触发')}</th>
                            <th>when</th>
                            <th>{t('效果')}</th>
                          </tr>
                        </thead>
                        <tbody>
                          {sim.steps.map((st) => (
                            <tr key={`${st.scene}/${st.beat}`}>
                              <td className="mono">
                                {st.scene}/{st.beat}
                              </td>
                              <td>{st.met ? '✓' : `✗ ${t('缺')}: ${(st.unmet || []).join(', ')}`}</td>
                              <td className="mono">{(st.when || []).join(', ')}</td>
                              <td className="mono">{(st.applied || []).join(' ')}</td>
                            </tr>
                          ))}
                          {sim.steps.length === 0 && (
                            <tr>
                              <td colSpan={4} className="muted">
                                {t('没有节拍')}
                              </td>
                            </tr>
                          )}
                        </tbody>
                      </table>
                    </div>
                    {sim.arcs && sim.arcs.length > 0 && (
                      <div style={{ marginTop: 8 }}>
                        <b>{t('弧光重放')}</b>
                        {sim.arcs.map((a) => (
                          <div key={a.id} style={{ marginTop: 4 }}>
                            <span className="mono">{a.id}</span> ({a.character}) · {a.changed}/{a.total} {t('转折有效')}
                            <div className="muted mono" style={{ fontSize: 11.5 }}>
                              {a.turns.map((tn) => `${tn.changed ? '✓' : '✗'} ${tn.beat}${tn.reasons && tn.reasons.length ? ' [' + tn.reasons.join(',') + ']' : ' (idle)'}`).join(' · ')}
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}

            {tab === 'export' && (
              <div className="story-panel">
                <div className="story-row">
                  <label className="story-field">
                    {t('形态')}
                    <select value={exportForm} onChange={(e) => setExportForm(e.target.value)}>
                      <option value="script">{t('剧本（Fountain）')}</option>
                      <option value="novel">{t('小说（Markdown）')}</option>
                      <option value="storyboard">{t('分镜（Markdown）')}</option>
                    </select>
                  </label>
                  <button type="button" style={{ alignSelf: 'flex-end' }} onClick={() => void runExport()}>
                    {t('加载预览')}
                  </button>
                </div>
                {exportText && <pre className="story-pre" style={{ marginTop: 8 }}>{exportText}</pre>}

                <div className="hr" style={{ margin: '14px 0' }} />
                <div className="story-row">
                  <b>{t('投影到 TLML 时间线')}</b>
                </div>
                <div className="story-grid" style={{ marginTop: 8 }}>
                  <label className="story-field" style={{ gridColumn: 'span 2' }}>
                    {t('时间线名称（加入当前项目）')}
                    <input value={tlOut} onChange={(e) => setTlOut(e.target.value)} />
                  </label>
                  <label className="story-field">
                    {t('shot.ref')}
                    <select value={tlRefs} onChange={(e) => setTlRefs(e.target.value)}>
                      <option value="auto">{t('auto：存在素材→真 clip，否则文字卡')}</option>
                      <option value="off">{t('off：全部文字卡')}</option>
                    </select>
                  </label>
                </div>
                <div className="story-row" style={{ marginTop: 8 }}>
                  <button type="button" className="primary" disabled={busy || !projectRef || !storyRef} onClick={() => void runToTimeline()}>
                    {t('投影到时间线')}
                  </button>
                  <span className="field-hint">{t('在项目内创建时间线并记录来源 Story：场/节拍 marker、镜头（shot.ref 可解析成真 clip）、台词字幕；随后可在「项目」里继续剪辑。')}</span>
                </div>
                {tlResult && (
                  <div className="story-row" style={{ marginTop: 8 }}>
                    <span className="badge ok">OK</span>
                    <span className="mono">{tlResult.path}</span>
                    <span className="muted">
                      {tlResult.clips} clips · {tlResult.cards} cards · {tlResult.captions} captions · {tlResult.markers} markers · {tlResult.duration.toFixed(2)}s · rev {tlResult.revision}
                    </span>
                  </div>
                )}

                <div className="hr" style={{ margin: '14px 0' }} />
                <div className="story-row">
                  <b>{t('重投影到已有时间线')}</b>
                </div>
                {projectTimelines.length === 0 ? (
                  <div className="field-hint" style={{ marginTop: 6 }}>{t('当前项目还没有时间线，请先用上面的「投影到时间线」创建一个。')}</div>
                ) : (
                  <>
                    <div className="story-grid" style={{ marginTop: 8 }}>
                      <label className="story-field" style={{ gridColumn: 'span 2' }}>
                        {t('目标时间线')}
                        <select value={reprojTimeline} onChange={(e) => setReprojTimeline(e.target.value)}>
                          {projectTimelines.map((tl) => {
                            const linked = tl.storyId === storyRef;
                            const stale = linked && doc?.revision != null && (tl.storyRevision ?? 0) !== (doc.revision ?? 0);
                            return (
                              <option key={tl.id} value={tl.id}>
                                {tl.name} ({tl.id}) ·{' '}
                                {linked
                                  ? `${t('故事版本')} ${tl.storyRevision ?? 0}${stale ? ` / ${t('当前')} ${doc?.revision ?? 0}（stale）` : ''}`
                                  : t('未关联当前故事')}
                              </option>
                            );
                          })}
                        </select>
                      </label>
                    </div>
                    <div className="story-row" style={{ marginTop: 8 }}>
                      <label className="row gap-sm" style={{ fontSize: 12 }}>
                        <input type="checkbox" checked={reprojForce} onChange={(e) => setReprojForce(e.target.checked)} />
                        {t('强制重投影（版本已一致时也覆盖）')}
                      </label>
                    </div>
                    <div className="story-row" style={{ marginTop: 8 }}>
                      <button type="button" disabled={busy || !reprojTimeline} onClick={() => void runReproject()}>
                        {t('重投影已有时间线')}
                      </button>
                      <span className="field-hint">{t('用当前故事和 shots.xml 已选镜头重建该时间线的卡片/字幕/镜头，并更新 storyRevision；会覆盖该时间线现有编辑。')}</span>
                    </div>
                    {reprojResult && (
                      <div className="story-row" style={{ marginTop: 8 }}>
                        <span className={`badge ${reprojResult.skipped ? '' : 'ok'}`}>{reprojResult.skipped ? t('已是最新') : 'OK'}</span>
                        {reprojResult.skipped ? (
                          <span className="muted">{reprojResult.reason || t('已是最新故事版本')}</span>
                        ) : (
                          <span className="muted">
                            {reprojResult.result?.clips ?? 0} clips · {reprojResult.result?.cards ?? 0} cards · {reprojResult.result?.captions ?? 0} captions · {' '}
                            {reprojResult.result?.markers ?? 0} markers · {(reprojResult.result?.duration ?? 0).toFixed(2)}s · rev {reprojResult.result?.revision ?? reprojResult.timeline?.revision ?? 0}
                            {reprojResult.check && !reprojResult.check.ok ? ` · ${t('检查发现 {n} 个问题', { n: reprojResult.check.issues?.length ?? 0 })}` : ''}
                          </span>
                        )}
                      </div>
                    )}
                  </>
                )}
              </div>
            )}

            {tab === 'devices' && (
              <div className="story-panel">
                <div className="story-row">
                  <span className="field-hint">{t('内置装置 + 已安装到 $VIVAT_HOME/devices 的装置包（vivat story devices add <file.json>）。')}</span>
                </div>
                <div className="story-layout" style={{ gridTemplateColumns: '240px minmax(0,1fr)', marginTop: 8 }}>
                  <div className="list">
                    {devices.map((d) => (
                      <button
                        key={d.id}
                        type="button"
                        className={`list-item${deviceId === d.id ? ' active' : ''}`}
                        style={{ textAlign: 'left', background: deviceId === d.id ? 'var(--accent-soft)' : undefined }}
                        onClick={() => selectDevice(d.id)}
                      >
                        <div>
                          <span className="mono">{d.id}</span> {d.source === 'user' && <span className="badge">user</span>}
                        </div>
                        <div className="muted" style={{ fontSize: 12 }}>
                          [{d.category}] {d.label}
                        </div>
                      </button>
                    ))}
                  </div>
                  <div>
                    {selectedDevice ? (
                      <>
                        <div className="story-row">
                          <b>{selectedDevice.label}</b>
                          <span className="badge">{selectedDevice.category}</span>
                          <span className="muted mono">v{selectedDevice.version}</span>
                        </div>
                        {selectedDevice.when && <div style={{ marginTop: 6 }}><b>{t('何时用')}</b>：{selectedDevice.when}</div>}
                        {selectedDevice.guidance && <div style={{ marginTop: 4 }}><b>{t('指导意见')}</b>：{selectedDevice.guidance}</div>}
                        {(selectedDevice.params || []).length > 0 && (
                          <div className="story-grid" style={{ marginTop: 8 }}>
                            {(selectedDevice.params || []).map((p) => (
                              <label key={p.key} className="story-field">
                                {p.label || p.key} ({p.type || 'string'})
                                {p.type === 'enum' && p.options?.length ? (
                                  <select
                                    value={deviceParams[p.key] ?? ''}
                                    onChange={(e) => setDeviceParams((cur) => ({ ...cur, [p.key]: e.target.value }))}
                                  >
                                    {p.options.map((o) => (
                                      <option key={o} value={o}>
                                        {o}
                                      </option>
                                    ))}
                                  </select>
                                ) : (
                                  <input
                                    value={deviceParams[p.key] ?? ''}
                                    onChange={(e) => setDeviceParams((cur) => ({ ...cur, [p.key]: e.target.value }))}
                                  />
                                )}
                              </label>
                            ))}
                          </div>
                        )}
                        <div className="story-row" style={{ marginTop: 10 }}>
                          <label className="story-field">
                            {t('实例化到场景')}
                            <select value={instScene} onChange={(e) => setInstScene(e.target.value)}>
                              {sceneChoices.map((id) => (
                                <option key={id} value={id}>
                                  {id}
                                </option>
                              ))}
                            </select>
                          </label>
                          <button
                            type="button"
                            className="primary"
                            style={{ alignSelf: 'flex-end' }}
                            disabled={busy || !instScene || !doc}
                            onClick={() =>
                              void (async () => {
                                if (!doc) return;
                                const params: Record<string, unknown> = {};
                                (selectedDevice.params || []).forEach((p) => {
                                  const raw = deviceParams[p.key];
                                  if (raw === undefined || raw === '') return;
                                  params[p.key] = (p.type || 'string') === 'number' ? Number(raw) : raw;
                                });
                                setBusy(true);
                                try {
                                  await post('/api/story/instantiate', {
                                    path,
                                    scene: instScene,
                                    device: selectedDevice.id,
                                    params,
                                    expected_revision: doc.revision ?? 0,
                                  });
                                  toast(t('已实例化装置 {id}', { id: selectedDevice.id }), 'ok');
                                  await load(path, { scene: instScene });
                                } catch (e) {
                                  if (e instanceof ApiError && e.status === 409) {
                                    toast(t('版本冲突（revision 已变化），已刷新，请重试'), 'err');
                                    await load(path);
                                  } else {
                                    toast(errorText(e), 'err');
                                  }
                                } finally {
                                  setBusy(false);
                                }
                              })()
                            }
                          >
                            {t('实例化装置')}
                          </button>
                        </div>
                      </>
                    ) : (
                      <div className="muted">{t('选择一个装置查看说明。')}</div>
                    )}
                  </div>
                </div>
              </div>
            )}

            {tab === 'kernel' && (
              <div className="story-panel">
                <div className="story-row">
                  <button type="button" disabled={!path} onClick={() => void refreshKernel()}>
                    {t('加载内核（ip.xml）')}
                  </button>
                  <button type="button" disabled={!kernel} onClick={() => void runKernelCheck()}>
                    {t('检查内核')}
                  </button>
                  <span className="field-hint">{t('同目录下的 ip.xml 是共享 IP 内核：事件图（canon/variant + requires），剧本节拍用 covers/omits 锚定。')}</span>
                </div>
                {kernelErr && <div style={{ color: 'var(--warn)', marginTop: 8 }}>{kernelErr}</div>}
                {kernel && (
                  <div style={{ marginTop: 10 }}>
                    <div className="story-row">
                      <b>{kernel.name || t('内核')}</b>
                      <span className="muted mono">rev {kernel.revision ?? 0}</span>
                      <span className="muted">
                        {(kernel.characters || []).length} {t('角色')} · {(kernel.facts || []).length} {t('事实')} · {(kernel.events || []).length} {t('事件')}
                      </span>
                    </div>
                    <div className="list" style={{ marginTop: 8 }}>
                      {(kernel.events || []).map((ev) => (
                        <div key={ev.id} className="list-item" style={{ cursor: 'default' }}>
                          <div>
                            <span className="mono">{ev.id}</span> {ev.variant && <span className="badge warn">variant</span>} <b>{ev.title}</b>
                            {ev.storyTime && <span className="muted"> · {ev.storyTime}</span>}
                          </div>
                          <div className="muted" style={{ fontSize: 12 }}>
                            {ev.summary || ''}
                            {(ev.characters || []).length > 0 && ` [${ev.characters!.join(', ')}]`}
                            {(ev.requires || []).length > 0 && ` ← ${ev.requires!.join(', ')}`}
                          </div>
                        </div>
                      ))}
                      {(kernel.events || []).length === 0 && <div className="muted">{t('内核里还没有事件。')}</div>}
                    </div>
                  </div>
                )}
                {kernelCheck && (
                  <div style={{ marginTop: 10 }}>
                    <div className="story-row">
                      <span className={`badge ${kernelCheck.ok ? 'ok' : 'err'}`}>{kernelCheck.ok ? 'OK' : 'FAIL'}</span>
                      <span className="muted">
                        {kernelCheck.issues.filter((i) => i.severity === 'error').length} {t('错误')} ·{' '}
                        {kernelCheck.issues.filter((i) => i.severity === 'warning').length} {t('警告')}
                      </span>
                    </div>
                    <IssueList issues={kernelCheck.issues} tr={t} />
                  </div>
                )}
              </div>
            )}
          </section>
        </div>
      )}
    </div>
  );
}

/* ── small forms ───────────────────────────────────────────────────────── */

function defaultParams(dev: Device): Record<string, string> {
  const out: Record<string, string> = {};
  for (const p of dev.params || []) {
    out[p.key] = p.default !== undefined && p.default !== null ? String(p.default) : p.type === 'enum' && p.options?.length ? p.options[0] : '';
  }
  return out;
}

const ISSUE_RENDER_CAP = 200;

function IssueList({ issues, tr }: { issues: Issue[]; tr: Tr }) {
  const [showAll, setShowAll] = useState(false);
  if (!issues || issues.length === 0) return <div className="muted" style={{ marginTop: 6 }}>{tr('没有问题')}</div>;
  // Big documents can produce thousands of issues: render a bounded slice and
  // let the reader expand the rest on demand.
  const shown = showAll ? issues : issues.slice(0, ISSUE_RENDER_CAP);
  return (
    <div style={{ marginTop: 6 }}>
      {shown.map((it, i) => (
        <div key={i} className={`issue ${it.severity === 'error' ? 'error' : 'warning'}`}>
          <span className="mono">{it.code}</span>
          <span>{it.message}</span>
        </div>
      ))}
      {!showAll && issues.length > ISSUE_RENDER_CAP && (
        <button type="button" className="sm" style={{ marginTop: 6 }} onClick={() => setShowAll(true)}>
          {tr('还有 {n} 条问题，显示全部', { n: issues.length - ISSUE_RENDER_CAP })}
        </button>
      )}
    </div>
  );
}

function SceneForm({
  scene,
  busy,
  tr,
  onSave,
  onDelete,
}: {
  scene: Scene;
  busy: boolean;
  tr: Tr;
  onSave: (op: Record<string, unknown>) => void;
  onDelete: () => void;
}) {
  const [intExt, setIntExt] = useState(scene.intExt || '');
  const [location, setLocation] = useState(scene.location || '');
  const [timeOfDay, setTimeOfDay] = useState(scene.timeOfDay || '');
  const [pov, setPov] = useState(scene.pov || '');
  const [storyTime, setStoryTime] = useState(scene.storyTime || '');
  const [characters, setCharacters] = useState(CSV(scene.characters));
  const [notes, setNotes] = useState(scene.notes || '');
  const [goal, setGoal] = useState(scene.goal || '');
  const [conflict, setConflict] = useState(scene.conflict || '');
  const [outcome, setOutcome] = useState(scene.outcome || '');
  const [valueShift, setValueShift] = useState(scene.valueShift || '');
  const [target, setTarget] = useState(scene.targetSeconds ? String(scene.targetSeconds) : '');

  return (
    <div>
      <div className="story-row">
        <span className="badge brand">场景 {scene.id}</span>
        <span className="grow" />
        <button
          type="button"
          className="sm primary"
          disabled={busy}
          onClick={() =>
            onSave({
              op: 'update_scene',
              scene: scene.id,
              intExt,
              location,
              timeOfDay,
              pov,
              storyTime,
              characters: splitCSV(characters),
              notes,
              goal,
              conflict,
              outcome,
              valueShift,
              targetSeconds: Number(target) > 0 ? Number(target) : 0,
            })
          }
        >
          {tr('保存场景')}
        </button>
        <button type="button" className="sm ghost" disabled={busy} title={tr('删除场景')} onClick={onDelete}>
          <Icon name="trash" size={14} />
        </button>
      </div>
      <div className="story-grid" style={{ marginTop: 8 }}>
        <label className="story-field">
          {tr('内外景')}
          <input value={intExt} placeholder="INT | EXT | INT/EXT" onChange={(e) => setIntExt(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('地点')}
          <input value={location} onChange={(e) => setLocation(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('时间')}
          <input value={timeOfDay} placeholder="NIGHT" onChange={(e) => setTimeOfDay(e.target.value)} />
        </label>
        <label className="story-field">
          POV
          <input value={pov} onChange={(e) => setPov(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('故事时间（符号）')}
          <input value={storyTime} onChange={(e) => setStoryTime(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('在场角色（逗号）')}
          <input value={characters} onChange={(e) => setCharacters(e.target.value)} />
        </label>
      </div>
      <label className="story-field" style={{ marginTop: 6 }}>
        {tr('场注')}
        <input value={notes} onChange={(e) => setNotes(e.target.value)} />
      </label>
      <div className="story-grid" style={{ marginTop: 8 }}>
        <label className="story-field">
          {tr('场目标（此场 POV 想要什么）')}
          <input value={goal} onChange={(e) => setGoal(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('场冲突（什么阻挡）')}
          <input value={conflict} onChange={(e) => setConflict(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('场结果（此场转向什么）')}
          <input value={outcome} onChange={(e) => setOutcome(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('价值翻转（如 安全 → 危险）')}
          <input value={valueShift} onChange={(e) => setValueShift(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('本场目标时长（秒）')}
          <input type="number" min="0" step="1" value={target} onChange={(e) => setTarget(e.target.value)} />
        </label>
      </div>
    </div>
  );
}

function BeatHeader({
  beat,
  busy,
  tr,
  onSave,
  onDelete,
  onMoveUp,
  onMoveDown,
}: {
  beat: Beat;
  busy: boolean;
  tr: Tr;
  onSave: (op: Record<string, unknown>) => void;
  onDelete: () => void;
  onMoveUp?: () => void;
  onMoveDown?: () => void;
}) {
  const [role, setRole] = useState(beat.role || '');
  const [summary, setSummary] = useState(beat.summary || '');
  const [characters, setCharacters] = useState(CSV(beat.characters));
  useEffect(() => {
    setRole(beat.role || '');
    setSummary(beat.summary || '');
    setCharacters(CSV(beat.characters));
  }, [beat]);
  const extras: string[] = [];
  if (beat.device) extras.push('device=' + beat.device);
  if (beat.payoff) extras.push('payoff→' + beat.payoff);
  if (beat.tags?.length) extras.push('tags=' + beat.tags.join(','));
  if (beat.covers?.length) extras.push('covers=' + beat.covers.join(','));
  if (beat.when?.length) extras.push('when=' + beat.when.join(','));
  if (beat.sets?.length) extras.push('sets=' + beat.sets.join(','));
  if (beat.clears?.length) extras.push('clears=' + beat.clears.join(','));
  return (
    <div>
      <div className="story-row">
        <span className="badge brand">节拍 {beat.id}</span>
        <select value={role} onChange={(e) => setRole(e.target.value)} aria-label={tr('功能')}>
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {r || tr('（无功能）')}
            </option>
          ))}
        </select>
        <input
          className="grow"
          style={{ minWidth: 160 }}
          value={summary}
          placeholder={tr('节拍摘要（大纲/卡片/fallback）')}
          onChange={(e) => setSummary(e.target.value)}
        />
        {onMoveUp && (
          <button type="button" className="sm ghost" disabled={busy} title={tr('上移')} onClick={onMoveUp}>
            ↑
          </button>
        )}
        {onMoveDown && (
          <button type="button" className="sm ghost" disabled={busy} title={tr('下移')} onClick={onMoveDown}>
            ↓
          </button>
        )}
        <button
          type="button"
          className="sm"
          disabled={busy}
          onClick={() => onSave({ op: 'update_beat', beat: beat.id, role, summary, characters: splitCSV(characters) })}
        >
          {tr('保存节拍')}
        </button>
        <button type="button" className="sm ghost" disabled={busy} title={tr('删除节拍')} onClick={onDelete}>
          <Icon name="trash" size={14} />
        </button>
      </div>
      <div className="story-row" style={{ marginTop: 4 }}>
        <label className="story-field" style={{ flexDirection: 'row', alignItems: 'center', gap: 6 }}>
          <span className="muted">{tr('本拍在场（逗号，可空）')}</span>
          <input style={{ width: 160 }} value={characters} placeholder="lin, mo" onChange={(e) => setCharacters(e.target.value)} />
        </label>
        {extras.length > 0 && (
          <div className="muted mono" style={{ fontSize: 11.5 }}>
            {extras.join(' · ')}
          </div>
        )}
      </div>
    </div>
  );
}

function AddBlockForm({ busy, tr, onAdd }: { busy: boolean; tr: Tr; onAdd: (op: Record<string, unknown>) => void }) {
  const [kind, setKind] = useState('action');
  const [character, setCharacter] = useState('');
  const [intent, setIntent] = useState('');
  const [text, setText] = useState('');
  const [framing, setFraming] = useState('');
  const [movement, setMovement] = useState('');
  const [duration, setDuration] = useState('');
  return (
    <div className="block-row">
      <div className="story-row">
        <select value={kind} onChange={(e) => setKind(e.target.value)} aria-label={tr('块类型')}>
          {KINDS.map((k) => (
            <option key={k} value={k}>
              {k}
            </option>
          ))}
        </select>
        {kind === 'dialogue' && (
          <input style={{ width: 110 }} value={character} placeholder={tr('角色')} onChange={(e) => setCharacter(e.target.value)} />
        )}
        {kind === 'dialogue' && (
          <input style={{ width: 150 }} value={intent} placeholder={tr('intent（潜台词，可空）')} onChange={(e) => setIntent(e.target.value)} />
        )}
        {kind === 'shot' && (
          <>
            <input style={{ width: 80 }} value={framing} placeholder={tr('景别')} onChange={(e) => setFraming(e.target.value)} />
            <input style={{ width: 80 }} value={movement} placeholder={tr('运镜')} onChange={(e) => setMovement(e.target.value)} />
            <input style={{ width: 70 }} type="number" step="0.1" min="0" value={duration} placeholder={tr('秒')} onChange={(e) => setDuration(e.target.value)} />
          </>
        )}
        <input className="grow" style={{ minWidth: 180 }} value={text} placeholder={tr('新块正文')} onChange={(e) => setText(e.target.value)} />
        <button
          type="button"
          className="sm"
          disabled={busy || !text.trim() || (kind === 'dialogue' && !character.trim())}
          onClick={() => {
            const op: Record<string, unknown> = { op: 'add_block', kind, text };
            if (kind === 'dialogue') {
              op.character = character;
              if (intent.trim()) op.intent = intent.trim();
            }
            if (kind === 'shot') {
              op.framing = framing;
              op.movement = movement;
              const d = Number(duration);
              if (Number.isFinite(d) && d > 0) op.durationSec = d;
            }
            onAdd(op);
            setText('');
            setIntent('');
          }}
        >
          <Icon name="plus" size={13} /> {tr('添加块')}
        </button>
      </div>
    </div>
  );
}

function AddBeatForm({ busy, tr, onAdd }: { busy: boolean; tr: Tr; onAdd: (op: Record<string, unknown>) => void }) {
  const [role, setRole] = useState('develop');
  const [summary, setSummary] = useState('');
  return (
    <div className="story-row" style={{ marginTop: 10 }}>
      <select value={role} onChange={(e) => setRole(e.target.value)} aria-label={tr('功能')}>
        {ROLES.map((r) => (
          <option key={r} value={r}>
            {r || tr('（无功能）')}
          </option>
        ))}
      </select>
      <input className="grow" value={summary} placeholder={tr('新节拍摘要')} onChange={(e) => setSummary(e.target.value)} />
      <button
        type="button"
        className="sm"
        disabled={busy || !summary.trim()}
        onClick={() => {
          onAdd({ op: 'add_beat', role, summary });
          setSummary('');
        }}
      >
        <Icon name="plus" size={13} /> {tr('添加节拍')}
      </button>
    </div>
  );
}

function AddSceneForm({ busy, tr, onAdd }: { busy: boolean; tr: Tr; onAdd: (op: Record<string, unknown>) => void }) {
  const [intExt, setIntExt] = useState('INT');
  const [location, setLocation] = useState('');
  const [timeOfDay, setTimeOfDay] = useState('DAY');
  const [pov, setPov] = useState('');
  return (
    <div style={{ marginTop: 8, borderTop: '1px solid var(--line-soft)', paddingTop: 8 }}>
      <div className="field-hint" style={{ marginBottom: 4 }}>{tr('新增场景')}</div>
      <div className="story-row">
        <input style={{ width: 56 }} value={intExt} onChange={(e) => setIntExt(e.target.value)} aria-label={tr('内外景')} />
        <input style={{ width: 96 }} value={location} placeholder={tr('地点')} onChange={(e) => setLocation(e.target.value)} />
        <input style={{ width: 72 }} value={timeOfDay} placeholder={tr('时间')} onChange={(e) => setTimeOfDay(e.target.value)} />
        <input style={{ width: 60 }} value={pov} placeholder="POV" onChange={(e) => setPov(e.target.value)} />
        <button
          type="button"
          className="sm"
          disabled={busy || !location.trim()}
          onClick={() => {
            onAdd({ op: 'add_scene', intExt, location, timeOfDay, pov });
            setLocation('');
          }}
        >
          <Icon name="plus" size={13} /> {tr('添加')}
        </button>
      </div>
    </div>
  );
}

function AddKnowledgeForm({
  busy,
  tr,
  sceneId,
  characters,
  facts,
  onAdd,
}: {
  busy: boolean;
  tr: Tr;
  sceneId: string;
  characters: string[];
  facts: Fact[];
  onAdd: (op: Record<string, unknown>) => void;
}) {
  const [character, setCharacter] = useState('');
  const [fact, setFact] = useState('');
  const [via, setVia] = useState('witnessed');
  const [belief, setBelief] = useState('');
  return (
    <div style={{ marginTop: 14, borderTop: '1px solid var(--line-soft)', paddingTop: 10 }}>
      <b>{tr('记录获知')}</b>
      <div className="story-row" style={{ marginTop: 6 }}>
        <label className="story-field">
          {tr('角色')}
          <select value={character} onChange={(e) => setCharacter(e.target.value)}>
            <option value="">{tr('选择角色')}</option>
            {characters.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </label>
        <label className="story-field">
          {tr('事实')}
          <select value={fact} onChange={(e) => setFact(e.target.value)}>
            <option value="">{tr('选择事实')}</option>
            {facts.map((f) => (
              <option key={f.id} value={f.id}>
                {f.id}
              </option>
            ))}
          </select>
        </label>
        <label className="story-field">
          {tr('方式')}
          <input style={{ width: 110 }} value={via} onChange={(e) => setVia(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('误信（可选）')}
          <input value={belief} onChange={(e) => setBelief(e.target.value)} />
        </label>
        <button
          type="button"
          className="sm primary"
          style={{ alignSelf: 'flex-end' }}
          disabled={busy || !character || !fact}
          onClick={() => {
            const op: Record<string, unknown> = { op: 'add_knowledge', character, fact, at: sceneId, via };
            if (belief.trim()) op.belief = belief.trim();
            onAdd(op);
            setBelief('');
          }}
        >
          {tr('记录')}
        </button>
      </div>
    </div>
  );
}
