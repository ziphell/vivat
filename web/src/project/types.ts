export interface ProjectTimelineInfo {
  id: string;
  title: string;
  path: string;
  dir: string;
  revision: number;
  duration: number;
  fps?: number;
  width?: number;
  height?: number;
  modifiedAt?: string;
  warnings?: string[];
}

export interface ProjectInfo {
  ok: boolean;
  root: string;
  manifestPath: string;
  name: string;
  defaultTimeline: string;
  timelines: ProjectTimelineInfo[];
  warnings?: string[];
}

export interface ProjectContext {
  root: string;
  name: string;
  manifest: string;
  defaultTimeline: string;
  timelines: { id: string; title: string; revision: number }[];
}
