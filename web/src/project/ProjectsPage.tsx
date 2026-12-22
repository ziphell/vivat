import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ApiError, get, post, put, type Asset } from '../api';
import { MediaPreview } from '../components/MediaCard';
import { errorText, useToast } from '../components/Toast';
import { TimelineEditor, type TimelineEditorHandle } from '../nle/TimelineEditor.tsx';
import { AgentSidebar } from '../nle/AgentSidebar';
import { createPlayheadStore, type PlayheadStore } from '../nle/preview/playhead.tsx';
import type { NleSelection } from '../nle/selection.ts';
import { ProjectBin } from './ProjectBin.tsx';
import type { ProjectContext, ProjectInfo, ProjectListResponse, ProjectTimelineInfo } from './types.ts';
import './project.css';

type DialogMode = 'new' | 'duplicate' | 'rename';

interface ExportResultRow {
  timelineId: string;
  title: string;
  ok: boolean;
  result?: { asset?: Asset; bytes?: number; duration?: number; mime?: string };
  error?: string;
}

const enc = (value: string) => encodeURIComponent(value);

export default function ProjectsPage() {
  const push = useToast();
  const [pathDraft, setPathDraft] = useState(() => {
    try {
      return localStorage.getItem('vivat.projectPath') || localStorage.getItem('vivat.timelinePath') || '';
    } catch {
      return '';
    }
  });
  const [nameDraft, setNameDraft] = useState('');
  const [projects, setProjects] = useState<ProjectInfo[]>([]);
  const [storeDir, setStoreDir] = useState('');
  const [project, setProject] = useState<ProjectInfo | null>(null);
  const [standalonePath, setStandalonePath] = useState('');
  const [activeId, setActiveId] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [dialog, setDialog] = useState<DialogMode | null>(null);
  const [dialogId, setDialogId] = useState('');
  const [dialogTitle, setDialogTitle] = useState('');
  const [dialogBusy, setDialogBusy] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [exportIds, setExportIds] = useState<string[]>([]);
  const [exportContainer, setExportContainer] = useState('mp4');
  const [exportPreset, setExportPreset] = useState('project');
  const [exportQuality, setExportQuality] = useState('');
  const [exportBusy, setExportBusy] = useState(false);
  const [exportProgress, setExportProgress] = useState('');
  const [exportResults, setExportResults] = useState<ExportResultRow[]>([]);
  const editorRef = useRef<TimelineEditorHandle | null>(null);
  const autoOpenedRef = useRef(false);
  const fallbackPlayhead = useMemo(() => createPlayheadStore(0), []);
  const [editorContext, setEditorContext] = useState<{
    timelinePath: string;
    revision: number;
    selection: NleSelection | null;
    playheadStore: PlayheadStore;
  } | null>(null);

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
    setStandalonePath('');
    setPathDraft(root);
    setError('');
    try {
      localStorage.setItem('vivat.projectPath', root);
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

  const openProjectByName = useCallback(async (name: string, preferred?: string) => {
    const ref = name.trim();
    if (!ref) return;
    setLoading(true);
    setError('');
    try {
      const info = await get<ProjectInfo>('/api/project?name=' + enc(ref));
      rememberProject(info.root, info, preferred);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setLoading(false);
    }
  }, []);

  const openProjectPath = useCallback(async (raw: string, preferred?: string) => {
    const root = raw.trim();
    if (!root) {
      setError('请输入项目文件夹路径或独立时间线路径');
      return;
    }
    setLoading(true);
    setError('');
    try {
      const info = await get<ProjectInfo>('/api/project?path=' + enc(root));
      rememberProject(info.root, info, preferred);
    } catch (e) {
      // Standalone timeline compatibility: a directory with index.tlml.html and no project manifest.
      if (e instanceof ApiError && (e.status === 404 || e.status === 400)) {
        try {
          await get('/api/timeline/doc?path=' + enc(root));
          setProject(null);
          setStandalonePath(root);
          setError('');
          try {
            localStorage.setItem('vivat.timelinePath', root);
            localStorage.removeItem('vivat.projectPath');
            localStorage.removeItem('vivat.projectName');
            localStorage.removeItem('vivat.projectId');
          } catch {
            /* ignore */
          }
          return;
        } catch {
          /* report the project error below */
        }
      }
      setError(errorText(e));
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
    let storedName = '';
    let storedPath = '';
    try {
      storedName = localStorage.getItem('vivat.projectName') || localStorage.getItem('vivat.projectId') || '';
      storedPath = localStorage.getItem('vivat.projectPath') || localStorage.getItem('vivat.timelinePath') || '';
    } catch {
      storedName = '';
      storedPath = '';
    }
    if (storedName) void openProjectByName(storedName);
    else if (storedPath) void openProjectPath(storedPath);
  }, [openProjectByName, openProjectPath]);

  const createProject = async () => {
    const name = nameDraft.trim();
    if (!name) {
      push('先输入项目名称', 'err');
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
      setPathDraft(info.root);
      setNameDraft('');
      void loadProjects();
      push(`已创建项目 ${info.name}`, 'ok');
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
    try {
      const info = await get<ProjectInfo>('/api/project?path=' + enc(current.root));
      setProject(info);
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
      timelines: project.timelines.map((tl) => ({ id: tl.id, title: tl.title, revision: tl.revision })),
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
    if (!activeTimeline && mode !== 'new') return;
    if (mode === 'new') {
      setDialogId('');
      setDialogTitle('');
    } else if (mode === 'duplicate' && activeTimeline) {
      setDialogId(`${activeTimeline.id}-copy`);
      setDialogTitle(`${activeTimeline.title} copy`);
    } else if (mode === 'rename' && activeTimeline) {
      setDialogId(activeTimeline.id);
      setDialogTitle(activeTimeline.title);
    }
    setDialog(mode);
  };

  const submitDialog = async () => {
    if (!project || !dialog) return;
    const id = dialogId.trim();
    const title = dialogTitle.trim();
    if (dialog !== 'rename' && !id) {
      push('时间线 id 不能为空', 'err');
      return;
    }
    setDialogBusy(true);
    try {
      if (dialog === 'new') {
        await post('/api/project/timeline/create', { path: project.root, id, title });
        await refreshProject();
        selectTab(id);
      } else if (dialog === 'duplicate' && activeTimeline) {
        await post('/api/project/timeline/duplicate', {
          path: project.root, from: activeTimeline.id, to: id, title,
        });
        await refreshProject();
        selectTab(id);
      } else if (dialog === 'rename' && activeTimeline) {
        await post('/api/project/timeline/rename', {
          path: project.root, id: activeTimeline.id, title,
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
      push('项目至少保留一条时间线', 'err');
      return;
    }
    if (!window.confirm(`删除时间线「${activeTimeline.title}」(${activeTimeline.id}) 及其目录？`)) return;
    try {
      const info = await post<ProjectInfo>('/api/project/timeline/remove', {
        path: project.root, id: activeTimeline.id,
      });
      setProject(info);
      selectTab(info.defaultTimeline || info.timelines[0]?.id || '');
      push(`已删除时间线 ${activeTimeline.id}`, 'ok');
    } catch (e) {
      push(errorText(e), 'err');
    }
  };

  const setDefaultActive = async () => {
    if (!project || !activeTimeline) return;
    try {
      const info = await put<ProjectInfo>('/api/project/default', {
        path: project.root, id: activeTimeline.id,
      });
      setProject(info);
      push(`默认时间线已设为 ${activeTimeline.id}`, 'ok');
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
    setExportResults([]);
    setExportProgress('');
    setExportOpen(true);
  };

  const toggleExportId = (id: string) => {
    setExportIds((previous) => previous.includes(id) ? previous.filter((item) => item !== id) : [...previous, id]);
  };

  const submitExport = async () => {
    if (!project) return;
    const selected = project.timelines.filter((tl) => exportIds.includes(tl.id));
    if (selected.length === 0) {
      push('至少勾选一条时间线', 'err');
      return;
    }
    setExportBusy(true);
    setExportResults([]);
    const rows: ExportResultRow[] = [];
    for (let i = 0; i < selected.length; i += 1) {
      const tl = selected[i];
      setExportProgress(`正在导出 ${tl.title}（${i + 1}/${selected.length}）…`);
      try {
        const result = await post<{ asset?: Asset; bytes?: number; duration?: number; mime?: string }>(
          '/api/timeline/export',
          {
            path: tl.path,
            container: exportContainer,
            preset: exportPreset,
            ...(exportQuality ? { quality: exportQuality } : {}),
          },
        );
        rows.push({ timelineId: tl.id, title: tl.title, ok: true, result });
      } catch (e) {
        rows.push({ timelineId: tl.id, title: tl.title, ok: false, error: errorText(e) });
      }
      setExportResults([...rows]);
    }
    setExportBusy(false);
    setExportProgress('');
    const okCount = rows.filter((row) => row.ok).length;
    push(`导出完成：${okCount}/${selected.length} 条成功`, okCount === selected.length ? 'ok' : 'err');
  };

  const handleProjectRenamed = useCallback(() => {
    void refreshProject();
  }, [refreshProject]);

  const handleAgentTimelineChanged = useCallback(() => {
    editorRef.current?.refreshFromAgent();
    void refreshProject();
  }, [refreshProject]);

  const contextForActive = editorContext && activeTimeline && editorContext.timelinePath === activeTimeline.path
    ? editorContext
    : null;

  return (
    <div className="projects-page">
      <div className="projects-topbar">
        <div className="projects-store-row">
          <strong>项目</strong>
          <div className="projects-store-list">
            {projects.map((item) => (
              <button
                key={item.id || item.root}
                type="button"
                className={`project-pick ${project?.root === item.root ? 'active' : ''}`}
                title={item.root}
                onClick={() => void openProjectByName(item.name)}
              >
                <span>{item.name}</span>
                <span className="muted">{item.timelines?.length ?? 0} 条时间线</span>
              </button>
            ))}
            {projects.length === 0 && <span className="muted">暂无项目 — 在下方输入名称创建</span>}
          </div>
          <button type="button" className="sm ghost" onClick={() => void loadProjects()} title="刷新项目列表">↻</button>
          {project && (
            <button
              type="button"
              className="sm"
              onClick={() => {
                setProject(null);
                setActiveId('');
                setStandalonePath('');
                setError('');
                try {
                  localStorage.removeItem('vivat.projectName');
                  localStorage.removeItem('vivat.projectId');
                  localStorage.removeItem('vivat.projectPath');
                } catch {
                  /* ignore */
                }
              }}
            >
              项目列表
            </button>
          )}
        </div>
        <div className="projects-path-row">
          <label className="field grow">
            <span className="lab">新建项目名称（项目按名称点名，存放在本地项目库）</span>
            <input
              value={nameDraft}
              onChange={(e) => setNameDraft(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && void createProject()}
              placeholder="我的短剧"
            />
          </label>
          <div className="projects-path-actions">
            <button type="button" className="primary" disabled={loading} onClick={() => void createProject()}>
              {loading ? '处理中…' : '创建项目'}
            </button>
          </div>
        </div>
        <details className="projects-open-folder">
          <summary className="muted">打开已有项目文件夹 / 独立时间线（高级）{storeDir ? ` · 项目库 ${storeDir}` : ''}</summary>
          <div className="projects-path-row" style={{ marginTop: 6 }}>
            <label className="field grow">
              <span className="lab">文件夹路径（含 vivat.project.json）或独立时间线路径</span>
              <input
                value={pathDraft}
                onChange={(e) => setPathDraft(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && void openProjectPath(pathDraft)}
                placeholder="C:\path\to\my-series   or   C:\path\to\cut"
              />
            </label>
            <div className="projects-path-actions">
              <button type="button" disabled={loading} onClick={() => void openProjectPath(pathDraft)}>
                打开路径
              </button>
            </div>
          </div>
        </details>
        {error && <div className="nle-banner err">{error}</div>}
      </div>

      {!project && !standalonePath && (
        <div className="nle-empty">
          <h2>Projects</h2>
          <p className="muted">
            一个项目包含多条时间线（tabs），共享 <code>media/</code>、<code>fonts/</code>、<code>templates/</code> 和项目 Agent 上下文。
            点击上方项目名称打开已有项目，或输入名称后点 <strong>创建项目</strong>；项目保存在 <code>$VIVAT_HOME/projects</code>，所有命令都可用项目名点名。
          </p>
        </div>
      )}

      {standalonePath && !project && (
        <div className="projects-standalone">
          <div className="nle-banner info">
            <span>独立时间线：{standalonePath}</span>
            <button type="button" className="sm" onClick={() => { setStandalonePath(''); setPathDraft(''); }}>
              返回项目
            </button>
          </div>
          <TimelineEditor timelinePath={standalonePath} />
        </div>
      )}

      {project && activeTimeline && (
        <div className="project-shell">
          <div className="project-header card">
            <div className="project-title-row">
              <div className="project-title">
                <strong>{project.name}</strong>
                <span className="badge">Project</span>
                <code className="project-root" title={project.root}>{project.root}</code>
              </div>
              <div className="project-actions">
                <button type="button" className="sm primary" onClick={() => openDialog('new')}>+ 新建时间线</button>
                <button type="button" className="sm" onClick={openExportDialog}>导出…</button>
                <button type="button" className="sm" onClick={() => openDialog('duplicate')}>复制为…</button>
                <button type="button" className="sm" onClick={() => openDialog('rename')}>重命名</button>
                {activeTimeline.id !== project.defaultTimeline && (
                  <button type="button" className="sm" onClick={() => void setDefaultActive()}>设为默认</button>
                )}
                <button type="button" className="sm danger" onClick={() => void removeActive()}>删除时间线</button>
              </div>
            </div>
            <div className="project-tabs" role="tablist" aria-label="Timeline tabs">
              {project.timelines.map((tl) => (
                <button
                  key={tl.id}
                  type="button"
                  role="tab"
                  aria-selected={tl.id === activeTimeline.id}
                  className={`project-tab ${tl.id === activeTimeline.id ? 'active' : ''}`}
                  onClick={() => selectTab(tl.id)}
                  title={`${tl.id} · ${tl.path}`}
                >
                  <span className="project-tab-title">
                    {tl.id === project.defaultTimeline ? '★ ' : ''}{tl.title}
                  </span>
                  <span className="project-tab-meta">rev {tl.revision}</span>
                </button>
              ))}
            </div>
          </div>

          <div className="project-workspace">
            <div className="project-bin-col">
              <ProjectBin
                projectRoot={project.root}
                timelinePath={activeTimeline.path}
                editorRef={editorRef}
              />
            </div>
            <div className="project-editor-col">
              <TimelineEditor
                key={activeTimeline.id}
                ref={editorRef}
                timelinePath={activeTimeline.path}
                timelineId={activeTimeline.id}
                timelineTitle={activeTimeline.title}
                projectContext={projectContext}
                onProjectChanged={handleProjectRenamed}
                onRevisionChange={(rev) => handleRevisionChange(activeTimeline.id, rev)}
                onContextChange={setEditorContext}
                hideAgent
              />
            </div>
            <div className="project-agent-col">
              <AgentSidebar
                timelinePath={activeTimeline.path}
                timelineId={activeTimeline.id}
                timelineTitle={activeTimeline.title}
                projectContext={projectContext}
                revision={activeTimeline.revision}
                selection={contextForActive?.selection ?? null}
                playheadStore={contextForActive?.playheadStore ?? fallbackPlayhead}
                onTimelineChanged={handleAgentTimelineChanged}
              />
            </div>
          </div>
        </div>
      )}

      {exportOpen && project && (
        <div className="nle-modal-backdrop" onPointerDown={() => !exportBusy && setExportOpen(false)}>
          <div className="nle-modal card project-export-modal" onPointerDown={(e) => e.stopPropagation()}>
            <h3 style={{ marginTop: 0 }}>导出时间线（点名导出）</h3>
            <div className="muted" style={{ fontSize: 12, marginBottom: 8 }}>
              勾选要导出的时间线（按名称 / id），一次可导出多条，结果会存入本地资产库。
            </div>
            <div className="project-export-list">
              {project.timelines.map((tl) => (
                <label key={tl.id} className="project-export-row">
                  <input
                    type="checkbox"
                    checked={exportIds.includes(tl.id)}
                    disabled={exportBusy}
                    onChange={() => toggleExportId(tl.id)}
                  />
                  <span className="project-export-name">
                    <strong>{tl.title}</strong>
                    <code>{tl.id}</code>
                  </span>
                  <span className="muted">rev {tl.revision}</span>
                </label>
              ))}
            </div>
            <div className="row" style={{ marginTop: 6 }}>
              <button
                type="button"
                className="sm ghost"
                disabled={exportBusy}
                onClick={() => setExportIds(exportIds.length === project.timelines.length ? [] : project.timelines.map((tl) => tl.id))}
              >
                {exportIds.length === project.timelines.length ? '取消全选' : '全选'}
              </button>
              <span className="muted" style={{ fontSize: 12 }}>已选 {exportIds.length} 条</span>
            </div>
            <div className="projects-path-row" style={{ marginTop: 10 }}>
              <label className="field">
                <span className="lab">容器</span>
                <select value={exportContainer} disabled={exportBusy} onChange={(e) => setExportContainer(e.target.value)}>
                  <option value="mp4">mp4</option>
                  <option value="webm">webm</option>
                  <option value="mp3">mp3</option>
                </select>
              </label>
              <label className="field">
                <span className="lab">预设</span>
                <select value={exportPreset} disabled={exportBusy} onChange={(e) => setExportPreset(e.target.value)}>
                  <option value="project">project</option>
                  <option value="vertical">vertical</option>
                  <option value="vertical-lite">vertical-lite</option>
                  <option value="square">square</option>
                  <option value="landscape">landscape</option>
                </select>
              </label>
              <label className="field">
                <span className="lab">画质</span>
                <select value={exportQuality} disabled={exportBusy} onChange={(e) => setExportQuality(e.target.value)}>
                  <option value="">默认</option>
                  <option value="low">low</option>
                  <option value="medium">medium</option>
                  <option value="high">high</option>
                  <option value="very-high">very-high</option>
                </select>
              </label>
            </div>
            {exportProgress && <div className="nle-banner info" style={{ marginTop: 10 }}>{exportProgress}</div>}
            {exportResults.length > 0 && (
              <div className="project-export-results">
                {exportResults.map((row) => (
                  <div key={row.timelineId} className={`project-export-result ${row.ok ? 'ok' : 'err'}`}>
                    <div className="row" style={{ justifyContent: 'space-between' }}>
                      <strong>{row.title} <code>{row.timelineId}</code></strong>
                      <span className={`badge ${row.ok ? 'ok' : 'err'}`}>{row.ok ? '完成' : '失败'}</span>
                    </div>
                    {row.ok && row.result?.asset && (
                      <>
                        <div className="muted" style={{ fontSize: 11 }}>
                          {row.result.mime} · {row.result.bytes ?? row.result.asset.size} bytes
                          {typeof row.result.duration === 'number' ? ` · ${row.result.duration.toFixed(2)}s` : ''} · {row.result.asset.id}
                        </div>
                        <MediaPreview asset={row.result.asset} />
                      </>
                    )}
                    {!row.ok && <div className="nle-banner err">{row.error}</div>}
                  </div>
                ))}
              </div>
            )}
            <div className="row" style={{ justifyContent: 'flex-end', marginTop: 12 }}>
              <button type="button" onClick={() => setExportOpen(false)} disabled={exportBusy}>关闭</button>
              <button type="button" className="primary" disabled={exportBusy || exportIds.length === 0} onClick={() => void submitExport()}>
                {exportBusy ? '导出中…' : `导出选中（${exportIds.length}）`}
              </button>
            </div>
          </div>
        </div>
      )}

      {dialog && (
        <div className="nle-modal-backdrop" onPointerDown={() => !dialogBusy && setDialog(null)}>
          <div className="nle-modal card" onPointerDown={(e) => e.stopPropagation()}>
            <h3 style={{ marginTop: 0 }}>
              {dialog === 'new' ? '新建时间线' : dialog === 'duplicate' ? '复制时间线' : '重命名时间线'}
            </h3>
            <label className="field">
              <span className="lab">时间线 id（小写字母/数字/连字符，创建后不可变）</span>
              <input
                value={dialogId}
                disabled={dialog !== 'new' && dialog !== 'duplicate'}
                onChange={(e) => setDialogId(e.target.value.toLowerCase())}
                placeholder="vertical / ep02"
                autoFocus={dialog !== 'rename'}
              />
            </label>
            <label className="field" style={{ marginTop: 8 }}>
              <span className="lab">显示名称</span>
              <input
                value={dialogTitle}
                onChange={(e) => setDialogTitle(e.target.value)}
                placeholder="竖版 9:16 / 第 2 集"
                autoFocus={dialog === 'rename'}
                onKeyDown={(e) => e.key === 'Enter' && void submitDialog()}
              />
            </label>
            <div className="row" style={{ justifyContent: 'flex-end', marginTop: 12 }}>
              <button type="button" onClick={() => setDialog(null)} disabled={dialogBusy}>取消</button>
              <button type="button" className="primary" disabled={dialogBusy} onClick={() => void submitDialog()}>
                {dialogBusy ? '处理中…' : '确定'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
