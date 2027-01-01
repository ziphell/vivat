package project

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

func (p *Project) resolveStoryIndex(ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return -1, fmt.Errorf("%w: story id or name is required", ErrInvalid)
	}
	for i := range p.Manifest.Stories {
		if p.Manifest.Stories[i].ID == ref {
			return i, nil
		}
	}
	if lower := strings.ToLower(ref); lower != ref {
		for i := range p.Manifest.Stories {
			if p.Manifest.Stories[i].ID == lower {
				return i, nil
			}
		}
	}
	match := -1
	for i := range p.Manifest.Stories {
		if strings.EqualFold(strings.TrimSpace(p.Manifest.Stories[i].Name), ref) {
			if match >= 0 {
				return -1, fmt.Errorf("%w: story name %q matches several stories; use a story id", ErrInvalid, ref)
			}
			match = i
		}
	}
	if match >= 0 {
		return match, nil
	}
	available := make([]string, 0, len(p.Manifest.Stories))
	for _, e := range p.Manifest.Stories {
		available = append(available, e.ID)
	}
	return -1, fmt.Errorf("%w: story %q is not in project %s (available: %s)", ErrNotFound, ref, p.Root, strings.Join(available, ", "))
}

func storyEntrySource(root string, e StoryEntry) (string, error) {
	abs, err := resolveInsideRoot(root, e.Path)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// Story resolves a story by id or unique exact name inside the project.
func (p *Project) Story(ref string) (*StoryRef, error) {
	i, err := p.resolveStoryIndex(ref)
	if err != nil {
		return nil, err
	}
	e := p.Manifest.Stories[i]
	src, err := storyEntrySource(p.Root, e)
	if err != nil {
		return nil, err
	}
	return &StoryRef{ProjectRoot: p.Root, ManifestPath: p.ManifestPath, Entry: e, SourcePath: src, Dir: filepath.Dir(src)}, nil
}

// StoryByName resolves a story id or unique exact name (alias of Story).
func (p *Project) StoryByName(ref string) (*StoryRef, error) { return p.Story(ref) }

// ResolveStory resolves a story in a project folder/manifest.
func ResolveStory(rootArg, ref string) (*StoryRef, error) {
	p, err := Load(rootArg)
	if err != nil {
		return nil, err
	}
	return p.Story(ref)
}

// ResolveStoredStory resolves projectRef in the named project store, then a
// story inside it by id or unique exact name.
func ResolveStoredStory(projectRef, storyRef string) (*StoryRef, error) {
	p, err := ResolveStoredProject(projectRef)
	if err != nil {
		return nil, err
	}
	return p.Story(storyRef)
}

func (p *Project) storyInfos() []StoryInfo {
	entries := append([]StoryEntry(nil), p.Manifest.Stories...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	byStory := map[string][]string{}
	for _, tl := range p.Manifest.Timelines {
		if tl.StoryID != "" {
			byStory[tl.StoryID] = append(byStory[tl.StoryID], tl.ID)
		}
	}
	out := make([]StoryInfo, 0, len(entries))
	for _, e := range entries {
		src, serr := storyEntrySource(p.Root, e)
		info := StoryInfo{
			ID: e.ID, Name: e.Name, Order: e.Order,
			TimelineIDs: append([]string(nil), byStory[e.ID]...),
		}
		if serr != nil {
			info.Warnings = append(info.Warnings, serr.Error())
		} else {
			info.Path = src
			info.Dir = filepath.Dir(src)
			if _, statErr := os.Stat(src); statErr != nil {
				info.Warnings = append(info.Warnings, statErr.Error())
			}
		}
		out = append(out, info)
	}
	return out
}

// CreateStory adds a story directory/script to a project. write is called with
// the canonical script path (stories/<id>/script.xml) and must create it; if it
// fails the directory and manifest entry are rolled back.
func CreateStory(rootArg, name string, write func(scriptPath string) error) (StoryInfo, error) {
	if write == nil {
		return StoryInfo{}, fmt.Errorf("%w: story writer is required", ErrInvalid)
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return StoryInfo{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = nextStoryName(&p.Manifest)
	}
	id, idErr := allocateStoryID(p.Root, &p.Manifest)
	if idErr != nil {
		return StoryInfo{}, idErr
	}
	rel := "stories/" + id + "/script.xml"
	dir := filepath.Join(p.Root, "stories", id)
	src := filepath.Join(dir, "script.xml")
	if _, statErr := os.Stat(src); statErr == nil {
		return StoryInfo{}, fmt.Errorf("%w: %s already exists", ErrInvalid, src)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return StoryInfo{}, err
	}
	if err := write(src); err != nil {
		_ = os.RemoveAll(dir)
		return StoryInfo{}, err
	}
	entry := StoryEntry{ID: id, Name: name, Path: rel, Order: len(p.Manifest.Stories)}
	p.Manifest.Stories = append(p.Manifest.Stories, entry)
	sortStoriesByOrder(&p.Manifest)
	if err := p.saveUnlocked(); err != nil {
		_ = os.RemoveAll(dir)
		return StoryInfo{}, err
	}
	info := p.storyInfos()
	for _, it := range info {
		if it.ID == id {
			return it, nil
		}
	}
	return StoryInfo{ID: id, Name: name, Path: src, Dir: dir}, nil
}

// RenameStory changes a story's display name; id and files stay unchanged.
func RenameStory(rootArg, ref, newName string) (StoryInfo, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return StoryInfo{}, fmt.Errorf("%w: story name is required", ErrInvalid)
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return StoryInfo{}, err
	}
	i, rerr := p.resolveStoryIndex(ref)
	if rerr != nil {
		return StoryInfo{}, rerr
	}
	p.Manifest.Stories[i].Name = newName
	if err := p.saveUnlocked(); err != nil {
		return StoryInfo{}, err
	}
	for _, it := range p.storyInfos() {
		if it.ID == p.Manifest.Stories[i].ID {
			return it, nil
		}
	}
	return StoryInfo{ID: p.Manifest.Stories[i].ID, Name: newName, Path: p.Manifest.Stories[i].Path}, nil
}

// RemoveStory removes an unreferenced story from the manifest and deletes its
// directory. A story referenced by any timeline cannot be removed.
func RemoveStory(rootArg, ref string) error {
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return err
	}
	i, rerr := p.resolveStoryIndex(ref)
	if rerr != nil {
		return rerr
	}
	entry := p.Manifest.Stories[i]
	var refs []string
	for _, tl := range p.Manifest.Timelines {
		if tl.StoryID == entry.ID {
			refs = append(refs, tl.ID)
		}
	}
	if len(refs) > 0 {
		return fmt.Errorf("%w: story %s is referenced by timeline(s) %s; remove or detach them first", ErrInvalid, entry.ID, strings.Join(refs, ", "))
	}
	src, serr := storyEntrySource(p.Root, entry)
	if serr != nil {
		return serr
	}
	p.Manifest.Stories = append(p.Manifest.Stories[:i], p.Manifest.Stories[i+1:]...)
	sortStoriesByOrder(&p.Manifest)
	if err := p.saveUnlocked(); err != nil {
		return err
	}
	if dir := filepath.Dir(src); strings.HasPrefix(filepath.Clean(dir)+string(filepath.Separator), filepath.Clean(filepath.Join(p.Root, "stories"))+string(filepath.Separator)) {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

// ResolveTimelineByPath resolves an explicit timeline source file path to its
// owning project and registered timeline entry. Standalone timeline files
// outside a project (or files present in a project folder but not registered in
// its manifest) are rejected: every editable timeline belongs to a project.
func ResolveTimelineByPath(file string) (*TimelineTarget, error) {
	abs, err := pathx.Abs(strings.TrimSpace(file))
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	for {
		manifestPath := filepath.Join(dir, ManifestFileName)
		if _, statErr := os.Stat(manifestPath); statErr == nil {
			mu.Lock()
			p, lerr := loadUnlocked(dir)
			mu.Unlock()
			if lerr != nil {
				return nil, lerr
			}
			for _, e := range p.Manifest.Timelines {
				src, serr := p.entrySource(e)
				if serr != nil {
					continue
				}
				if filepath.Clean(src) == filepath.Clean(abs) {
					ref, rerr := p.Timeline(e.ID)
					if rerr != nil {
						return nil, rerr
					}
					return &TimelineTarget{Project: p, Ref: ref}, nil
				}
			}
			return nil, fmt.Errorf("%w: %s is not a registered timeline in project %s", ErrNotFound, abs, p.Root)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil, fmt.Errorf("%w: %s is not inside a vivat project", ErrNotFound, abs)
}

// SetTimelineStory updates the source-story relation of one project timeline
// (story id + the story revision the timeline currently reflects). It is used
// by reprojection after a story changes or its shots ledger is updated.
func SetTimelineStory(rootArg, timelineRef, storyRef string, storyRevision int) (TimelineInfo, error) {
	if storyRevision < 0 {
		return TimelineInfo{}, fmt.Errorf("%w: story revision must be >= 0", ErrInvalid)
	}
	mu.Lock()
	defer mu.Unlock()
	p, err := loadUnlocked(rootArg)
	if err != nil {
		return TimelineInfo{}, err
	}
	ti, err := p.resolveTimelineIndex(timelineRef)
	if err != nil {
		return TimelineInfo{}, err
	}
	si, err := p.resolveStoryIndex(storyRef)
	if err != nil {
		return TimelineInfo{}, err
	}
	p.Manifest.Timelines[ti].StoryID = p.Manifest.Stories[si].ID
	p.Manifest.Timelines[ti].StoryRevision = storyRevision
	if err := p.saveUnlocked(); err != nil {
		return TimelineInfo{}, err
	}
	return timelineInfo(p, p.Manifest.Timelines[ti]), nil
}
