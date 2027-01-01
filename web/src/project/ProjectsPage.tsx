import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { get, post, type Asset } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';
import { TimelineEditor, type TimelineEditorHandle } from '../nle/TimelineEditor.tsx';
import { Icon } from '../ui/icons';
import { useI18n } from '../ui/i18n';
import { ProjectBin } from './ProjectBin.tsx';
import type { ProjectContext, ProjectInfo, ProjectListResponse, ProjectTimelineInfo } from './types.ts';
import './project.css';

type DialogMode = 'new' | 'duplicate' | 'rename' | 'project-rename';

interface ExportResultRow {
  timelineId: string;
  name: string;
  ok: boolean;
  result?: {
    asset?: Asset;
    bytes?: number;
    duration?: number;
    mime?: string;
    loudness?: { target: number; integratedLufs: number | null } | null;
  };
  error?: string;
}

const enc = (value: string) => encodeURIComponent(value);

/** Shallow comparison so the 3 s project poll does not re-render an unchanged tree. */
function sameProjectInfo(a: ProjectInfo, b: ProjectInfo): boolean {
  if (a.name !== b.name || a.root !== b.root || a.defaultTimeline !== b.defaultTimeline) return false;
  if (a.timelines.length !== b.timelines.length) return false;
  return a.timelines.every((tl, i) => {
    const other = b.timelines[i];
    return !!other && tl.id === other.id && tl.name === other.name && tl.path === other.path && tl.revision === other.revision;
  });
}

