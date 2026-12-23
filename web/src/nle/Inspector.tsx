import { useEffect, useState, type ReactNode } from 'react';
import type { GoClip, GoDocument, GoOverlay, GoTrack } from './types.ts';
import type { NleSelection, SelectedEntity } from './selection.ts';
import { findSelected } from './selection.ts';
import {
  clipSpeed,
  removeClipOp,
  removeOverlayOp,
  setClipAudioOp,
  setClipFadeOp,
  setClipAudioTransitionOp,
  setClipOpacityOp,
  setClipSpeedOp,
  setClipTransformOp,
  setTrackAudioOp,
  setTrackOp,
  type Op,
} from './ops.ts';
import { PROJECT_FONT_IDS } from './timeline/fonts.ts';
import { TEXT_ANIMATIONS, TEXT_PRESETS } from './timeline/overlay.ts';
import { useI18n } from '../ui/i18n';
import { BLEND_MODES } from './timeline/blend.ts';
import { EFFECT_PRESETS } from './timeline/effects.ts';

export interface InspectorProps {
  doc: GoDocument;
  selected: SelectedEntity | null;
  selection: NleSelection | null;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
  disabled?: boolean;
}

function NumberInput({
  value,
  onCommit,
  step = 0.01,
  min,
  max,
  disabled,
  suffix,
}: {
  value: number | undefined;
  onCommit: (value: number) => void;
  step?: number;
  min?: number;
  max?: number;
  disabled?: boolean;
  suffix?: string;
}) {
  const display = value === undefined || !Number.isFinite(value) ? '' : String(Math.round(value * 1000) / 1000);
  const [draft, setDraft] = useState(display);
  useEffect(() => setDraft(display), [display]);
  const commit = () => {
    if (draft.trim() === display) return;
    const parsed = Number(draft);
    if (!Number.isFinite(parsed)) {
      setDraft(display);
      return;
    }
    let next = parsed;
    if (min !== undefined) next = Math.max(min, next);
    if (max !== undefined) next = Math.min(max, next);
    onCommit(next);
  };
  return (
    <span className="nle-num-wrap">
      <input
        type="number"
        value={draft}
        step={step}
        min={min}
        max={max}
        disabled={disabled}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') (e.target as HTMLInputElement).blur();
          if (e.key === 'Escape') setDraft(display);
        }}
      />
      {suffix && <span className="nle-num-suffix">{suffix}</span>}
    </span>
  );
}

function TextInput({
  value,
  onCommit,
  disabled,
  placeholder,
}: {
  value: string;
  onCommit: (value: string) => void;
  disabled?: boolean;
  placeholder?: string;
}) {
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value]);
  return (
    <input
      value={draft}
      placeholder={placeholder}
      disabled={disabled}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => {
        if (draft !== value) onCommit(draft);
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter') (e.target as HTMLInputElement).blur();
        if (e.key === 'Escape') setDraft(value);
      }}
    />
  );
}

function TextArea({
  value,
  onCommit,
  disabled,
  rows = 3,
  mono = false,
}: {
  value: string;
  onCommit: (value: string) => void;
  disabled?: boolean;
  rows?: number;
  mono?: boolean;
}) {
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value]);
  return (
    <textarea
      rows={rows}
      value={draft}
      disabled={disabled}
      style={mono ? undefined : { fontFamily: 'inherit', fontSize: 13 }}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => {
        if (draft !== value) onCommit(draft);
      }}
    />
  );
}

function Check({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <label className="nle-check">
      <input type="checkbox" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span>{label}</span>
    </label>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="nle-insp-section">
      <div className="nle-insp-title">{title}</div>
      <div className="nle-insp-grid">{children}</div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="field nle-insp-field">
      <span className="lab">{label}</span>
      {children}
    </label>
  );
}

function mapNumber(obj: Record<string, any> | undefined, key: string, fallback = 0): number {
  const n = Number(obj?.[key]);
  return Number.isFinite(n) ? n : fallback;
}

