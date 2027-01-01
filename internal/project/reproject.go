package project

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// ReprojectOptions controls story → existing timeline reprojection.
type ReprojectOptions struct {
	StoryRef           string // story id/name; empty uses the timeline's linked story
	Width              int
	Height             int
	FPS                float64
	DefaultShotSeconds float64
	Refs               string // auto (default) | off
	Force              bool   // reproject even when storyRevision already matches
}

// ReprojectResult reports one reprojection (or the skipped no-op).
type ReprojectResult struct {
	Project               string                  `json:"project,omitempty"`
	StoryID               string                  `json:"storyId,omitempty"`
	StoryName             string                  `json:"storyName,omitempty"`
	StoryPath             string                  `json:"storyPath,omitempty"`
	StoryRevision         int                     `json:"storyRevision"`
	PreviousStoryRevision int                     `json:"previousStoryRevision"`
	Skipped               bool                    `json:"skipped,omitempty"`
	UpToDate              bool                    `json:"upToDate,omitempty"`
	Reason                string                  `json:"reason,omitempty"`
	PreviousRevision      int                     `json:"previousRevision,omitempty"`
	Timeline              TimelineInfo            `json:"timeline"`
	Result                *story.ToTimelineResult `json:"result,omitempty"`
	Check                 *timeline.CheckReport   `json:"check,omitempty"`
}

// ReprojectTimeline re-projects a story (and its sibling shots ledger) onto an
// existing project timeline. If the timeline already reflects the story's
// current revision and Force is false it returns Skipped without touching the
// timeline file.
func ReprojectTimeline(rootArg, timelineRef string, opts ReprojectOptions) (*ReprojectResult, error) {
	if strings.TrimSpace(timelineRef) == "" {
		return nil, fmt.Errorf("%w: timeline id or name is required", ErrInvalid)
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return nil, err
	}
	ti, err := p.resolveTimelineIndex(timelineRef)
	if err != nil {
		return nil, err
	}
	entry := p.Manifest.Timelines[ti]
	src, err := p.entrySource(entry)
	if err != nil {
		return nil, err
	}
	storyRef := strings.TrimSpace(opts.StoryRef)
	if storyRef == "" {
		storyRef = entry.StoryID
	}
	if storyRef == "" {
		return nil, fmt.Errorf("%w: timeline %q is not linked to a story", ErrInvalid, entry.Name)
	}
	si, err := p.resolveStoryIndex(storyRef)
	if err != nil {
		return nil, err
	}
	se := p.Manifest.Stories[si]
	scriptPath, err := storyEntrySource(p.Root, se)
	if err != nil {
		return nil, err
	}
	doc, err := story.LoadFile(scriptPath)
	if err != nil {
		return nil, err
	}
	out := &ReprojectResult{
		Project: p.Manifest.Name, StoryID: se.ID, StoryName: se.Name, StoryPath: scriptPath,
		StoryRevision: doc.Revision, PreviousStoryRevision: entry.StoryRevision,
	}
	upToDate := entry.StoryID == se.ID && entry.StoryRevision == doc.Revision
	if upToDate && !opts.Force {
		out.Skipped = true
		out.UpToDate = true
		out.Reason = fmt.Sprintf("timeline already reflects story revision %d; pass force=true to reproject", doc.Revision)
		out.Timeline = timelineInfo(p, entry)
		return out, nil
	}
	curDoc, _, lerr := timeline.Load(src)
	if lerr != nil {
		return nil, lerr
	}
	out.PreviousRevision = curDoc.Revision
	width, height, fps := curDoc.Width, curDoc.Height, curDoc.FPS
	if opts.Width > 0 {
		width = opts.Width
	}
	if opts.Height > 0 {
		height = opts.Height
	}
	if opts.FPS > 0 {
		fps = opts.FPS
	}
	refs := strings.TrimSpace(opts.Refs)
	if refs == "" {
		refs = "auto"
	}
	res, perr := story.ProjectToTimeline(doc, filepath.Dir(src), story.ToTimelineOptions{
		Width: width, Height: height, FPS: fps,
		DefaultShotSeconds: opts.DefaultShotSeconds,
		Force:              true, BaseDir: filepath.Dir(scriptPath), Refs: refs,
	})
	if perr != nil {
		return nil, perr
	}
	entry.StoryID = se.ID
	entry.StoryRevision = doc.Revision
	p.Manifest.Timelines[ti] = entry
	if serr := p.saveUnlocked(); serr != nil {
		return nil, serr
	}
	out.Result = res
	out.Timeline = timelineInfo(p, entry)
	if check := timeline.CheckFile(src); check != nil {
		cp := *check
		if len(cp.Issues) > 50 {
			cp.Issues = cp.Issues[:50]
		}
		out.Check = &cp
	}
	return out, nil
}
