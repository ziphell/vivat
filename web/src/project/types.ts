export interface ProjectTimelineInfo {
  id: string;
  name: string;
  path: string;
  dir: string;
  revision: number;
  duration: number;
  fps?: number;
  width?: number;
  height?: number;
  modifiedAt?: string;
  storyId?: string;
  storyRevision?: number;
  warnings?: string[];
}

export interface StoryInfo {
  id: string;
  name: string;
  path: string;
  dir: string;
  order: number;
  timelineIds?: string[];
  warnings?: string[];
}

export interface ProjectInfo {
  ok: boolean;
  id: string;
  root: string;
  manifestPath: string;
  name: string;
  defaultTimeline: string;
  stories: StoryInfo[];
  timelines: ProjectTimelineInfo[];
  warnings?: string[];
}

export interface ProjectContext {
  root: string;
  name: string;
  manifest: string;
  defaultTimeline: string;
  timelines: { id: string; name: string; revision: number }[];
}

export interface ProjectListResponse {
  ok: boolean;
  storeDir: string;
  count: number;
  projects: ProjectInfo[];
  warnings?: string[];
}
