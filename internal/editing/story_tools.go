package editing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// resolveEditingStory resolves the target story of the current project. A
// missing story argument uses the active timeline's linked story, or the only
// story in the project.
func (s *loopState) resolveEditingStory(args map[string]any) (*project.Project, *project.StoryRef, *story.Document, error) {
	if strings.TrimSpace(s.projectRoot) == "" {
		return nil, nil, nil, fmt.Errorf("editing is not bound to a project")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return nil, nil, nil, err
	}
	sel := strings.TrimSpace(strArg(args, "story"))
	if sel == "" && s.timelineID != "" {
		for _, e := range p.Manifest.Timelines {
			if e.ID == s.timelineID && e.StoryID != "" {
				sel = e.StoryID
				break
			}
		}
	}
	available := make([]string, 0, len(p.Manifest.Stories))
	for _, e := range p.Manifest.Stories {
		available = append(available, fmt.Sprintf("%s (%s)", e.ID, e.Name))
	}
	if sel == "" {
		if len(p.Manifest.Stories) == 1 {
			sel = p.Manifest.Stories[0].ID
		} else if len(p.Manifest.Stories) == 0 {
			return p, nil, nil, fmt.Errorf("project %s has no stories", p.Manifest.Name)
		} else {
			return p, nil, nil, fmt.Errorf("story is required (available: %s)", strings.Join(available, ", "))
		}
	}
	ref, err := p.Story(sel)
	if err != nil {
		return p, nil, nil, err
	}
	doc, err := story.LoadFile(ref.SourcePath)
	if err != nil {
		return p, ref, nil, err
	}
	return p, ref, doc, nil
}

func (s *loopState) toolStoryList(args map[string]any) toolOutcome {
	if strings.TrimSpace(s.projectRoot) == "" {
		return errorOutcome("editing is not bound to a project")
	}
	p, err := project.Load(s.projectRoot)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	list := make([]map[string]any, 0, len(p.Manifest.Stories))
	for _, e := range p.Manifest.Stories {
		ref, rerr := p.Story(e.ID)
		item := map[string]any{"id": e.ID, "name": e.Name, "order": e.Order}
		rev := 0
		if rerr != nil {
			item["warning"] = rerr.Error()
		} else {
			item["path"] = ref.SourcePath
			doc, derr := story.LoadFile(ref.SourcePath)
			if derr != nil {
				item["warning"] = derr.Error()
			} else {
				rev = doc.Revision
				item["revision"] = rev
				item["name_in_file"] = doc.Name
				item["form"] = doc.FormOrDefault()
			}
		}
		tls := make([]map[string]any, 0)
		for _, tl := range p.Manifest.Timelines {
			if tl.StoryID != e.ID {
				continue
			}
			stale := rev > 0 && tl.StoryRevision != rev
			tls = append(tls, map[string]any{
				"id": tl.ID, "name": tl.Name, "storyRevision": tl.StoryRevision, "storyRevisionCurrent": rev, "stale": stale,
			})
		}
		item["timelines"] = tls
		list = append(list, item)
	}
	activeStory := ""
	if s.timelineID != "" {
		for _, tl := range p.Manifest.Timelines {
			if tl.ID == s.timelineID {
				activeStory = tl.StoryID
				break
			}
		}
	}
	return toolOutcome{ok: true, result: map[string]any{
		"ok": true, "project": p.Manifest.Name, "count": len(list), "activeStoryId": activeStory, "stories": list,
	}, summary: fmt.Sprintf("project %s has %d stories", p.Manifest.Name, len(list))}
}

func (s *loopState) toolStoryShow(args map[string]any) toolOutcome {
	_, ref, doc, err := s.resolveEditingStory(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	outline, err := story.BuildOutline(doc, story.OutlineOptions{
		Depth:   strArg(args, "depth"),
		Scene:   strArg(args, "scene"),
		From:    intArg(args, "from"),
		Limit:   intArg(args, "limit"),
		Seconds: boolArg(args, "seconds"),
	})
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	payload := map[string]any{
		"ok": true,
		"story": map[string]any{
			"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath,
			"revision": doc.Revision, "form": doc.FormOrDefault(),
		},
		"outline": outline,
	}
	if strings.TrimSpace(doc.Expression) != "" {
		payload["expression"] = doc.Expression
	}
	if doc.TargetSeconds > 0 {
		payload["targetSeconds"] = doc.TargetSeconds
	}
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("story %q revision %d: %d scene(s)", ref.Entry.Name, doc.Revision, len(doc.Scenes))}
}

