import { useCallback, useEffect, useRef, useState } from 'react';
import { api, fmtBytes, get, post, type Asset } from '../api';
import { errorText, useToast } from '../components/Toast';
import { useI18n } from '../ui/i18n';
import type { TimelineEditorHandle } from '../nle/TimelineEditor.tsx';
import type { GoDocument } from '../nle/types.ts';
import type { RefObject } from 'react';

interface ResourceFile {
  name: string;
  path: string;
  size?: number;
  kind?: string;
}

interface ProjectResources {
  ok: boolean;
  root: string;
  media: ResourceFile[];
  fonts: ResourceFile[];
  templates: ResourceFile[];
  notes: ResourceFile[];
}

function uniqueTrackId(doc: GoDocument, kind: string): string {
  const used = new Set(doc.tracks.map((track) => track.id).filter(Boolean) as string[]);
  for (let i = 1; i < 1000; i += 1) {
    const id = `${kind}-${i}`;
    if (!used.has(id)) return id;
  }
  return `${kind}-${Date.now()}`;
}

export function ProjectBin({
  projectRef,
  timelinePath,
  editorRef,
  assets = [],
}: {
  projectRef: string;
  timelinePath: string;
  editorRef: RefObject<TimelineEditorHandle | null>;
  assets?: Asset[];
}) {
  const push = useToast();
  const { t } = useI18n();
  const [resources, setResources] = useState<ProjectResources | null>(null);
  const [projectMedia, setProjectMedia] = useState<Asset[]>([]);
  const [busyFile, setBusyFile] = useState('');
  const [uploading, setUploading] = useState(false);
  const [libPick, setLibPick] = useState('');
  const [collapsed, setCollapsed] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const load = useCallback(() => {
    if (!projectRef.trim()) return;
    const q = encodeURIComponent(projectRef.trim());
    get<ProjectResources>('/api/project/resources?project=' + q)
      .then(setResources)
      .catch(() => setResources(null));
    get<{ media?: Asset[] }>('/api/project/media?project=' + q)
      .then((r) => setProjectMedia(r.media || []))
      .catch(() => setProjectMedia([]));
  }, [projectRef]);

  useEffect(() => {
    load();
  }, [load, timelinePath]);

  const insertClip = async (src: string, name: string, mediaKind: string, durationHint: number, key: string) => {
    const editor = editorRef.current;
    if (!editor) return;
    const doc = editor.getDoc();
    if (!doc) {
      push(t('当前时间线尚未加载'), 'err');
      return;
    }
    setBusyFile(key);
    try {
      const trackKind = mediaKind === 'audio' ? 'audio' : 'video';
      let track = doc.tracks.find((candidate) => candidate.kind === trackKind);
      const ops: Record<string, unknown>[] = [];
      if (!track) {
        const id = uniqueTrackId(doc, trackKind);
        ops.push({ op: 'add_track', kind: trackKind, id });
        track = { ...(doc.tracks[0] ?? { kind: trackKind }), id, kind: trackKind };
      }
      let duration = durationHint > 0 ? durationHint : 3;
      if (durationHint <= 0 && (mediaKind === 'video' || mediaKind === 'audio')) {
        try {
          const probed = await get<{ duration?: number | null }>(
            '/api/timeline/probe?path=' + encodeURIComponent(timelinePath) +
            '&src=' + encodeURIComponent(src),
          );
          if (typeof probed.duration === 'number' && probed.duration > 0) duration = probed.duration;
        } catch {
          /* fall back to 3s */
        }
      }
      ops.push({
        op: 'add_clip',
        src,
        at: editor.getPlayhead(),
        for: Math.max(0.05, Math.round(duration * 1000) / 1000),
        ...(track?.id ? { trackId: track.id } : {}),
      });
      const ok = await editor.applyOps(ops, 'add media');
      if (ok) push(t('已加入时间线：{name}', { name }), 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusyFile('');
    }
  };

  const addMedia = async (file: ResourceFile) => {
    if (!file.name) return;
    const rel = `../media/${file.name}`;
    await insertClip(rel, file.name, file.kind || 'other', 0, 'file:' + file.name);
  };

  const addAsset = async (a: Asset) => {
    const meta = (a as any).media as { durationSeconds?: number } | undefined;
    const duration = typeof meta?.durationSeconds === 'number' && meta.durationSeconds > 0 ? meta.durationSeconds : 0;
    const name = a.source?.name || a.id;
    await insertClip('asset:' + a.id, name, a.mediaType || 'other', duration, 'asset:' + a.id);
  };

  const uploadProjectMedia = async (files: FileList | null) => {
    if (!files || !files.length) return;
    setUploading(true);
    try {
      const fd = new FormData();
      fd.append('project', projectRef.trim());
      for (const f of Array.from(files)) fd.append('file', f, f.name);
      await api('/api/project/media', { method: 'POST', body: fd });
      push(t('已导入 {n} 个项目素材', { n: files.length }), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setUploading(false);
    }
  };

  const removeProjectMedia = async (a: Asset) => {
    const name = a.source?.name || a.id;
    if (!window.confirm(t('从项目素材中移除 {name}？引用了它的片段会变成缺失素材。', { name }))) return;
    setBusyFile('remove:' + a.id);
    try {
      await post('/api/project/media', { project: projectRef.trim(), action: 'remove', id: a.id });
      push(t('已移除项目素材：{name}', { name }), 'ok');
      load();
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusyFile('');
    }
  };

  const libraryOptions = assets.filter((a) => ['image', 'video', 'audio'].includes(a.mediaType));

  if (collapsed) {
    return (
      <div className="project-bin-collapsed">
        <button type="button" className="sm" onClick={() => setCollapsed(false)}>
          ▸ {t('项目素材')}
          {resources ? ` (${resources.media.length + projectMedia.length})` : ''}
        </button>
      </div>
    );
  }

  return (
    <div className="project-bin">
      <div className="project-bin-head">
        <strong>{t('项目素材')}</strong>
        <div className="row gap-sm">
          <button type="button" className="sm ghost" onClick={load} title={t('刷新')}>↻</button>
          <button type="button" className="sm ghost" onClick={() => setCollapsed(true)} title={t('折叠')}>✕</button>
        </div>
      </div>

      <div className="project-bin-section">
        <div className="project-bin-title" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
          <span>{t('项目媒体（asset:<id>）')}</span>
          <button type="button" className="sm" disabled={uploading} onClick={() => fileRef.current?.click()}>
            {uploading ? t('上传中…') : t('上传')}
          </button>
          <input
            ref={fileRef}
            type="file"
            multiple
            hidden
            onChange={(e) => {
              void uploadProjectMedia(e.target.files);
              e.currentTarget.value = '';
            }}
          />
        </div>
        {projectMedia.length === 0 ? (
          <div className="muted">{t('上传或导入素材到项目（不进作品库，随项目同步）')}</div>
        ) : (
          projectMedia.map((a) => {
            const name = a.source?.name || a.id;
            return (
              <div key={a.id} className="project-bin-row">
                <span className="project-bin-name" title={`${a.id} · ${a.mime || a.mediaType} · ${fmtBytes(a.size || 0)}`}>
                  {a.mediaType === 'image' ? '▣' : a.mediaType === 'audio' ? '♪' : '▶'} {name}
                </span>
                <div className="row gap-sm" style={{ flexShrink: 0 }}>
                  <button type="button" className="sm" disabled={Boolean(busyFile)} onClick={() => void addAsset(a)}>
                    {busyFile === 'asset:' + a.id ? '…' : t('+ 时间线')}
                  </button>
                  <button type="button" className="sm ghost" disabled={Boolean(busyFile)} onClick={() => void removeProjectMedia(a)} title={t('移除')}>
                    ✕
                  </button>
                </div>
              </div>
            );
          })
        )}
      </div>

      <div className="project-bin-section">
        <div className="project-bin-title">{t('作品库素材')}</div>
        <div className="project-bin-row">
          <select value={libPick} onChange={(e) => setLibPick(e.target.value)} style={{ flex: 1, minWidth: 0 }}>
            <option value="">{libraryOptions.length ? t('选择作品库素材…') : t('作品库里还没有可用素材')}</option>
            {libraryOptions.map((a) => (
              <option key={a.id} value={a.id}>
                {(a.source?.name || a.id).slice(0, 40)} · {a.mediaType}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="sm"
            disabled={!libPick || Boolean(busyFile)}
            onClick={() => {
              const a = libraryOptions.find((x) => x.id === libPick);
              if (!a) return;
              void addAsset(a);
              setLibPick('');
            }}
          >
            {t('+ 时间线')}
          </button>
        </div>
        <div className="muted">{t('生成结果与上传到作品库的素材可直接插入当前时间线（asset:<id>）')}</div>
      </div>

      {!resources && <div className="muted">{t('暂无项目共享资源')}</div>}
      {resources && (
        <>
          <div className="project-bin-section">
            <div className="project-bin-title">{t('媒体 media/')}</div>
            {resources.media.length === 0 ? (
              <div className="muted">{t('把素材放进项目 media/ 目录')}</div>
            ) : (
              resources.media.map((file) => (
                <div key={file.name} className="project-bin-row">
                  <span className="project-bin-name" title={file.path}>
                    {file.kind === 'image' ? '▣' : file.kind === 'audio' ? '♪' : '▶'} {file.name}
                  </span>
                  <button
                    type="button"
                    className="sm"
                    disabled={Boolean(busyFile)}
                    onClick={() => void addMedia(file)}
                  >
                    {busyFile === 'file:' + file.name ? '…' : t('+ 时间线')}
                  </button>
                </div>
              ))
            )}
          </div>
          <div className="project-bin-section">
            <div className="project-bin-title">{t('字体 fonts/')}</div>
            {resources.fonts.length === 0 ? (
              <div className="muted">{t('项目根 fonts/ 可放共享字体')}</div>
            ) : (
              <div className="project-bin-chips">
                {resources.fonts.map((file) => <span key={file.name} className="badge">{file.name}</span>)}
              </div>
            )}
          </div>
          <div className="project-bin-section">
            <div className="project-bin-title">{t('模块 templates/')}</div>
            {resources.templates.length === 0 ? (
              <div className="muted">{t('项目根 templates/ 可放共享 motion 模板')}</div>
            ) : (
              <div className="project-bin-chips">
                {resources.templates.map((file) => <span key={file.name} className="badge">{file.name}</span>)}
              </div>
            )}
          </div>
          {resources.notes.length > 0 && (
            <div className="project-bin-section">
              <div className="project-bin-title">{t('笔记 notes/')}</div>
              <div className="project-bin-chips">
                {resources.notes.map((file) => <span key={file.name} className="badge">{file.name}</span>)}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