export default function ProjectsPage({ onNleChange, sub, assets = [] }: { onNleChange?: (active: boolean) => void; sub?: string; assets?: Asset[] }) {
  const push = useToast();
  const { t } = useI18n();
  const [nameDraft, setNameDraft] = useState('');
  const [creating, setCreating] = useState(false);
  const [projects, setProjects] = useState<ProjectInfo[]>([]);
  const [storeDir, setStoreDir] = useState('');
  const [project, setProject] = useState<ProjectInfo | null>(null);
  const [activeId, setActiveId] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [menuOpen, setMenuOpen] = useState(false);
  const [dialog, setDialog] = useState<DialogMode | null>(null);
  const [dialogName, setDialogName] = useState('');
  const [dialogBusy, setDialogBusy] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [exportIds, setExportIds] = useState<string[]>([]);
  const [exportContainer, setExportContainer] = useState('mp4');
  const [exportPreset, setExportPreset] = useState('project');
  const [exportQuality, setExportQuality] = useState('');
  const [exportLoudness, setExportLoudness] = useState('');
  const [exportBusy, setExportBusy] = useState(false);
  const [exportProgress, setExportProgress] = useState('');
  const [exportResults, setExportResults] = useState<ExportResultRow[]>([]);
  const editorRef = useRef<TimelineEditorHandle | null>(null);
  const autoOpenedRef = useRef(false);

  const rememberProject = (root: string, info: ProjectInfo, preferred?: string) => {
    let nextId = preferred || '';
    if (!nextId || !info.timelines.some((tl) => tl.id === nextId)) {
      try {
        nextId = localStorage.getItem('vivat.projectActive.' + root) || '';
      } catch {
        nextId = '';
      }
    }
    if (!nextId || !info.timelines.some((tl) => tl.id === nextId)) nextId = info.defaultTimeline || info.timelines[0]?.id || '';
    setProject(info);
    setActiveId(nextId);
    setError('');
    try {
      localStorage.setItem('vivat.projectName', info.name);
      localStorage.setItem('vivat.projectId', info.id || '');
      if (nextId) localStorage.setItem('vivat.projectActive.' + root, nextId);
    } catch {
      /* ignore */
    }
  };

  const loadProjects = useCallback(async () => {
    try {
      const r = await get<ProjectListResponse>('/api/projects');
      setProjects(r.projects || []);
      setStoreDir(r.storeDir || '');
    } catch {
      /* keep the current list; the next refresh retries */
    }
  }, []);

  const openProjectByName = useCallback(async (name: string, preferred?: string, silentFail = false) => {
    const ref = name.trim();
    if (!ref) return;
    setLoading(true);
    setError('');
    try {
      const info = await get<ProjectInfo>('/api/project?name=' + enc(ref));
      rememberProject(info.root, info, preferred);
    } catch (e) {
      if (silentFail) {
        try {
          localStorage.removeItem('vivat.projectName');
          localStorage.removeItem('vivat.projectId');
        } catch {
          /* ignore */
        }
      } else {
        setError(errorText(e));
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useEffect(() => {
    if (autoOpenedRef.current) return;
    autoOpenedRef.current = true;
    // Deep link from the editing page: #projects/<project>/<timelineId> opens
    // that project directly on the edited timeline.
    if (sub) {
      const [pRaw, tRaw] = sub.split('/');
      try {
        const p = decodeURIComponent(pRaw || '');
        const t = tRaw ? decodeURIComponent(tRaw) : undefined;
        if (p) {
          void openProjectByName(p, t, false);
          return;
        }
      } catch {
        /* fall through to the stored project */
      }
    }
    let storedName = '';
    try {
      storedName = localStorage.getItem('vivat.projectName') || localStorage.getItem('vivat.projectId') || '';
    } catch {
      storedName = '';
    }
    if (storedName) void openProjectByName(storedName, undefined, true);
  }, [openProjectByName, sub]);

  const createProject = async () => {
    const name = nameDraft.trim();
    if (!name) {
      push(t('先输入项目名称'), 'err');
      return;
    }
    setLoading(true);
    setError('');
    try {
      const info = await post<ProjectInfo>('/api/project', {
        name,
        width: 1920,
        height: 1080,
        fps: 30,
      });
      rememberProject(info.root, info);
      setNameDraft('');
      setCreating(false);
      void loadProjects();
      push(t('已创建项目 {name}', { name: info.name }), 'ok');
    } catch (e) {
      setError(errorText(e));
      push(errorText(e), 'err');
    } finally {
      setLoading(false);
    }
  };

  const refreshProject = useCallback(async () => {
    const current = project;
    if (!current) return;
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
    try {
      const info = await get<ProjectInfo>('/api/project?id=' + enc(current.id || current.name));
      // Revision-only changes come through the editor's own revision callback;
      // skip the state update entirely when nothing in the manifest changed.
      setProject((previous) => (previous && sameProjectInfo(previous, info) ? previous : info));
      setActiveId((previous) => {
        if (previous && info.timelines.some((tl) => tl.id === previous)) return previous;
        const next = info.defaultTimeline || info.timelines[0]?.id || '';
        try {
          localStorage.setItem('vivat.projectActive.' + info.root, next);
        } catch {
          /* ignore */
        }
        return next;
      });
    } catch {
      /* keep current project view; next poll retries */
    }
  }, [project]);

  useEffect(() => {
    if (!project) return;
    const timer = window.setInterval(() => void refreshProject(), 3000);
    return () => window.clearInterval(timer);
  }, [project, refreshProject]);

  const activeTimeline: ProjectTimelineInfo | null = useMemo(() => {
    if (!project) return null;
    return project.timelines.find((tl) => tl.id === activeId)
      || project.timelines.find((tl) => tl.id === project.defaultTimeline)
      || project.timelines[0]
      || null;
  }, [project, activeId]);

  const projectContext: ProjectContext | null = useMemo(() => {
    if (!project) return null;
    return {
      root: project.root,
      name: project.name,
      manifest: 'vivat.project.json',
      defaultTimeline: project.defaultTimeline,
      timelines: project.timelines.map((tl) => ({ id: tl.id, name: tl.name, revision: tl.revision })),
    };
  }, [project]);

  const selectTab = (id: string) => {
    setActiveId(id);
    if (project) {
      try {
        localStorage.setItem('vivat.projectActive.' + project.root, id);
      } catch {
        /* ignore */
      }
    }
  };

  const handleRevisionChange = useCallback((timelineId: string, revision: number) => {
    setProject((previous) => {
      if (!previous) return previous;
      let changed = false;
      const timelines = previous.timelines.map((tl) => {
        if (tl.id === timelineId && tl.revision !== revision) {
          changed = true;
          return { ...tl, revision };
        }
        return tl;
      });
      return changed ? { ...previous, timelines } : previous;
    });
  }, []);

  const openDialog = (mode: DialogMode) => {
    if (mode === 'project-rename') {
      if (!project) return;
      setDialogName(project.name);
    } else if (mode === 'new') {
      if (!project) return;
      setDialogName('');
    } else if (mode === 'duplicate' && activeTimeline) {
      setDialogName(`${activeTimeline.name} copy`);
    } else if (mode === 'rename' && activeTimeline) {
      setDialogName(activeTimeline.name);
    } else {
      return;
    }
    setDialog(mode);
  };

  const submitDialog = async () => {
    if (!project || !dialog) return;
    const timelineName = dialogName.trim();
    if (dialog === 'rename' && !timelineName) {
      push(t('显示名称不能为空'), 'err');
      return;
    }
    if (dialog === 'project-rename' && !timelineName) {
      push(t('先输入项目名称'), 'err');
      return;
    }
    setDialogBusy(true);
    try {
      if (dialog === 'project-rename') {
        const info = await post<ProjectInfo>('/api/project/rename', {
          project: project.id || project.name, name: timelineName,
        });
        setProject(info);
        try {
          localStorage.setItem('vivat.projectName', info.name);
        } catch {
          /* ignore */
        }
        void loadProjects();
        push(t('项目已重命名为 {name}', { name: info.name }), 'ok');
      } else if (dialog === 'new') {
        const res = await post<{ ok: boolean; timeline: ProjectTimelineInfo }>('/api/project/timeline/create', {
          project: project.id || project.name, name: timelineName,
        });
        await refreshProject();
        selectTab(res.timeline?.id || '');
      } else if (dialog === 'duplicate' && activeTimeline) {
        const res = await post<{ ok: boolean; timeline: ProjectTimelineInfo }>('/api/project/timeline/duplicate', {
          project: project.id || project.name, from: activeTimeline.id, name: timelineName,
        });
        await refreshProject();
        selectTab(res.timeline?.id || '');
      } else if (dialog === 'rename' && activeTimeline) {
        await post('/api/project/timeline/rename', {
          project: project.id || project.name, id: activeTimeline.id, name: timelineName,
        });
        await refreshProject();
      }
      setDialog(null);
    } catch (e) {
      push(errorText(e), 'err');
    } finally {
      setDialogBusy(false);
    }
  };

  const removeActive = async () => {
    if (!project || !activeTimeline) return;
    const other = project.timelines.filter((tl) => tl.id !== activeTimeline.id);
    if (other.length === 0) {
      push(t('项目至少保留一条时间线'), 'err');
      return;
    }
    if (!window.confirm(t('删除时间线「{title}」({id}) 及其目录？', { title: activeTimeline.name, id: activeTimeline.id }))) return;
    try {
      const info = await post<ProjectInfo>('/api/project/timeline/remove', {
        project: project.id || project.name, id: activeTimeline.id,
      });
      setProject(info);
      selectTab(info.defaultTimeline || info.timelines[0]?.id || '');
      push(t('已删除时间线 {id}', { id: activeTimeline.id }), 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const activeIndex = project && activeTimeline
    ? project.timelines.findIndex((tl) => tl.id === activeTimeline.id)
    : -1;

  const moveActive = async (to: number) => {
    if (!project || !activeTimeline) return;
    try {
      const info = await post<ProjectInfo>('/api/project/timeline/move', {
        project: project.id || project.name, id: activeTimeline.id, to,
      });
      setProject(info);
      push(t('已调整时间线排序'), 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const openExportDialog = () => {
    if (!project || !activeTimeline) return;
    setExportIds([activeTimeline.id]);
    setExportContainer('mp4');
    setExportPreset('project');
    setExportQuality('');
    setExportLoudness('');
    setExportResults([]);
    setExportProgress('');
    setExportOpen(true);
  };

  const toggleExportId = (id: string) => {
    setExportIds((previous) => (previous.includes(id) ? previous.filter((item) => item !== id) : [...previous, id]));
  };

  const submitExport = async () => {
    if (!project) return;
    const selected = project.timelines.filter((tl) => exportIds.includes(tl.id));
    if (selected.length === 0) {
      push(t('至少勾选一条时间线'), 'err');
      return;
    }
    setExportBusy(true);
    setExportResults([]);
    const rows: ExportResultRow[] = [];
    for (let i = 0; i < selected.length; i += 1) {
      const tl = selected[i]!;
      setExportProgress(t('正在导出 {title}（{i}/{n}）…', { title: tl.name, i: i + 1, n: selected.length }));
      try {
        const result = await post<{
          asset?: Asset;
          bytes?: number;
          duration?: number;
          mime?: string;
          loudness?: { target: number; integratedLufs: number | null } | null;
        }>(
          '/api/timeline/export',
          {
            path: tl.path,
            container: exportContainer,
            preset: exportPreset,
            ...(exportQuality ? { quality: exportQuality } : {}),
            ...(exportLoudness ? { loudness_target: Number(exportLoudness) } : {}),
          },
        );
        rows.push({ timelineId: tl.id, name: tl.name, ok: true, result });
      } catch (e) {
        rows.push({ timelineId: tl.id, name: tl.name, ok: false, error: errorText(e) });
      }
      setExportResults([...rows]);
    }
    setExportBusy(false);
    setExportProgress('');
    const okCount = rows.filter((row) => row.ok).length;
    push(t('导出完成：{ok}/{n} 条成功', { ok: okCount, n: selected.length }), okCount === selected.length ? 'ok' : 'err');
  };

  const nleActive = Boolean(project && activeTimeline);

  useEffect(() => {
    onNleChange?.(nleActive);
    return () => {
      if (nleActive) onNleChange?.(false);
    };
  }, [onNleChange, nleActive]);

  const closeProject = () => {
    setProject(null);
    setActiveId('');
    setError('');
    setMenuOpen(false);
    try {
      localStorage.removeItem('vivat.projectName');
      localStorage.removeItem('vivat.projectId');
    } catch {
      /* ignore */
    }
  };

  /* ── Project index ─────────────────────────────────────────────────── */
  if (!nleActive) {
    return (
      <div className="projects-page">
        <div className="projects-index">
          <div className="page-head">
            <div>
              <h1 className="page-title">{t('项目')}</h1>
              <div className="page-sub">{t('每个项目都有共享的素材、字体、模板与多条时间线，保存在本地项目库。')}</div>
            </div>
            <div className="page-actions">
              <button type="button" className="icon-btn" onClick={() => void loadProjects()} title={t('刷新项目列表')} aria-label={t('刷新项目列表')}>
                <Icon name="refresh" size={15} />
              </button>
            </div>
          </div>

          {error && <div className="nle-banner err">{error}</div>}

          <div className="project-cards">
            {projects.map((item) => (
              <button
                key={item.id || item.root}
                type="button"
                className="project-card"
                title={item.root}
                onClick={() => void openProjectByName(item.name)}
              >
                <span className="pc-name">{item.name}</span>
                <span className="pc-meta">{t('{n} 条时间线', { n: item.timelines?.length ?? 0 })}{item.stories?.length ? ` · ${t('{n} 个故事', { n: item.stories.length })}` : ''}</span>
              </button>
            ))}
            {creating ? (
              <div className="project-create-card">
                <input
                  autoFocus
                  value={nameDraft}
                  onChange={(e) => setNameDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') void createProject();
                    if (e.key === 'Escape') {
                      setCreating(false);
                      setNameDraft('');
                    }
                  }}
                  placeholder={t('项目名称，例如 我的短剧')}
                  aria-label={t('项目名称')}
                />
                <div className="row" style={{ justifyContent: 'flex-end' }}>
                  <button type="button" className="sm ghost" onClick={() => { setCreating(false); setNameDraft(''); }}>
                    {t('取消')}
                  </button>
                  <button type="button" className="sm primary" disabled={loading} onClick={() => void createProject()}>
                    {loading ? t('创建中…') : t('创建')}
                  </button>
                </div>
              </div>
            ) : (
              <button type="button" className="project-card new" onClick={() => setCreating(true)}>
                <Icon name="plus" size={20} />
                <span>{t('新建项目')}</span>
              </button>
            )}
          </div>

          {storeDir && <div className="muted" style={{ fontSize: 11 }}>{t('项目库：{dir}', { dir: storeDir })}</div>}
        </div>
      </div>
    );
  }

  /* ── NLE workspace (full screen) ───────────────────────────────────── */
  return (
    <div className="projects-page nle-mode">
      <div className="project-header">
        <div className="ph-left">
          <button type="button" className="icon-btn" onClick={closeProject} title={t('返回项目列表')} aria-label={t('返回项目列表')}>
            <Icon name="arrow-left" size={16} />
          </button>
          <img className="nle-header-logo" src="/brand/logo-mark.svg" alt="" />
          <span className="ph-name" title={`${project!.name}\n${project!.root}`}>{project!.name}</span>
        </div>
        <div className="project-tabs" role="tablist" aria-label={t('时间线')}>
          {project!.timelines.map((tl) => (
            <button
              key={tl.id}
              type="button"
              role="tab"
              aria-selected={tl.id === activeTimeline!.id}
              className={`project-tab${tl.id === activeTimeline!.id ? ' active' : ''}`}
              onClick={() => selectTab(tl.id)}
              title={`${tl.name} · ${tl.id} · rev ${tl.revision}`}
            >
              <span className="project-tab-title">{tl.name}</span>
            </button>
          ))}
          <button type="button" className="project-tab project-tab-add" onClick={() => openDialog('new')} title={t('新建时间线')} aria-label={t('新建时间线')}>
            <Icon name="plus" size={14} />
          </button>
        </div>
        <div className="ph-actions">
          <button type="button" className="sm" onClick={openExportDialog}>
            <Icon name="download" size={13} /> {t('导出')}
          </button>
          <button type="button" className="icon-btn" onClick={() => setMenuOpen((v) => !v)} title={t('更多')} aria-label={t('更多操作')} aria-expanded={menuOpen}>
            <Icon name="more" size={16} />
          </button>
          {menuOpen && (
            <>
              <div className="menu-scrim" onClick={() => setMenuOpen(false)} />
              <div className="menu" role="menu">
                <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); openDialog('duplicate'); }}>{t('复制为…')}</button>
                <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); openDialog('rename'); }}>{t('重命名')}</button>
                {activeIndex > 0 && (
                  <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); void moveActive(0); }}>{t('设为默认时间线')}</button>
                )}
                {activeIndex > 0 && (
                  <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); void moveActive(activeIndex - 1); }}>{t('上移')}</button>
                )}
                {project && activeIndex >= 0 && activeIndex < project.timelines.length - 1 && (
                  <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); void moveActive(activeIndex + 1); }}>{t('下移')}</button>
                )}
                <hr />
                <button type="button" role="menuitem" onClick={() => { setMenuOpen(false); openDialog('project-rename'); }}>{t('重命名项目')}</button>
                <button type="button" role="menuitem" className="danger" disabled={project!.timelines.length <= 1} onClick={() => { setMenuOpen(false); void removeActive(); }}>{t('删除时间线')}</button>
              </div>
            </>
          )}
        </div>
      </div>

      {error && <div className="nle-banner err" style={{ margin: '8px 14px 0' }}>{error}</div>}

      <div className="project-workspace">
        <div className="project-bin-col">
          {project!.stories && project!.stories.length > 0 && (
            <div className="card" style={{ marginBottom: 10 }}>
              <div className="story-row" style={{ justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
                <b>{t('项目故事')}</b>
                <button
                  type="button"
                  className="btn ghost small"
                  onClick={() => {
                    try {
                      localStorage.setItem('vivat.story.project', project!.name);
                    } catch {
                      /* ignore */
                    }
                    location.hash = '#story';
                  }}
                >
                  {t('打开故事页')}
                </button>
              </div>
              {project!.stories.map((st) => (
                <div key={st.id} style={{ display: 'flex', flexDirection: 'column', gap: 2, padding: '5px 0', borderTop: '1px solid var(--line-soft)' }}>
                  <span style={{ fontSize: 12.5, fontWeight: 550 }}>{st.name}</span>
                  <span className="muted small">{st.id}{st.timelineIds?.length ? ` · ${t('时间线 {n}', { n: st.timelineIds.length })}` : ''}</span>
                </div>
              ))}
            </div>
          )}
          <ProjectBin
            projectRef={project!.id || project!.name}
            timelinePath={activeTimeline!.path}
            editorRef={editorRef}
            assets={assets}
          />
        </div>
        <div className="project-editor-col">
          <TimelineEditor
            key={activeTimeline!.id}
            ref={editorRef}
            timelinePath={activeTimeline!.path}
            timelineId={activeTimeline!.id}
            timelineName={activeTimeline!.name}
            projectContext={projectContext}
            onRevisionChange={(rev) => handleRevisionChange(activeTimeline!.id, rev)}
          />
        </div>
      </div>

      {exportOpen && (
        <div className="nle-modal-backdrop" onPointerDown={() => !exportBusy && setExportOpen(false)}>
          <div className="nle-modal project-export-modal" role="dialog" aria-label={t('导出时间线')} onPointerDown={(e) => e.stopPropagation()}>
            <h3>{t('导出时间线')}</h3>
            <div className="muted" style={{ fontSize: 12 }}>
              {t('勾选要导出的时间线，结果会存入作品库。')}
            </div>
            <div className="project-export-list">
              {project!.timelines.map((tl) => (
                <label key={tl.id} className="project-export-row">
                  <input
                    type="checkbox"
                    checked={exportIds.includes(tl.id)}
                    disabled={exportBusy}
                    onChange={() => toggleExportId(tl.id)}
                  />
                  <span className="project-export-name">
                    <strong>{tl.name}</strong>
                    <code>{tl.id}</code>
                  </span>
                  <span className="muted" style={{ fontSize: 11 }}>rev {tl.revision}</span>
                </label>
              ))}
            </div>
            <div className="row" style={{ marginTop: 2 }}>
              <button
                type="button"
                className="sm ghost"
                disabled={exportBusy}
                onClick={() => setExportIds(exportIds.length === project!.timelines.length ? [] : project!.timelines.map((tl) => tl.id))}
              >
                {exportIds.length === project!.timelines.length ? t('取消全选') : t('全选')}
              </button>
              <span className="muted" style={{ fontSize: 12 }}>{t('已选 {n} 条', { n: exportIds.length })}</span>
            </div>
            <div className="settings-grid">
              <label className="field">
                <span className="lab">{t('容器')}</span>
                <select value={exportContainer} disabled={exportBusy} onChange={(e) => setExportContainer(e.target.value)}>
                  <option value="mp4">mp4</option>
                  <option value="webm">webm</option>
                  <option value="mp3">mp3</option>
                </select>
              </label>
              <label className="field">
                <span className="lab">{t('预设')}</span>
                <select value={exportPreset} disabled={exportBusy} onChange={(e) => setExportPreset(e.target.value)}>
                  <option value="project">project</option>
                  <option value="vertical">vertical</option>
                  <option value="vertical-lite">vertical-lite</option>
                  <option value="square">square</option>
                  <option value="landscape">landscape</option>
                </select>
              </label>
              <label className="field">
                <span className="lab">{t('画质')}</span>
                <select value={exportQuality} disabled={exportBusy} onChange={(e) => setExportQuality(e.target.value)}>
                  <option value="">{t('默认')}</option>
                  <option value="low">low</option>
                  <option value="medium">medium</option>
                  <option value="high">high</option>
                  <option value="very-high">very-high</option>
                </select>
              </label>
              <label className="field">
                <span className="lab">{t('响度标准化')}</span>
                <select value={exportLoudness} disabled={exportBusy} onChange={(e) => setExportLoudness(e.target.value)}>
                  <option value="">{t('原样导出')}</option>
                  <option value="-14">{t('-14 LUFS（短视频）')}</option>
                  <option value="-16">{t('-16 LUFS（播客）')}</option>
                  <option value="-23">{t('-23 LUFS（广播）')}</option>
                </select>
              </label>
            </div>
            {exportProgress && <div className="nle-banner info">{exportProgress}</div>}
            {exportResults.length > 0 && (
              <div className="project-export-results">
                {exportResults.map((row) => (
                  <div key={row.timelineId} className={`project-export-result ${row.ok ? 'ok' : 'err'}`}>
                    <div className="row" style={{ justifyContent: 'space-between' }}>
                      <strong>{row.name} <code className="mono" style={{ color: 'var(--ink-3)', fontWeight: 400 }}>{row.timelineId}</code></strong>
                      <span className={`badge ${row.ok ? 'ok' : 'err'}`}>{row.ok ? t('完成') : t('失败')}</span>
                    </div>
                    {row.ok && row.result?.asset && (
                      <>
                        <div className="muted" style={{ fontSize: 11 }}>
                          {row.result.mime} · {row.result.bytes ?? row.result.asset.size} bytes
                          {typeof row.result.duration === 'number' ? ` · ${row.result.duration.toFixed(2)}s` : ''} · {row.result.asset.id}
                        </div>
                        {row.result.loudness && (
                          <div className="muted" style={{ fontSize: 11 }}>
                            {t('响度目标 {t} LUFS · 实际 {a} LUFS', {
                              t: row.result.loudness.target,
                              a:
                                row.result.loudness.integratedLufs == null
                                  ? '—'
                                  : row.result.loudness.integratedLufs.toFixed(1),
                            })}
                          </div>
                        )}
                        <MediaPreview asset={row.result.asset} />
                      </>
                    )}
                    {!row.ok && <div className="nle-banner err">{row.error}</div>}
                  </div>
                ))}
              </div>
            )}
            <div className="row" style={{ justifyContent: 'flex-end', marginTop: 4 }}>
              <button type="button" onClick={() => setExportOpen(false)} disabled={exportBusy}>{t('关闭')}</button>
              <button type="button" className="primary" disabled={exportBusy || exportIds.length === 0} onClick={() => void submitExport()}>
                {exportBusy ? t('导出中…') : t('导出选中（{n}）', { n: exportIds.length })}
              </button>
            </div>
          </div>
        </div>
      )}

      {dialog && (
        <div className="nle-modal-backdrop" onPointerDown={() => !dialogBusy && setDialog(null)}>
          <div className="nle-modal" role="dialog" onPointerDown={(e) => e.stopPropagation()}>
            <h3>{dialog === 'project-rename' ? t('重命名项目') : dialog === 'new' ? t('新建时间线') : dialog === 'duplicate' ? t('复制时间线') : t('重命名时间线')}</h3>
            <label className="field">
              <span className="lab">{dialog === 'project-rename' ? t('项目名称') : t('名称（可留空，自动命名为 时间线 NN；时间线 ID 由系统生成且不可变）')}</span>
              <input
                value={dialogName}
                onChange={(e) => setDialogName(e.target.value)}
                placeholder={dialog === 'project-rename' ? t('项目名称，例如 我的短剧') : t('竖版 9:16 / 第 2 集')}
                autoFocus
                onKeyDown={(e) => e.key === 'Enter' && void submitDialog()}
              />
            </label>
            <div className="row dialog-actions">
              <button type="button" onClick={() => setDialog(null)} disabled={dialogBusy}>{t('取消')}</button>
              <button type="button" className="primary" disabled={dialogBusy} onClick={() => void submitDialog()}>
                {dialogBusy ? t('处理中…') : t('确定')}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