func (s *loopState) toolShotsBoard(args map[string]any) toolOutcome {
	_, ref, doc, err := s.resolveEditingStory(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	shotsFile := story.ShotsFileBeside(ref.SourcePath)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return errorOutcome("no shots ledger at %s; call shots_create first", shotsFile)
		}
		return errorOutcome("%s", serr.Error())
	}
	board := story.BuildShotsBoardForScript(doc, ref.SourcePath, shots)
	if block := strings.TrimSpace(strArg(args, "block")); block != "" {
		detail, derr := story.BuildShotDetail(doc, shots, board, block)
		if derr != nil {
			return errorOutcome("%s", derr.Error())
		}
		detail.Meta = detail.Requirement.MetaForFingerprint(detail.State.Fingerprint, ref.SourcePath)
		return toolOutcome{ok: true, result: map[string]any{
			"ok": true, "story": map[string]any{"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath, "revision": doc.Revision},
			"shots": shotsFile, "shotsRevision": shots.Revision, "detail": detail,
		}, summary: fmt.Sprintf("shot %s: %s", block, detail.State.Status)}
	}
	payload := map[string]any{
		"ok":    true,
		"story": map[string]any{"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath, "revision": doc.Revision},
		"shots": shotsFile, "shotsRevision": shots.Revision, "board": board,
	}
	if from, limit := intArg(args, "from"), intArg(args, "limit"); from > 1 || limit > 0 {
		var window story.ShotsWindow
		board, window = story.WindowShotsBoard(board, from, limit)
		payload["board"] = board
		payload["page"] = window
	}
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("shots board for %q: %d shot(s), %d approved", ref.Entry.Name, board.Counts.Total, board.Counts.Approved)}
}

func (s *loopState) toolShotsCreate(args map[string]any) toolOutcome {
	_, ref, doc, err := s.resolveEditingStory(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	shotsFile := story.ShotsFileBeside(ref.SourcePath)
	if _, serr := os.Stat(shotsFile); serr == nil && !boolArg(args, "force") {
		return errorOutcome("%s already exists (use force=true to overwrite)", shotsFile)
	}
	name := strings.TrimSpace(strArg(args, "name"))
	if name == "" {
		name = strings.TrimSpace(doc.Name)
	}
	if name == "" {
		name = ref.Entry.Name
	}
	ledger := story.NewShots(name)
	if err := story.SaveShotsFile(shotsFile, ledger); err != nil {
		return errorOutcome("%s", err.Error())
	}
	return toolOutcome{ok: true, result: map[string]any{
		"ok": true, "story": map[string]any{"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath},
		"shots": shotsFile, "name": ledger.Name, "revision": ledger.Revision,
	}, summary: fmt.Sprintf("created shots ledger for %q at %s", ref.Entry.Name, shotsFile)}
}

func decodeStoryOps(raw any) ([]story.Op, error) {
	if raw == nil {
		return nil, fmt.Errorf("ops is required (array of operation objects)")
	}
	switch v := raw.(type) {
	case []any:
		out := make([]story.Op, 0, len(v))
		for i, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("ops[%d] is not an object", i)
			}
			out = append(out, story.Op(m))
		}
		return out, nil
	case []map[string]any:
		out := make([]story.Op, 0, len(v))
		for _, m := range v {
			out = append(out, story.Op(m))
		}
		return out, nil
	case map[string]any:
		if inner, ok := v["ops"]; ok {
			return decodeStoryOps(inner)
		}
		if _, ok := v["op"].(string); ok {
			return []story.Op{story.Op(v)}, nil
		}
		return nil, fmt.Errorf("ops object must be {\"ops\":[...]} or a single {\"op\":...} object")
	default:
		return nil, fmt.Errorf("ops must be an array of operation objects")
	}
}

