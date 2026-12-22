import { useCallback, useEffect, useState } from 'react';
import { get } from '../api';
import { errorText, useToast } from '../components/Toast';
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
  projectRoot,
  timelinePath,
  editorRef,
}: {
  projectRoot: string;
  timelinePath: string;
  editorRef: RefObject<TimelineEditorHandle | null>;
}) {
  const push = useToast();
  const [resources, setResources] = useState<ProjectResources | null>(null);
  const [busyFile, setBusyFile] = useState('');
  const [collapsed, setCollapsed] = useState(false);

  const load = useCallback(() => {
    if (!projectRoot.trim()) return;
    get<ProjectResources>('/api/project/resources?path=' + encodeURIComponent(projectRoot.trim()))
      .then(setResources)
      .catch(() => setResources(null));
  }, [projectRoot]);

  useEffect(() => {
    load();
  }, [load, timelinePath]);

  const addMedia = async (file: ResourceFile) => {
    const editor = editorRef.current;
    if (!editor || !file.name) return;
    const doc = editor.getDoc();
    if (!doc) {
      push('当前时间线尚未加载', 'err');
      return;
    }
    setBusyFile(file.name);
    try {
      const rel = `../media/${file.name}`;
      const kind = file.kind || 'other';
      const trackKind = kind === 'audio' ? 'audio' : 'video';
      let track = doc.tracks.find((candidate) => candidate.kind === trackKind);
      const ops: Record<string, unknown>[] = [];
      if (!track) {
        const id = uniqueTrackId(doc, trackKind);
        ops.push({ op: 'add_track', kind: trackKind, id });
        track = { ...(doc.tracks[0] ?? { kind: trackKind }), id, kind: trackKind };
      }
      let duration = 3;
      if (kind === 'video' || kind === 'audio') {
        try {
          const probed = await get<{ duration?: number | null }>(
            '/api/timeline/probe?path=' + encodeURIComponent(timelinePath) +
            '&src=' + encodeURIComponent(rel),
          );
          if (typeof probed.duration === 'number' && probed.duration > 0) duration = probed.duration;
        } catch {
          /* fall back to 3s */
        }
      }
      ops.push({
        op: 'add_clip',
        src: rel,
        at: editor.getPlayhead(),
        for: Math.max(0.05, Math.round(duration * 1000) / 1000),
        ...(track?.id ? { trackId: track.id } : {}),
      });
      const ok = await editor.applyOps(ops, 'add project media');
      if (ok) push(`已加入时间线：${file.name}`, 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setBusyFile('');
    }
  };

  if (collapsed) {
    return (
      <div className="project-bin-collapsed">
        <button type="button" className="sm" onClick={() => setCollapsed(false)}>
          ▸ 项目素材
          {resources ? ` (${resources.media.length})` : ''}
        </button>
      </div>
    );
  }

  return (
    <div className="project-bin">
      <div className="project-bin-head">
        <strong>项目素材</strong>
        <div className="row gap-sm">
          <button type="button" className="sm ghost" onClick={load} title="刷新">↻</button>
          <button type="button" className="sm ghost" onClick={() => setCollapsed(true)} title="折叠">✕</button>
        </div>
      </div>
      {!resources && <div className="muted">暂无项目共享资源</div>}
      {resources && (
        <>
          <div className="project-bin-section">
            <div className="project-bin-title">媒体 media/</div>
            {resources.media.length === 0 ? (
              <div className="muted">把素材放进项目 media/ 目录</div>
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
                    {busyFile === file.name ? '…' : '+ 时间线'}
                  </button>
                </div>
              ))
            )}
          </div>
          <div className="project-bin-section">
            <div className="project-bin-title">字体 fonts/</div>
            {resources.fonts.length === 0 ? (
              <div className="muted">项目根 fonts/ 可放共享字体</div>
            ) : (
              <div className="project-bin-chips">
                {resources.fonts.map((file) => <span key={file.name} className="badge">{file.name}</span>)}
              </div>
            )}
          </div>
          <div className="project-bin-section">
            <div className="project-bin-title">模块 templates/</div>
            {resources.templates.length === 0 ? (
              <div className="muted">项目根 templates/ 可放共享 motion 模板</div>
            ) : (
              <div className="project-bin-chips">
                {resources.templates.map((file) => <span key={file.name} className="badge">{file.name}</span>)}
              </div>
            )}
          </div>
          {resources.notes.length > 0 && (
            <div className="project-bin-section">
              <div className="project-bin-title">笔记 notes/</div>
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
