package project

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// TimelineTarget is a timeline resolved from the project store.
type TimelineTarget struct {
	Project *Project
	Ref     *TimelineRef
}

// SourcePath is the canonical index.tlml.html path of the resolved timeline.
func (t *TimelineTarget) SourcePath() string { return t.Ref.SourcePath }

// Dir is the directory holding the resolved timeline's source.
func (t *TimelineTarget) Dir() string { return t.Ref.Dir }

// Qualified is the unambiguous project/timeline reference.
func (t *TimelineTarget) Qualified() string {
	return t.Project.Manifest.Name + "/" + t.Ref.Entry.ID
}

// ResolveTimelineTarget resolves a timeline inside one named project (id or exact name), or a
// bare/qualified reference when projectRef is empty.
func ResolveTimelineTarget(spec, projectRef string) (*TimelineTarget, error) {
	spec = strings.TrimSpace(spec)
	projectRef = strings.TrimSpace(projectRef)
	if projectRef != "" {
		p, err := ResolveStoredProject(projectRef)
		if err != nil {
			return nil, err
		}
		ref, err := p.TimelineByName(spec)
		if err != nil {
			return nil, err
		}
		return &TimelineTarget{Project: p, Ref: ref}, nil
	}
	return ResolveTimelineSpec(spec)
}

// splitQualifiedTimelineSpec splits project/timeline or project:timeline references. Absolute
// paths and drive-letter paths are not qualified references.
func splitQualifiedTimelineSpec(spec string) (projectPart, timelinePart string, ok bool) {
	if spec == "" || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, `\`) {
		return "", "", false
	}
	if len(spec) >= 2 && spec[1] == ':' && ((spec[0] >= 'a' && spec[0] <= 'z') || (spec[0] >= 'A' && spec[0] <= 'Z')) {
		return "", "", false
	}
	if i := strings.Index(spec, "/"); i > 0 && i < len(spec)-1 {
		if strings.Contains(spec[i+1:], "/") {
			return "", "", false
		}
		return strings.TrimSpace(spec[:i]), strings.TrimSpace(spec[i+1:]), true
	}
	if i := strings.Index(spec, ":"); i > 0 && i < len(spec)-1 {
		return strings.TrimSpace(spec[:i]), strings.TrimSpace(spec[i+1:]), true
	}
	return "", "", false
}

// ResolveTimelineSpec resolves a timeline reference from the project store without an explicit
// project parameter:
//   - project/timeline or project:timeline — that timeline in that project;
//   - a timeline id or exact name that exists in exactly one project;
//   - a project name/id — that project's default timeline;
//   - anything matching several timelines is refused with the qualified candidates listed.
func ResolveTimelineSpec(spec string) (*TimelineTarget, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("%w: timeline name is required", ErrInvalid)
	}
	if projectPart, timelinePart, ok := splitQualifiedTimelineSpec(spec); ok {
		p, found, err := LookupStoredProject(projectPart)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("%w: project %q not found (run `vivat project list`)", ErrNotFound, projectPart)
		}
		ref, rerr := p.TimelineByName(timelinePart)
		if rerr != nil {
			return nil, rerr
		}
		return &TimelineTarget{Project: p, Ref: ref}, nil
	}

	infos, _, lerr := ListProjects()
	if lerr != nil {
		return nil, lerr
	}
	type candidate struct {
		target    *TimelineTarget
		qualified string
	}
	candidates := make([]candidate, 0, 1)
	seen := map[string]bool{}
	var matchErr error
	add := func(p *Project, ref *TimelineRef) {
		if seen[ref.SourcePath] {
			return
		}
		seen[ref.SourcePath] = true
		candidates = append(candidates, candidate{
			target:    &TimelineTarget{Project: p, Ref: ref},
			qualified: p.Manifest.Name + "/" + ref.Entry.ID,
		})
	}
	for _, info := range infos {
		p, ok, perr := LookupStoredProject(info.ID)
		if perr != nil || !ok {
			continue
		}
		projectID := filepath.Base(p.Root)
		if strings.EqualFold(p.Manifest.Name, spec) || strings.EqualFold(projectID, spec) {
			if firstID := p.DefaultTimelineID(); firstID != "" {
				if ref, rerr := p.Timeline(firstID); rerr == nil {
					add(p, ref)
				} else {
					matchErr = rerr
				}
			}
		}
		for _, entry := range p.Manifest.Timelines {
			if strings.EqualFold(entry.ID, spec) || strings.EqualFold(strings.TrimSpace(entry.Name), spec) {
				if ref, rerr := p.Timeline(entry.ID); rerr == nil {
					add(p, ref)
				} else {
					matchErr = rerr
				}
			}
		}
	}
	if len(candidates) == 0 {
		if matchErr != nil && errors.Is(matchErr, ErrNotFound) {
			return nil, matchErr
		}
		return nil, fmt.Errorf("%w: no timeline or project %q in %s (run `vivat project list`)", ErrNotFound, spec, StoreDir())
	}
	if len(candidates) > 1 {
		names := make([]string, 0, len(candidates))
		for _, c := range candidates {
			names = append(names, c.qualified)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%w: %q matches several timelines (%s); pass --project <project> --timeline <id> or use project/timeline", ErrInvalid, spec, strings.Join(names, ", "))
	}
	return candidates[0].target, nil
}

// TimelineInfo returns the summary of one timeline by id.
func (p *Project) TimelineInfo(id string) (TimelineInfo, bool) {
	for _, entry := range p.Manifest.Timelines {
		if entry.ID == id {
			return timelineInfo(p, entry), true
		}
	}
	return TimelineInfo{}, false
}