func (s *loopState) toolShotsApply(args map[string]any) toolOutcome {
	_, ref, doc, err := s.resolveEditingStory(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	shotsFile := story.ShotsFileBeside(ref.SourcePath)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return errorOutcome("no shots ledger at %s; call shots_create first", shotsFile)
		}
		return errorOutcome("%s", serr.Error())
	}
	if expected, ok := intArgOK(args, "expected_revision"); ok && shots.Revision != expected {
		return errorOutcome("revision conflict: %s is at revision %d, expected %d (call shots_board and retry)", shotsFile, shots.Revision, expected)
	}
	ops, oerr := decodeStoryOps(args["ops"])
	if oerr != nil {
		return errorOutcome("%s", oerr.Error())
	}
	next, notes, aerr := story.ApplyShots(shots, doc, ops)
	if aerr != nil {
		return errorOutcome("%s", aerr.Error())
	}
	diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
	dryRun := boolArg(args, "dry_run")
	written := false
	if !dryRun {
		if werr := story.SaveShotsFile(shotsFile, next); werr != nil {
			return errorOutcome("%s", werr.Error())
		}
		written = true
	}
	payload := map[string]any{
		"ok": true, "story": map[string]any{"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath},
		"shots": shotsFile, "applied": len(ops), "notes": notes,
		"previousRevision": shots.Revision, "revision": next.Revision,
		"dryRun": dryRun, "written": written, "changed": diff != "",
	}
	if diff != "" {
		payload["diff"] = truncateText(diff, maxDiffChars)
	}
	return toolOutcome{ok: true, result: payload, summary: fmt.Sprintf("shots %q: applied %d op(s), revision %d -> %d", ref.Entry.Name, len(ops), shots.Revision, next.Revision)}
}

func (s *loopState) toolShotsProduce(args map[string]any) toolOutcome {
	_, ref, doc, err := s.resolveEditingStory(args)
	if err != nil {
		return errorOutcome("%s", err.Error())
	}
	block := strings.TrimSpace(strArg(args, "block"))
	if block == "" {
		return errorOutcome("shots_produce requires block (a shot block id from story_show / shots_board)")
	}
	capStr := strings.ToLower(strings.TrimSpace(strArg(args, "capability")))
	if capStr == "" {
		capStr = "video"
	}
	if capStr != "video" && capStr != "image" {
		return errorOutcome("shots_produce capability must be video or image")
	}
	shotsFile := story.ShotsFileBeside(ref.SourcePath)
	shots, serr := story.LoadShotsFile(shotsFile)
	if serr != nil {
		if os.IsNotExist(serr) {
			return errorOutcome("no shots ledger at %s; call shots_create first", shotsFile)
		}
		return errorOutcome("%s", serr.Error())
	}
	spec, gerr := story.BuildShotGenerationSpec(doc, shots, ref.SourcePath, block)
	if gerr != nil {
		return errorOutcome("%s", gerr.Error())
	}
	genArgs := map[string]any{}
	for k, v := range args {
		genArgs[k] = v
	}
	genArgs["capability"] = capStr
	if strings.TrimSpace(strArg(args, "prompt")) == "" {
		genArgs["prompt"] = spec.Prompt
	}
	if strings.TrimSpace(strArg(args, "provider")) == "" && spec.Provider != "" {
		genArgs["provider"] = spec.Provider
	}
	if strings.TrimSpace(strArg(args, "model")) == "" && spec.Model != "" {
		genArgs["model"] = spec.Model
	}
	refs := append([]string{}, spec.Refs...)
	refs = append(refs, stringListArg(args, "image_refs")...)
	refs = append(refs, stringListArg(args, "images")...)
	genArgs["image_refs"] = refs
	delete(genArgs, "refs")
	if capStr == "video" && spec.DurationSec > 0 {
		if _, ok := args["duration"]; !ok {
			genArgs["duration"] = int(spec.DurationSec + 0.999)
		}
	}
	if capStr == "image" {
		if _, ok := args["count"]; !ok {
			genArgs["count"] = 1
		}
	}
	meta := map[string]any{}
	if raw, ok := args["meta"].(map[string]any); ok {
		for k, v := range raw {
			meta[k] = v
		}
	}
	for k, v := range spec.Meta {
		meta[k] = v
	}
	genArgs["meta"] = meta
	outcome := s.toolGenerate(genArgs, capStr)
	if outcome.result == nil {
		outcome.result = map[string]any{}
	}
	payload := outcome.result
	payload["shot"] = map[string]any{
		"storyId": ref.Entry.ID, "storyName": ref.Entry.Name, "script": ref.SourcePath,
		"block": block, "fingerprint": spec.Fingerprint, "requirement": spec.Requirement,
	}
	payload["shots"] = shotsFile
	if !outcome.ok {
		return outcome
	}
	summary := fmt.Sprintf("produce shot %s (%s)", block, capStr)
	if boolArg(args, "dry_run") {
		summary += " [dry-run plan]"
	} else if jobID, _ := payload["jobId"].(string); jobID != "" {
		summary += " job " + jobID
	}
	return toolOutcome{ok: true, result: payload, summary: summary, exportAssets: outcome.exportAssets}
}