function ClipInspector({
  clip,
  disabled,
  onApply,
}: {
  clip: GoClip;
  disabled: boolean;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const { p } = useI18n();
  const id = clip.id ?? '';
  const apply = (op: Op | null, label: string) => {
    if (op && id) void onApply([op], label);
  };
  const transform = clip.transform ?? {};
  const crop = clip.crop ?? {};
  const effect = clip.effect ?? {};
  const fade = clip.fade ?? { fadeIn: 0, fadeOut: 0 };
  return (
    <>
      <Section title="Clip">
        <div className="nle-insp-kv">
          <span>id</span><code>{id}</code>
          <span>src</span><code title={clip.src}>{clip.src}</code>
        </div>
      </Section>
      <Section title="Timing">
        <Field label="at (s)">
          <NumberInput value={clip.at} step={0.05} min={0} disabled={disabled}
            onCommit={(v) => apply({ op: 'trim_clip', id, at: v }, 'move clip')} />
        </Field>
        <Field label="duration (s)">
          <NumberInput value={clip.for} step={0.05} min={0.05} disabled={disabled}
            onCommit={(v) => apply({ op: 'trim_clip', id, for: v }, 'trim clip')} />
        </Field>
        <Field label="in (s)">
          <NumberInput value={clip.in ?? 0} step={0.05} min={0} disabled={disabled || clip.freeze}
            onCommit={(v) => apply({ op: 'trim_clip', id, in: v }, 'trim clip')} />
        </Field>
        <Field label="speed">
          <NumberInput value={clipSpeed(clip)} step={0.1} min={0.1} max={100} disabled={disabled || clip.freeze}
            onCommit={(v) => apply(setClipSpeedOp(clip, v), 'set speed')} />
        </Field>
        <Check checked={clip.freeze === true} label="freeze frame" disabled
          onChange={() => undefined} />
        <Check checked={clip.muted === true} label="muted" disabled={disabled}
          onChange={(v) => apply(setClipAudioOp(clip, { muted: v }), 'set audio')} />
      </Section>
      <Section title="Picture">
        <Field label="opacity">
          <NumberInput value={clip.opacity ?? 1} step={0.05} min={0} max={1} disabled={disabled}
            onCommit={(v) => apply(setClipOpacityOp(clip, v), 'set opacity')} />
        </Field>
        <Field label="blend">
          <select value={clip.blendMode ?? 'normal'} disabled={disabled}
            onChange={(e) => apply({ op: 'set_blend_mode', id, mode: e.target.value }, 'set blend mode')}>
            {Object.entries(BLEND_MODES).map(([key, def]) => (
              <option key={key} value={key}>{p(def.label)}</option>
            ))}
          </select>
        </Field>
        <Field label="x">
          <NumberInput value={mapNumber(transform, 'x')} step={0.01} disabled={disabled}
            onCommit={(v) => apply(setClipTransformOp(clip, { x: v }), 'set transform')} />
        </Field>
        <Field label="y">
          <NumberInput value={mapNumber(transform, 'y')} step={0.01} disabled={disabled}
            onCommit={(v) => apply(setClipTransformOp(clip, { y: v }), 'set transform')} />
        </Field>
        <Field label="scale">
          <NumberInput value={mapNumber(transform, 'scale', 1)} step={0.05} min={0.01} disabled={disabled}
            onCommit={(v) => apply(setClipTransformOp(clip, { scale: v }), 'set transform')} />
        </Field>
        <Field label="rotation°">
          <NumberInput value={mapNumber(transform, 'rotation')} step={1} disabled={disabled}
            onCommit={(v) => apply(setClipTransformOp(clip, { rotation: v }), 'set transform')} />
        </Field>
        <Field label="radius">
          <NumberInput value={mapNumber(transform, 'radius')} step={0.01} min={0} max={0.5} disabled={disabled}
            onCommit={(v) => apply(setClipTransformOp(clip, { radius: v }), 'set transform')} />
        </Field>
        <Check checked={transform.flipX === true} label="flip x" disabled={disabled}
          onChange={(v) => apply(setClipTransformOp(clip, { flipX: v }), 'set transform')} />
      </Section>
      <Section title="Crop">
        <Field label="x"><NumberInput value={mapNumber(crop, 'x', 0)} step={0.01} min={0} max={1} disabled={disabled}
          onCommit={(v) => apply({ op: 'set_crop', id, x: v }, 'set crop')} /></Field>
        <Field label="y"><NumberInput value={mapNumber(crop, 'y', 0)} step={0.01} min={0} max={1} disabled={disabled}
          onCommit={(v) => apply({ op: 'set_crop', id, y: v }, 'set crop')} /></Field>
        <Field label="w"><NumberInput value={mapNumber(crop, 'w', 1)} step={0.01} min={0.02} max={1} disabled={disabled}
          onCommit={(v) => apply({ op: 'set_crop', id, w: v }, 'set crop')} /></Field>
        <Field label="h"><NumberInput value={mapNumber(crop, 'h', 1)} step={0.01} min={0.02} max={1} disabled={disabled}
          onCommit={(v) => apply({ op: 'set_crop', id, h: v }, 'set crop')} /></Field>
      </Section>
      <Section title="Audio">
        <Field label="volume">
          <NumberInput value={clip.volume ?? 1} step={0.05} min={0} max={1} disabled={disabled}
            onCommit={(v) => apply(setClipAudioOp(clip, { volume: v }), 'set audio')} />
        </Field>
        <Field label="fade in (s)">
          <NumberInput value={fade.fadeIn} step={0.05} min={0} disabled={disabled}
            onCommit={(v) => apply(setClipFadeOp(clip, v, fade.fadeOut), 'set fade')} />
        </Field>
        <Field label="fade out (s)">
          <NumberInput value={fade.fadeOut} step={0.05} min={0} disabled={disabled}
            onCommit={(v) => apply(setClipFadeOp(clip, fade.fadeIn, v), 'set fade')} />
        </Field>
        <Field label="audio crossfade (s)">
          <NumberInput value={clip.audioTransition?.duration ?? 0} step={0.05} min={0} disabled={disabled}
            onCommit={(v) => apply(setClipAudioTransitionOp(clip, v), 'set audio transition')} />
        </Field>
      </Section>
      <Section title="Effect">
        <Field label="preset">
          <select value={String(effect.preset ?? 'none')} disabled={disabled}
            onChange={(e) => apply({ op: 'set_effect', id, preset: e.target.value }, 'set effect')}>
            {Object.entries(EFFECT_PRESETS).map(([key, def]) => (
              <option key={key} value={key}>{p(def.label)}</option>
            ))}
          </select>
        </Field>
        <Field label="brightness">
          <NumberInput value={mapNumber(effect, 'brightness', 1)} step={0.02} min={0} max={2} disabled={disabled}
            onCommit={(v) => apply({ op: 'set_effect', id, brightness: v }, 'set effect')} />
        </Field>
        <Field label="contrast">
          <NumberInput value={mapNumber(effect, 'contrast', 1)} step={0.02} min={0} max={2} disabled={disabled}
            onCommit={(v) => apply({ op: 'set_effect', id, contrast: v }, 'set effect')} />
        </Field>
        <Field label="saturation">
          <NumberInput value={mapNumber(effect, 'saturation', 1)} step={0.02} min={0} max={2} disabled={disabled}
            onCommit={(v) => apply({ op: 'set_effect', id, saturation: v }, 'set effect')} />
        </Field>
        <Field label="hue">
          <NumberInput value={mapNumber(effect, 'hue', 0)} step={1} min={-180} max={180} disabled={disabled}
            onCommit={(v) => apply({ op: 'set_effect', id, hue: v }, 'set effect')} />
        </Field>
        <Field label="blur">
          <NumberInput value={mapNumber(effect, 'blur', 0)} step={0.5} min={0} max={20} disabled={disabled}
            onCommit={(v) => apply({ op: 'set_effect', id, blur: v }, 'set effect')} />
        </Field>
      </Section>
      <div className="nle-insp-danger">
        <button type="button" className="danger sm" disabled={disabled}
          onClick={() => apply(removeClipOp(clip), 'remove clip')}>
          Delete clip
        </button>
      </div>
    </>
  );
}

function OverlayInspector({
  overlay,
  disabled,
  onApply,
}: {
  overlay: GoOverlay;
  disabled: boolean;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const { p } = useI18n();
  const id = overlay.id ?? '';
  const apply = (patch: Record<string, unknown>, label: string) => {
    if (!id) return;
    void onApply([{ op: 'update_overlay', id, ...patch }], label);
  };
  const applyOp = (op: Op | null, label: string) => {
    if (op) void onApply([op], label);
  };
  const box = overlay.box;
  const style = overlay.style ?? {};
  const animation = overlay.animation ?? {};
  const frame = overlay.frame ?? {};
  const stroke = overlay.stroke ?? {};
  const isText = overlay.kind === 'text' || overlay.kind === 'caption';
  const [paramsDraft, setParamsDraft] = useState(() => JSON.stringify(overlay.params ?? {}, null, 2));
  useEffect(() => {
    setParamsDraft(JSON.stringify(overlay.params ?? {}, null, 2));
  }, [overlay.id, overlay.params]);
  const commitStyle = (key: string, value: unknown) => {
    apply({ style: { [key]: value } }, 'update style');
  };

  return (
    <>
      <Section title={`Overlay · ${overlay.kind}`}>
        <div className="nle-insp-kv">
          <span>id</span><code>{id}</code>
          {overlay.src && (<><span>src</span><code title={overlay.src}>{overlay.src}</code></>)}
          {overlay.componentId && (<><span>component</span><code>{overlay.componentId}</code></>)}
        </div>
      </Section>
      {isText && (
        <Section title="Text">
          <Field label="text">
            <TextArea value={overlay.text ?? ''} rows={3} disabled={disabled}
              onCommit={(v) => apply({ text: v }, 'update text')} />
          </Field>
          <Field label="preset">
            <select value={overlay.preset ?? ''} disabled={disabled}
              onChange={(e) => apply({ preset: e.target.value }, 'update preset')}>
              <option value="">(none)</option>
              {Object.entries(TEXT_PRESETS).map(([key, def]) => (
                <option key={key} value={key}>{p(def.label)}</option>
              ))}
            </select>
          </Field>
          <Field label="font">
            <select value={String(style.fontFamily ?? 'noto-sans-sc')} disabled={disabled}
              onChange={(e) => commitStyle('fontFamily', e.target.value)}>
              {PROJECT_FONT_IDS.map((fontId) => (
                <option key={fontId} value={fontId}>{fontId}</option>
              ))}
            </select>
          </Field>
          <Field label="size">
            <NumberInput value={Number(style.fontSize) || 48} step={1} min={6} max={400} disabled={disabled}
              onCommit={(v) => commitStyle('fontSize', v)} />
          </Field>
          <Field label="color">
            <input type="color" value={typeof style.color === 'string' ? style.color : '#ffffff'} disabled={disabled}
              onChange={(e) => commitStyle('color', e.target.value)} />
          </Field>
          <Field label="align">
            <select value={String(style.align ?? 'center')} disabled={disabled}
              onChange={(e) => commitStyle('align', e.target.value)}>
              <option value="left">left</option>
              <option value="center">center</option>
              <option value="right">right</option>
            </select>
          </Field>
        </Section>
      )}
      <Section title="Timing">
        <Field label="at (s)">
          <NumberInput value={overlay.at} step={0.05} min={0} disabled={disabled}
            onCommit={(v) => apply({ at: v }, 'move overlay')} />
        </Field>
        <Field label="duration (s)">
          <NumberInput value={overlay.for} step={0.05} min={0.05} disabled={disabled}
            onCommit={(v) => apply({ for: v }, 'trim overlay')} />
        </Field>
        {overlay.kind === 'media' && (
          <Field label="in (s)">
            <NumberInput value={overlay.in ?? 0} step={0.05} min={0} disabled={disabled}
              onCommit={(v) => apply({ in: v }, 'update overlay')} />
          </Field>
        )}
      </Section>
      <Section title="Box & opacity">
        <Field label="x">
          <NumberInput value={box?.x ?? 0.1} step={0.01} disabled={disabled}
            onCommit={(v) => apply({ box: { x: v } }, 'update box')} />
        </Field>
        <Field label="y">
          <NumberInput value={box?.y ?? 0.1} step={0.01} disabled={disabled}
            onCommit={(v) => apply({ box: { y: v } }, 'update box')} />
        </Field>
        <Field label="w">
          <NumberInput value={box?.w ?? 0.8} step={0.01} min={0.01} disabled={disabled}
            onCommit={(v) => apply({ box: { w: v } }, 'update box')} />
        </Field>
        <Field label="h">
          <NumberInput value={box?.h ?? 0.2} step={0.01} min={0.01} disabled={disabled}
            onCommit={(v) => apply({ box: { h: v } }, 'update box')} />
        </Field>
        <Field label="opacity">
          <NumberInput value={overlay.opacity ?? 1} step={0.05} min={0} max={1} disabled={disabled}
            onCommit={(v) => apply({ opacity: v }, 'update opacity')} />
        </Field>
        <Field label="blend">
          <select value={overlay.blendMode ?? 'normal'} disabled={disabled}
            onChange={(e) => applyOp({ op: 'set_blend_mode', id, mode: e.target.value }, 'set blend mode')}>
            {Object.entries(BLEND_MODES).map(([key, def]) => (
              <option key={key} value={key}>{p(def.label)}</option>
            ))}
          </select>
        </Field>
      </Section>
      {overlay.kind === 'shape' && (
        <Section title="Shape">
          <Field label="shape">
            <select value={overlay.shape ?? 'rect'} disabled={disabled}
              onChange={(e) => apply({ shape: e.target.value }, 'update shape')}>
              <option value="rect">rect</option>
              <option value="ellipse">ellipse</option>
              <option value="line">line</option>
              <option value="arrow">arrow</option>
            </select>
          </Field>
          <Field label="fill">
            <input type="color" value={overlay.fill ?? '#de3b67'} disabled={disabled}
              onChange={(e) => apply({ fill: e.target.value }, 'update shape')} />
          </Field>
          <Field label="radius">
            <NumberInput value={overlay.radius ?? 0} step={0.01} min={0} max={0.5} disabled={disabled}
              onCommit={(v) => apply({ radius: v }, 'update shape')} />
          </Field>
          <Field label="rotate°">
            <NumberInput value={overlay.rotate ?? 0} step={1} disabled={disabled}
              onCommit={(v) => apply({ rotate: v }, 'update shape')} />
          </Field>
          <Field label="stroke width">
            <NumberInput value={Number(stroke.width) || 0} step={0.5} min={0} max={40} disabled={disabled}
              onCommit={(v) => apply({ stroke: v > 0 ? { width: v, color: String(stroke.color || '#ffffff') } : null }, 'update stroke')} />
          </Field>
          <Field label="stroke color">
            <input type="color" value={typeof stroke.color === 'string' ? stroke.color : '#ffffff'} disabled={disabled}
              onChange={(e) => apply({ stroke: { width: Number(stroke.width) || 1, color: e.target.value } }, 'update stroke')} />
          </Field>
        </Section>
      )}
      {overlay.kind === 'motion' && (
        <Section title="Motion">
          <Field label="seed">
            <NumberInput value={overlay.seed ?? 0} step={1} disabled={disabled}
              onCommit={(v) => apply({ seed: v }, 'update motion seed')} />
          </Field>
          <Field label="params (JSON)">
            <TextArea value={paramsDraft} rows={5} mono disabled={disabled}
              onCommit={(value) => {
                setParamsDraft(value);
                try {
                  const parsed = JSON.parse(value || '{}');
                  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bad');
                  apply({ params: parsed }, 'update motion params');
                } catch {
                  setParamsDraft(JSON.stringify(overlay.params ?? {}, null, 2));
                }
              }} />
          </Field>
        </Section>
      )}
      {overlay.kind === 'media' && (
        <Section title="Media">
          <Field label="volume">
            <NumberInput value={overlay.volume ?? 1} step={0.05} min={0} max={1} disabled={disabled}
              onCommit={(v) => apply({ volume: v }, 'update volume')} />
          </Field>
          <Check checked={overlay.muted === false} label="play sound" disabled={disabled}
            onChange={(v) => apply({ muted: !v }, 'update media audio')} />
          <Field label="frame width">
            <NumberInput value={Number(frame.width) || 0} step={1} min={0} max={40} disabled={disabled}
              onCommit={(v) => applyOp({ op: 'set_overlay_frame', id, width: v, color: String(frame.color || '#ffffff'), radius: Number(frame.radius) || 0 }, 'set frame')} />
          </Field>
          <Field label="frame color">
            <input type="color" value={typeof frame.color === 'string' ? frame.color : '#ffffff'} disabled={disabled}
              onChange={(e) => applyOp({ op: 'set_overlay_frame', id, width: Number(frame.width) || 6, color: e.target.value, radius: Number(frame.radius) || 0 }, 'set frame')} />
          </Field>
        </Section>
      )}
      {overlay.kind !== 'media' && (
        <Section title="Animation">
          <Field label="preset">
            <select value={String(animation.preset ?? '')} disabled={disabled}
              onChange={(e) => {
                const preset = e.target.value;
                applyOp(preset ? { op: 'set_overlay_animation', id, preset } : { op: 'set_overlay_animation', id, clear: true }, 'set animation');
              }}>
              <option value="">(none)</option>
              {Object.entries(TEXT_ANIMATIONS).map(([key, def]) => (
                <option key={key} value={key}>{p(def.label)}</option>
              ))}
            </select>
          </Field>
          <Field label="in (s)">
            <NumberInput value={Number(animation.inDuration) || 0} step={0.05} min={0} disabled={disabled || !animation.preset}
              onCommit={(v) => apply({ animation: { preset: String(animation.preset || 'fade'), inDuration: v, outDuration: Number(animation.outDuration) || 0 } }, 'set animation')} />
          </Field>
          <Field label="out (s)">
            <NumberInput value={Number(animation.outDuration) || 0} step={0.05} min={0} disabled={disabled || !animation.preset}
              onCommit={(v) => apply({ animation: { preset: String(animation.preset || 'fade'), inDuration: Number(animation.inDuration) || 0, outDuration: v } }, 'set animation')} />
          </Field>
        </Section>
      )}
      <div className="nle-insp-danger">
        <button type="button" className="danger sm" disabled={disabled}
          onClick={() => void onApply([removeOverlayOp(overlay)!], 'remove overlay')}>
          Delete overlay
        </button>
      </div>
    </>
  );
}

function TrackInspector({
  track,
  disabled,
  onApply,
}: {
  track: GoTrack;
  disabled: boolean;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const trackId = track.id ?? '';
  const apply = (patch: Record<string, unknown>) => {
    if (!trackId) return;
    const op = setTrackOp(track, patch);
    if (op) void onApply([op], 'update track');
  };
  const applyAudio = (patch: Record<string, unknown>) => {
    if (!trackId) return;
    const op = setTrackAudioOp(track, patch);
    if (op) void onApply([op], 'track audio');
  };
  const fade = track.fade ?? { fadeIn: 0, fadeOut: 0 };
  const [styleDraft, setStyleDraft] = useState(JSON.stringify(track.style ?? {}, null, 2));
  useEffect(() => setStyleDraft(JSON.stringify(track.style ?? {}, null, 2)), [track.id, track.style]);
  return (
    <>
      <Section title={`Track · ${track.kind}`}>
        <div className="nle-insp-kv">
          <span>id</span><code>{trackId}</code>
          <span>kind</span><code>{track.kind}</code>
        </div>
        {track.kind !== 'audio' && (
          <Check checked={track.hidden === true} label="hidden" disabled={disabled}
            onChange={(v) => apply({ hidden: v })} />
        )}
        <Check checked={track.locked === true} label="locked" disabled={disabled}
          onChange={(v) => apply({ locked: v })} />
        <Check checked={track.muted === true} label="muted" disabled={disabled}
          onChange={(v) => apply({ muted: v })} />
        <Check checked={track.solo === true} label="solo" disabled={disabled}
          onChange={(v) => apply({ solo: v })} />
        {track.kind !== 'caption' && track.kind !== 'text' && track.kind !== 'graphics' && (
          <>
            <Field label="volume">
              <NumberInput value={track.volume ?? 1} step={0.05} min={0} max={1} disabled={disabled}
                onCommit={(v) => applyAudio({ volume: v })} />
            </Field>
            <Field label="fade in (s)">
              <NumberInput value={fade.fadeIn} step={0.05} min={0} disabled={disabled}
                onCommit={(v) => applyAudio({ fadeIn: v, fadeOut: fade.fadeOut })} />
            </Field>
            <Field label="fade out (s)">
              <NumberInput value={fade.fadeOut} step={0.05} min={0} disabled={disabled}
                onCommit={(v) => applyAudio({ fadeIn: fade.fadeIn, fadeOut: v })} />
            </Field>
          </>
        )}
        <Field label="language">
          <TextInput value={track.language ?? ''} disabled={disabled} placeholder="zh-CN / en"
            onCommit={(v) => apply({ language: v })} />
        </Field>
        <Field label="style (JSON)">
          <TextArea value={styleDraft} rows={5} mono disabled={disabled}
            onCommit={(value) => {
              setStyleDraft(value);
              try {
                const parsed = JSON.parse(value || '{}');
                if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bad');
                apply({ style: parsed });
              } catch {
                setStyleDraft(JSON.stringify(track.style ?? {}, null, 2));
              }
            }} />
        </Field>
      </Section>
    </>
  );
}

function MasterAudioInspector({
  doc,
  disabled,
  onApply,
}: {
  doc: GoDocument;
  disabled: boolean;
  onApply: (ops: Op[], label: string) => Promise<boolean>;
}) {
  const fade = doc.masterFade ?? { fadeIn: 0, fadeOut: 0 };
  const apply = (fadeIn: number, fadeOut: number) => {
    void onApply([{ op: 'set_master_fade', fadeIn, fadeOut }], 'master fade');
  };
  return (
    <Section title="Master audio">
      <Field label="fade in (s)">
        <NumberInput value={fade.fadeIn} step={0.05} min={0} disabled={disabled}
          onCommit={(v) => apply(v, fade.fadeOut)} />
      </Field>
      <Field label="fade out (s)">
        <NumberInput value={fade.fadeOut} step={0.05} min={0} disabled={disabled}
          onCommit={(v) => apply(fade.fadeIn, v)} />
      </Field>
    </Section>
  );
}

export function Inspector({ doc, selected, selection, onApply, disabled }: InspectorProps) {
  const { t } = useI18n();
  const entity = selected ?? findSelected(doc, selection);
  return (
    <div className="nle-inspector">
      {!entity && (
        <div className="nle-insp-empty muted">
          {t('选择时间线上的 clip、overlay 或轨道查看属性；也可以直接在预览画面上点击/拖动 overlay。')}
        </div>
      )}
      {entity?.type === 'clip' && (
        <ClipInspector clip={entity.clip} disabled={disabled === true} onApply={onApply} />
      )}
      {entity?.type === 'overlay' && (
        <OverlayInspector overlay={entity.overlay} disabled={disabled === true} onApply={onApply} />
      )}
      {entity?.type === 'track' && (
        <TrackInspector track={entity.track} disabled={disabled === true} onApply={onApply} />
      )}
      <MasterAudioInspector doc={doc} disabled={disabled === true} onApply={onApply} />
    </div>
  );
}
