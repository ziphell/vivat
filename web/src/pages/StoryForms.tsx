import { useEffect, useMemo, useState } from 'react';
import { Icon } from '../ui/icons';
import type { StoryDoc, Tr } from './Story';

const splitCSV = (s: string) => s.split(',').map((x) => x.trim()).filter(Boolean);

export function StateForm({
  doc,
  character,
  sceneId,
  busy,
  tr,
  onApply,
}: {
  doc: StoryDoc;
  character: string;
  sceneId: string;
  busy: boolean;
  tr: Tr;
  onApply: (ops: Record<string, unknown>[], msg: string) => void;
}) {
  const existing = useMemo(
    () => (doc.states || []).find((s) => s.character === character && s.at === sceneId),
    [doc, character, sceneId],
  );
  const [goal, setGoal] = useState(existing?.goal || '');
  const [mask, setMask] = useState(existing?.mask || '');
  const [tension, setTension] = useState(existing?.tension || '');
  useEffect(() => {
    setGoal(existing?.goal || '');
    setMask(existing?.mask || '');
    setTension(existing?.tension || '');
  }, [existing]);
  if (!character) return null;
  const empty = !goal.trim() && !mask.trim() && !tension.trim();
  return (
    <div style={{ marginTop: 14, borderTop: '1px solid var(--line-soft)', paddingTop: 10 }}>
      <b>{tr('动态状态')}</b> <span className="muted mono">@{sceneId}</span>
      <div className="story-grid" style={{ marginTop: 6 }}>
        <label className="story-field">
          {tr('目标')}
          <input value={goal} onChange={(e) => setGoal(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('面具')}
          <input value={mask} onChange={(e) => setMask(e.target.value)} />
        </label>
        <label className="story-field">
          {tr('矛盾')}
          <input value={tension} onChange={(e) => setTension(e.target.value)} placeholder={tr('嘴硬心软')} />
        </label>
      </div>
      <div className="story-row" style={{ marginTop: 6 }}>
        <button
          type="button"
          className="sm primary"
          disabled={busy || empty}
          onClick={() => {
            const op: Record<string, unknown> = existing
              ? { op: 'update_state', character, at: sceneId, goal, mask, tension }
              : { op: 'add_state', character, at: sceneId, goal, mask, tension };
            onApply([op], existing ? tr('已保存状态') : tr('已添加状态'));
          }}
        >
          {existing ? tr('保存状态') : tr('添加状态')}
        </button>
        {existing && (
          <button
            type="button"
            className="sm ghost"
            disabled={busy}
            onClick={() => onApply([{ op: 'remove_state', character, at: sceneId }], tr('已删除状态'))}
          >
            {tr('删除状态')}
          </button>
        )}
      </div>
    </div>
  );
}

export function RelationForm({
  doc,
  from,
  sceneId,
  busy,
  tr,
  onApply,
}: {
  doc: StoryDoc;
  from: string;
  sceneId: string;
  busy: boolean;
  tr: Tr;
  onApply: (ops: Record<string, unknown>[], msg: string) => void;
}) {
  const [to, setTo] = useState('');
  const [kind, setKind] = useState('');
  const [stance, setStance] = useState('');
  const [fromStart, setFromStart] = useState(false);
  const [msg, setMsg] = useState('');
  if (!from) return null;
  const at = fromStart ? '' : sceneId;
  const existing = (doc.relations || []).find((r) => r.from === from && r.to === to.trim() && (r.at || '') === at);
  const save = () => {
    const target = to.trim();
    if (!target) return;
    const op: Record<string, unknown> = existing
      ? { op: 'update_relation', from, to: target, at, kind, stance }
      : { op: 'add_relation', from, to: target, at, kind, stance };
    const m = existing ? tr('已保存关系') : tr('已添加关系');
    onApply([op], m);
    setMsg(m);
  };
  const remove = () => {
    const target = to.trim();
    if (!target) return;
    onApply([{ op: 'remove_relation', from, to: target, at }], tr('已删除关系'));
    setMsg(tr('已删除关系'));
  };
  return (
    <div style={{ marginTop: 14, borderTop: '1px solid var(--line-soft)', paddingTop: 10 }}>
      <b>{tr('关系')}</b>{' '}
      <span className="muted">
        {tr('{from} 对 {to} 的关系（{when}）', { from, to: to || '…', when: fromStart ? tr('开场起') : sceneId })}
      </span>
      <div className="story-grid" style={{ marginTop: 6 }}>
        <label className="story-field">
          {tr('对象角色')}
          <input value={to} onChange={(e) => setTo(e.target.value)} placeholder="mo" />
        </label>
        <label className="story-field">
          {tr('关系类型')}
          <input value={kind} onChange={(e) => setKind(e.target.value)} placeholder={tr('盟友 / 对手 / 父子')} />
        </label>
        <label className="story-field">
          {tr('当前态度')}
          <input value={stance} onChange={(e) => setStance(e.target.value)} placeholder={tr('戒备但开始依赖')} />
        </label>
        <label className="story-field" style={{ flexDirection: 'row', alignItems: 'center', gap: 6, alignSelf: 'flex-end' }}>
          <input type="checkbox" checked={fromStart} onChange={(e) => setFromStart(e.target.checked)} />
          {tr('从开场起（at 为空）')}
        </label>
      </div>
      <div className="story-row" style={{ marginTop: 6 }}>
        <button type="button" className="sm primary" disabled={busy || !to.trim() || (!kind.trim() && !stance.trim())} onClick={save}>
          {existing ? tr('保存关系') : tr('添加关系')}
        </button>
        {existing && (
          <button type="button" className="sm ghost" disabled={busy} onClick={remove}>
            {tr('删除关系')}
          </button>
        )}
        {msg && <span className="field-hint">{msg}</span>}
      </div>
    </div>
  );
}

export function ArcSection({
  doc,
  defaultCharacter,
  busy,
  tr,
  onApply,
}: {
  doc: StoryDoc;
  defaultCharacter: string;
  busy: boolean;
  tr: Tr;
  onApply: (ops: Record<string, unknown>[], msg: string) => void;
}) {
  const [arcId, setArcId] = useState('');
  const [character, setCharacter] = useState(defaultCharacter);
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [want, setWant] = useState('');
  const [need, setNeed] = useState('');
  const [lie, setLie] = useState('');
  const [truth, setTruth] = useState('');
  const [turns, setTurns] = useState('');
  useEffect(() => {
    setCharacter((cur) => cur || defaultCharacter);
  }, [defaultCharacter]);
  const arcs = doc.arcs || [];
  const editing = !!arcId.trim() && arcs.some((a) => a.id === arcId.trim());
  const save = () => {
    const id = arcId.trim();
    const op: Record<string, unknown> = editing
      ? { op: 'update_arc', arc: id, character, from, to, want, need, lie, truth, turns: splitCSV(turns) }
      : { op: 'add_arc', ...(id ? { id } : {}), character, from, to, want, need, lie, truth, turns: splitCSV(turns) };
    onApply([op], editing ? tr('已保存弧光') : tr('已添加弧光'));
  };
  return (
    <div style={{ marginTop: 14, borderTop: '1px solid var(--line-soft)', paddingTop: 10 }}>
      <b>{tr('弧光')}</b>（{arcs.length}）
      {arcs.length > 0 && (
        <div style={{ marginTop: 6 }}>
          {arcs.map((a) => (
            <div key={a.id} className="story-row" style={{ marginBottom: 4 }}>
              <span className="mono">{a.id}</span>
              <span>
                {a.character}: {a.from} → {a.to}
              </span>
              {(a.turns || []).length > 0 && <span className="muted mono">turns {a.turns!.join(',')}</span>}
              <button
                type="button"
                className="sm ghost"
                disabled={busy}
                title={tr('删除弧光')}
                onClick={() => onApply([{ op: 'remove_arc', arc: a.id }], tr('已删除弧光'))}
              >
                <Icon name="trash" size={13} />
              </button>
            </div>
          ))}
        </div>
      )}
      <div className="story-grid" style={{ marginTop: 8 }}>
        <label className="story-field">
          {tr('弧光 id（可选）')}
          <input value={arcId} onChange={(e) => setArcId(e.target.value)} placeholder="lin-growth" />
        </label>
        <label className="story-field">
          {tr('角色')}
          <input value={character} onChange={(e) => setCharacter(e.target.value)} placeholder="lin" />
        </label>
        <label className="story-field">
          from（{tr('起点状态')}）
          <input value={from} onChange={(e) => setFrom(e.target.value)} placeholder={tr('谁也不信')} />
        </label>
        <label className="story-field">
          to（{tr('终点状态')}）
          <input value={to} onChange={(e) => setTo(e.target.value)} placeholder={tr('愿意托付')} />
        </label>
        <label className="story-field">
          turns（{tr('转折节拍 id，逗号分隔')}）
          <input value={turns} onChange={(e) => setTurns(e.target.value)} placeholder="b2, b5" />
        </label>
        <label className="story-field">
          want
          <input value={want} onChange={(e) => setWant(e.target.value)} />
        </label>
        <label className="story-field">
          need
          <input value={need} onChange={(e) => setNeed(e.target.value)} />
        </label>
        <label className="story-field">
          lie
          <input value={lie} onChange={(e) => setLie(e.target.value)} />
        </label>
        <label className="story-field">
          truth
          <input value={truth} onChange={(e) => setTruth(e.target.value)} />
        </label>
      </div>
      <div className="story-row" style={{ marginTop: 6 }}>
        <button type="button" className="sm primary" disabled={busy || !character.trim() || !from.trim() || !to.trim()} onClick={save}>
          {editing ? tr('保存弧光') : tr('添加弧光')}
        </button>
      </div>
    </div>
  );
}