// toolTimelineReproject re-projects a story (and its shots ledger, via
// ProjectToTimeline's sibling shots.xml lookup) onto an existing project
// timeline. It refuses to overwrite a timeline that already reflects the
// current story revision unless force=true.
func (s *loopState) toolTimelineReproject(args map[string]any) toolOutcome {
	if strings.TrimSpace(s.projectRoot) == "" {
		return errorOutcome("editing is not bound to a project")
	}
	tpath, tid, tname, terr := s.resolveToolTimeline(args)
	if terr != nil {
		return errorOutcome("%s", terr.Error())
	}
	p, perr := project.Load(s.projectRoot)
	if perr != nil {
		return errorOutcome("%s", perr.Error())
	}
	var entry project.TimelineEntry
	found := false
	for _, e := range p.Manifest.Timelines {
		if e.ID == tid {
			entry, found = e, true
			break
		}
	}
	if !found {
		return errorOutcome("timeline %q is not registered in project %s", tid, p.Manifest.Name)
	}
	storySel := strings.TrimSpace(strArg(args, "story"))
	if storySel == "" {
		storySel = entry.StoryID
	}
	if storySel == "" {
		return errorOutcome("timeline %q is not linked to a story; link one with timeline_create story=... or pass story", tname)
	}
	ref, serr := p.Story(storySel)
	if serr != nil {
		return errorOutcome("%s", serr.Error())
	}
	doc, derr := story.LoadFile(ref.SourcePath)
	if derr != nil {
		return errorOutcome("%s", derr.Error())
	}
	force := boolArg(args, "force")
	upToDate := entry.StoryID == ref.Entry.ID && entry.StoryRevision == doc.Revision
	basePayload := map[string]any{
		"ok":            true,
		"timeline":      map[string]any{"id": tid, "name": tname, "path": tpath},
		"story":         map[string]any{"id": ref.Entry.ID, "name": ref.Entry.Name, "path": ref.SourcePath, "revision": doc.Revision},
		"storyRevision": doc.Revision, "previousStoryRevision": entry.StoryRevision,
	}
	if upToDate && !force {
		basePayload["skipped"] = true
		basePayload["upToDate"] = true
		basePayload["reason"] = fmt.Sprintf("timeline already reflects story revision %d; pass force=true to reproject (for example after changing the shots selection)", doc.Revision)
		return toolOutcome{ok: true, result: basePayload, revision: s.activeRevision(), summary: fmt.Sprintf("timeline %q already at story revision %d", tname, doc.Revision)}
	}
	curDoc, _, lerr := timeline.Load(tpath)
	if lerr != nil {
		return errorOutcome("%s", lerr.Error())
	}
	width, height, fps := curDoc.Width, curDoc.Height, curDoc.FPS
	if w, ok := intArgOK(args, "width"); ok && w > 0 {
		width = w
	}
	if h, ok := intArgOK(args, "height"); ok && h > 0 {
		height = h
	}
	if f := floatArg(args, "fps", 0); f > 0 {
		fps = f
	}
	refs := strings.TrimSpace(strArg(args, "refs"))
	if refs == "" {
		refs = "auto"
	}
	res, xerr := story.ProjectToTimeline(doc, filepath.Dir(tpath), story.ToTimelineOptions{
		Width: width, Height: height, FPS: fps,
		DefaultShotSeconds: floatArg(args, "shot_seconds", 0),
		Force:              true, BaseDir: filepath.Dir(ref.SourcePath), Refs: refs,
	})
	if xerr != nil {
		return errorOutcome("%s", xerr.Error())
	}
	if _, serr := project.SetTimelineStory(s.projectRoot, tid, ref.Entry.ID, doc.Revision); serr != nil {
		return errorOutcome("%s", serr.Error())
	}
	basePayload["reprojected"] = true
	basePayload["previousRevision"] = curDoc.Revision
	basePayload["revision"] = res.Revision
	basePayload["result"] = res
	basePayload["width"] = res.Width
	basePayload["height"] = res.Height
	basePayload["fps"] = res.FPS
	basePayload["duration"] = res.Duration
	var check *timeline.CheckReport
	if report := timeline.CheckFile(tpath); report != nil {
		cp := *report
		if len(cp.Issues) > 50 {
			cp.Issues = cp.Issues[:50]
		}
		check = &cp
		basePayload["check"] = cp
	}
	return toolOutcome{
		ok: true, result: basePayload, revision: res.Revision, check: check, timelinePath: tpath,
		summary: fmt.Sprintf("reprojected timeline %q from story %q revision %d: %d cards, %d clips, %d captions, %.2fs", tname, ref.Entry.Name, doc.Revision, res.Cards, res.Clips, res.Captions, res.Duration),
	}
}
