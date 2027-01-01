package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/ask"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// storyPersonaAsk is the text-model call used by vivat_story action=personascan
// (overridable in tests).
var storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
	return storyLeakAsk(ctx, system, prompt, provider, model, temperature)
}

// storyPlausibilityAsk is the text-model call used by
// vivat_story action=plausibilityscan (overridable in tests).
var storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
	return storyLeakAsk(ctx, system, prompt, provider, model, temperature)
}

// storyLeakAsk is the text-model call used by vivat_story action=leakscan
// (overridable in tests). temperature < 0 keeps the provider default.
var storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	opts := ask.Options{Prompt: prompt, System: system, Provider: provider, Model: model}
	if temperature >= 0 {
		t := temperature
		opts.Temperature = &t
	}
	res, err := ask.Run(ctx, cfg, opts)
	if err != nil {
		return "", err
	}
	return res.Text, nil
}

// storyScanCacheDir is where the MCP scans cache their reports.
func storyScanCacheDir() string {
	return filepath.Join(config.Home(), "cache", story.ScanCacheDirName)
}

func storyErr(msg string, extra map[string]any) (string, bool) {
	fields := map[string]any{"ok": false, "error": msg}
	for k, v := range extra {
		fields[k] = v
	}
	return jsonPayload("vivat.mcp-story@1", fields), true
}

func storyPayload(fields map[string]any) (string, bool) {
	if fields == nil {
		fields = map[string]any{}
	}
	if _, ok := fields["ok"]; !ok {
		fields["ok"] = true
	}
	return jsonPayload("vivat.mcp-story@1", fields), false
}

func storyExpectedRevision(args map[string]any) int {
	v, ok := args["expected_revision"]
	if !ok || v == nil {
		return -1
	}
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return int(n)
		}
	}
	return -1
}

func decodeStoryOps(v any) ([]story.Op, error) {
	switch t := v.(type) {
	case nil:
		return nil, errors.New("ops is required")
	case string:
		var parsed any
		if err := json.Unmarshal([]byte(t), &parsed); err != nil {
			return nil, fmt.Errorf("parse ops: %w", err)
		}
		return decodeStoryOps(parsed)
	case []any:
		out := make([]story.Op, 0, len(t))
		for i, item := range t {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("ops[%d] must be an object", i)
			}
			out = append(out, story.Op(m))
		}
		return out, nil
	case map[string]any:
		if inner, ok := t["ops"].([]any); ok {
			return decodeStoryOps(inner)
		}
		if _, ok := t["op"].(string); ok {
			return []story.Op{story.Op(t)}, nil
		}
		return nil, errors.New(`ops: expected an array of operations, {"ops":[...]}, or an object with "op"`)
	}
	return nil, errors.New("ops: expected an array, object, or JSON string")
}

func storyDefaultDocName(file string) string {
	base := filepath.Base(file)
	if strings.EqualFold(base, story.DefaultSourceFile) {
		if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." && dir != string(filepath.Separator) {
			return dir
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func storyDefaultKernelName(file string) string {
	base := filepath.Base(file)
	if strings.EqualFold(base, story.DefaultKernelFile) {
		if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." && dir != string(filepath.Separator) {
			return dir
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// handleStory serves the vivat_story tool: script-source@1 story documents
// (create/show/apply/check/pov/export/to_timeline/instantiate), the narrative
// device catalog (devices/device) and the IP kernel (kernel_create/show/apply/check).
func handleStory(ctx context.Context, args map[string]any) (string, bool) {
	action := strings.ToLower(strings.TrimSpace(argString(args, "action")))
	path := strings.TrimSpace(argString(args, "path"))
	if path != "" && IsRemote(ctx) && RemoteForeignPath(path) {
		return storyErr("story paths are directories/files on the server: pass a daemon-side path (e.g. story create with a new path like stories/ep1), not a path local to your machine", map[string]any{"path": path})
	}
	switch action {
	case "devices":
		cat := strings.ToLower(strings.TrimSpace(argString(args, "category")))
		all := story.Devices()
		list := make([]story.Device, 0, len(all))
		for _, d := range all {
			if cat != "" && d.Category != cat {
				continue
			}
			list = append(list, d)
		}
		return storyPayload(map[string]any{"category": cat, "count": len(list), "devices": list})

	case "device":
		id := strings.TrimSpace(argString(args, "device"))
		if id == "" {
			id = path
		}
		if id == "" {
			return storyErr("device is required", nil)
		}
		dev, ok := story.DeviceByID(id)
		if !ok {
			return storyErr(fmt.Sprintf("unknown device %q (see action=devices)", id), nil)
		}
		return storyPayload(map[string]any{"device": dev})

	case "create":
		if projectRef := strings.TrimSpace(argString(args, "project")); projectRef != "" {
			if path != "" {
				return storyErr("story create with project takes project (+ name/form) without path", nil)
			}
			form := strings.ToLower(strings.TrimSpace(argString(args, "form")))
			if form == "" {
				form = story.FormScript
			}
			if !story.FormValid(form) {
				return storyErr(fmt.Sprintf("unknown form %q (want script|novel|storyboard)", argString(args, "form")), nil)
			}
			p, perr := project.ResolveStoredProject(projectRef)
			if perr != nil {
				return storyErr(perr.Error(), nil)
			}
			name := strings.TrimSpace(argString(args, "name"))
			expr := strings.TrimSpace(argString(args, "expression"))
			info, cerr := project.CreateStory(p.Root, name, func(scriptPath string) error {
				n := name
				if n == "" {
					n = filepath.Base(filepath.Dir(scriptPath))
				}
				doc := story.New(n, form)
				doc.Expression = expr
				return story.SaveFile(scriptPath, doc)
			})
			if cerr != nil {
				return storyErr(cerr.Error(), nil)
			}
			doc, _ := story.LoadFile(info.Path)
			rev := 0
			if doc != nil {
				rev = doc.Revision
			}
			return storyPayload(map[string]any{"project": p.Manifest.Name, "story": info, "storyId": info.ID, "path": info.Path, "name": name, "form": form, "revision": rev})
		}
		if path == "" {
			return storyErr("path or project is required", nil)
		}
		file, err := story.ResolveCreatePath(path)
		if err != nil {
			return storyErr(err.Error(), nil)
		}
		if _, serr := os.Stat(file); serr == nil && !argBool(args, "force") {
			return storyErr(fmt.Sprintf("%s already exists (use force=true to overwrite)", file), map[string]any{"path": file})
		}
		form := strings.ToLower(strings.TrimSpace(argString(args, "form")))
		if form == "" {
			form = story.FormScript
		}
		if !story.FormValid(form) {
			return storyErr(fmt.Sprintf("unknown form %q (want script|novel|storyboard)", form), nil)
		}
		name := strings.TrimSpace(argString(args, "name"))
		if name == "" {
			name = storyDefaultDocName(file)
		}
		doc := story.New(name, form)
		if err := story.SaveFile(file, doc); err != nil {
			return storyErr(err.Error(), nil)
		}
		return storyPayload(map[string]any{"path": file, "name": doc.Name, "form": doc.Form, "revision": doc.Revision})

	case "show":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if argBool(args, "full") {
			return storyPayload(map[string]any{"path": file, "counts": doc.Counts(), "document": doc})
		}
		// Default: a summary (counts + an outline window) — the whole document
		// can be megabytes on a big script.
		ol, oerr := story.BuildOutline(doc, story.OutlineOptions{
			Depth: argString(args, "depth"), From: argInt(args, "from"), Limit: argInt(args, "limit"),
		})
		if oerr != nil {
			return storyErr(oerr.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "counts": doc.Counts(), "revision": doc.Revision, "outline": ol})

	case "apply":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && doc.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, expected),
				map[string]any{"path": file, "revision": doc.Revision, "expectedRevision": expected})
		}
		ops, err := decodeStoryOps(args["ops"])
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		beforeBytes, _ := os.ReadFile(file)
		next, notes, err := story.Apply(doc, ops)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "revision": doc.Revision})
		}
		diff := story.DiffLines(string(beforeBytes), story.PrintXML(next))
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if err := story.SaveFile(file, next); err != nil {
				return storyErr(err.Error(), map[string]any{"path": file})
			}
			written = true
		}
		created := story.CreatedIDsBetween(doc, next)
		payload := map[string]any{
			"path": file, "applied": len(ops), "notes": notes,
			"previousRevision": doc.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written, "changed": diff != "", "createdIds": created,
		}
		if diff != "" {
			payload["diff"] = diff
		}
		return storyPayload(payload)

	case "check":
		if path == "" {
			return storyErr("path is required", nil)
		}
		report := story.CheckFileWithOptions(path, story.CheckOptions{RuntimeScenes: argBool(args, "runtime_scenes")})
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "form": report.Form,
			"revision": report.Revision, "characters": report.Characters, "facts": report.Facts,
			"flags": report.Flags, "memory": report.Memory, "states": report.States, "arcs": report.Arcs, "relations": report.Relations,
			"kernel": report.Kernel, "scenes": report.Scenes, "beats": report.Beats,
			"blocks": report.Blocks, "shots": report.Shots, "errors": errs, "warnings": warns,
			"runtime": report.Runtime, "shotsCoverage": report.ShotsCoverage, "issues": report.Issues,
		})

	case "simulate":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		report := story.Simulate(doc)
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"flags": report.Flags, "beats": report.Beats, "reachable": report.Reachable,
			"unreachable": report.Unreachable, "initial": report.Initial, "final": report.Final,
			"errors": errs, "warnings": warns, "issues": report.Issues, "steps": report.Steps,
		})

	case "leakscan", "leak_scan":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		provider := argString(args, "provider")
		model := argString(args, "model")
		temperature := argFloat(args, "temperature", 0)
		provID, modelID := ask.ResolveTextTarget(provider, model)
		report, err := story.LeakScan(ctx, doc, story.LeakScanOptions{
			Scene:         argString(args, "scene"),
			MinConfidence: argFloat(args, "min_confidence", 0),
			Provider:      provID,
			Model:         modelID,
			Temperature:   temperature,
			CacheDir:      storyScanCacheDir(),
			Refresh:       argBool(args, "refresh"),
			Ask: func(ctx context.Context, system, prompt string) (string, error) {
				return storyLeakAsk(ctx, system, prompt, provider, model, temperature)
			},
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"scenes": report.Scenes, "units": report.Units, "findings": report.Findings,
			"issues": report.Issues, "errors": errs, "warnings": warns,
			"cached": report.Cached, "cacheKey": report.CacheKey,
		})

	case "plausibilityscan", "plausibility_scan":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		provider := argString(args, "provider")
		model := argString(args, "model")
		temperature := argFloat(args, "temperature", 0)
		provID, modelID := ask.ResolveTextTarget(provider, model)
		report, err := story.PlausibilityScan(ctx, doc, story.PlausibilityScanOptions{
			Scene:         argString(args, "scene"),
			MinConfidence: argFloat(args, "min_confidence", 0),
			Provider:      provID,
			Model:         modelID,
			Temperature:   temperature,
			CacheDir:      storyScanCacheDir(),
			Refresh:       argBool(args, "refresh"),
			Ask: func(ctx context.Context, system, prompt string) (string, error) {
				return storyPlausibilityAsk(ctx, system, prompt, provider, model, temperature)
			},
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"scenes": report.Scenes, "units": report.Units, "findings": report.Findings,
			"issues": report.Issues, "errors": errs, "warnings": warns,
			"cached": report.Cached, "cacheKey": report.CacheKey,
		})

	case "personascan", "persona_scan":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		provider := argString(args, "provider")
		model := argString(args, "model")
		temperature := argFloat(args, "temperature", 0)
		provID, modelID := ask.ResolveTextTarget(provider, model)
		report, err := story.PersonaScan(ctx, doc, story.PersonaScanOptions{
			Scene:         argString(args, "scene"),
			MinConfidence: argFloat(args, "min_confidence", 0),
			Provider:      provID,
			Model:         modelID,
			Temperature:   temperature,
			CacheDir:      storyScanCacheDir(),
			Refresh:       argBool(args, "refresh"),
			Ask: func(ctx context.Context, system, prompt string) (string, error) {
				return storyPersonaAsk(ctx, system, prompt, provider, model, temperature)
			},
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": file, "name": report.Name, "revision": report.Revision,
			"scenes": report.Scenes, "units": report.Units, "findings": report.Findings,
			"issues": report.Issues, "errors": errs, "warnings": warns,
			"cached": report.Cached, "cacheKey": report.CacheKey,
		})

	case "outline":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		res, err := story.BuildOutline(doc, story.OutlineOptions{Seconds: argBool(args, "seconds"),
			Depth: argString(args, "depth"), Scene: argString(args, "scene"),
			From: argInt(args, "from"), Limit: argInt(args, "limit"),
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "outline": res})

	case "read":
		if path == "" {
			return storyErr("path is required", nil)
		}
		id := strings.TrimSpace(argString(args, "id"))
		if id == "" {
			return storyErr("id is required (scene, beat, block, character, fact, flag or arc id)", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		res, err := story.Read(doc, id)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "id": id})
		}
		return storyPayload(map[string]any{"path": file, "result": res})

	case "grep":
		if path == "" {
			return storyErr("path is required", nil)
		}
		pattern := strings.TrimSpace(argString(args, "pattern"))
		if pattern == "" {
			return storyErr("pattern is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		res, err := story.Grep(doc, story.GrepOptions{What: argString(args, "what"),
			Pattern: pattern, Scene: argString(args, "scene"),
			CaseSensitive: argBool(args, "case_sensitive"), Limit: argInt(args, "limit"),
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "result": res})

	case "refs":
		if path == "" {
			return storyErr("path is required", nil)
		}
		id := strings.TrimSpace(argString(args, "id"))
		if id == "" {
			return storyErr("id is required (character, fact, flag, beat, scene, block or arc id)", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		res, err := story.BuildRefs(doc, id)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "id": id})
		}
		return storyPayload(map[string]any{"path": file, "result": res})

	case "pov":
		if path == "" {
			return storyErr("path is required", nil)
		}
		scene := strings.TrimSpace(argString(args, "scene"))
		if scene == "" {
			return storyErr("scene is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		secretsLimit := story.DefaultPOVSecretsLimit
		if argBool(args, "all_secrets") {
			secretsLimit = 0
		}
		pctx, err := story.BuildPOVContextWithOptions(doc, scene, argString(args, "character"), story.POVOptions{SecretsLimit: secretsLimit})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "scene": pctx.Scene, "character": pctx.Character, "context": pctx})

	case "export":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		form := strings.ToLower(strings.TrimSpace(argString(args, "form")))
		if form == "" {
			form = doc.FormOrDefault()
		}
		text, err := story.Export(doc, form)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if out := strings.TrimSpace(argString(args, "out")); out != "" {
			if dir := filepath.Dir(out); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return storyErr(err.Error(), nil)
				}
			}
			if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
				return storyErr(err.Error(), nil)
			}
			return storyPayload(map[string]any{"path": file, "form": form, "out": out, "bytes": len(text)})
		}
		return storyPayload(map[string]any{"path": file, "form": form, "content": text})

	case "to_timeline":
		projectRef := strings.TrimSpace(argString(args, "project"))
		storyRef := strings.TrimSpace(argString(args, "story"))
		if projectRef != "" || storyRef != "" {
			if projectRef == "" || storyRef == "" {
				return storyErr("to_timeline with project needs project and story together", nil)
			}
			if path != "" || strings.TrimSpace(argString(args, "out")) != "" {
				return storyErr("to_timeline with project + story takes no path/out; the timeline is registered in the project", nil)
			}
			p, perr := project.ResolveStoredProject(projectRef)
			if perr != nil {
				return storyErr(perr.Error(), nil)
			}
			ref, rerr := p.Story(storyRef)
			if rerr != nil {
				return storyErr(rerr.Error(), nil)
			}
			doc, lerr := story.LoadFile(ref.SourcePath)
			if lerr != nil {
				return storyErr(lerr.Error(), map[string]any{"path": ref.SourcePath})
			}
			tlName := strings.TrimSpace(argString(args, "name"))
			if tlName == "" {
				tlName = ref.Entry.Name
			}
			info, cerr := project.CreateTimeline(p.Root, tlName, project.CreateOptions{
				Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0),
				StoryID: ref.Entry.ID, StoryRevision: doc.Revision,
			})
			if cerr != nil {
				return storyErr(cerr.Error(), nil)
			}
			if _, werr := timeline.WriteRuntimeFile(info.Dir); werr != nil {
				_, _ = project.RemoveTimeline(p.Root, info.ID)
				return storyErr(werr.Error(), nil)
			}
			res, perr2 := story.ProjectToTimeline(doc, info.Dir, story.ToTimelineOptions{
				Width: argInt(args, "width"), Height: argInt(args, "height"),
				FPS: argFloat(args, "fps", 0), DefaultShotSeconds: argFloat(args, "shot_seconds", 0),
				Force: true, BaseDir: filepath.Dir(ref.SourcePath), Refs: argString(args, "refs"),
			})
			if perr2 != nil {
				_, _ = project.RemoveTimeline(p.Root, info.ID)
				return storyErr(perr2.Error(), map[string]any{"path": ref.SourcePath})
			}
			if fresh, lerr := project.Load(p.Root); lerr == nil {
				for _, tli := range fresh.Info().Timelines {
					if tli.ID == info.ID {
						info = tli
						break
					}
				}
			}
			return storyPayload(map[string]any{
				"project": p.Manifest.Name, "storyId": ref.Entry.ID, "story": ref.Entry.Name,
				"path": ref.SourcePath, "timeline": info, "timelineId": info.ID, "out": res.Path, "result": res,
			})
		}
		if path == "" {
			return storyErr("path is required", nil)
		}
		out := strings.TrimSpace(argString(args, "out"))
		if out == "" {
			return storyErr("out (timeline output directory) is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		res, err := story.ProjectToTimeline(doc, out, story.ToTimelineOptions{
			Width: argInt(args, "width"), Height: argInt(args, "height"),
			FPS: argFloat(args, "fps", 0), DefaultShotSeconds: argFloat(args, "shot_seconds", 0),
			Force: argBool(args, "force"), BaseDir: filepath.Dir(file), Refs: argString(args, "refs"),
		})
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "out": out})
		}
		return storyPayload(map[string]any{"path": file, "out": res.Path, "result": res})

	case "instantiate":
		if path == "" {
			return storyErr("path is required", nil)
		}
		scene := strings.TrimSpace(argString(args, "scene"))
		device := strings.TrimSpace(argString(args, "device"))
		if scene == "" || device == "" {
			return storyErr("scene and device are required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && doc.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, expected),
				map[string]any{"path": file, "revision": doc.Revision, "expectedRevision": expected})
		}
		params := map[string]any{}
		for k, v := range argObject(args, "params") {
			params[k] = v
		}
		ops, err := story.DeviceOps(doc, scene, device, params)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		next, notes, err := story.Apply(doc, ops)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "revision": doc.Revision})
		}
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if err := story.SaveFile(file, next); err != nil {
				return storyErr(err.Error(), map[string]any{"path": file})
			}
			written = true
		}
		created := story.CreatedIDsBetween(doc, next)
		return storyPayload(map[string]any{
			"path": file, "scene": scene, "device": device, "applied": len(ops), "notes": notes,
			"previousRevision": doc.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written, "createdIds": created,
		})

	case "kernel_create":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, err := story.ResolveKernelCreatePath(path)
		if err != nil {
			return storyErr(err.Error(), nil)
		}
		if _, serr := os.Stat(file); serr == nil && !argBool(args, "force") {
			return storyErr(fmt.Sprintf("%s already exists (use force=true to overwrite)", file), map[string]any{"path": file})
		}
		name := strings.TrimSpace(argString(args, "name"))
		if name == "" {
			name = storyDefaultKernelName(file)
		}
		k := story.NewKernel(name)
		if err := story.SaveKernelFile(file, k); err != nil {
			return storyErr(err.Error(), nil)
		}
		return storyPayload(map[string]any{"path": file, "name": k.Name, "revision": k.Revision})

	case "kernel_show":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveKernelSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		k, err := story.LoadKernelFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "counts": k.Counts(), "kernel": k})

	case "kernel_apply":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveKernelSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		k, err := story.LoadKernelFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && k.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, k.Revision, expected),
				map[string]any{"path": file, "revision": k.Revision, "expectedRevision": expected})
		}
		ops, err := decodeStoryOps(args["ops"])
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		next, notes, err := story.ApplyKernel(k, ops)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "revision": k.Revision})
		}
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if err := story.SaveKernelFile(file, next); err != nil {
				return storyErr(err.Error(), map[string]any{"path": file})
			}
			written = true
		}
		created := story.CreatedKernelIDsBetween(k, next)
		return storyPayload(map[string]any{
			"path": file, "applied": len(ops), "notes": notes,
			"previousRevision": k.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written, "createdIds": created,
		})

	case "kernel_check":
		if path == "" {
			return storyErr("path is required", nil)
		}
		report := story.CheckKernelFile(path)
		errs, warns := report.IssueCounts()
		return storyPayload(map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "revision": report.Revision,
			"characters": report.Characters, "facts": report.Facts, "events": report.Events,
			"variants": report.Variants, "errors": errs, "warnings": warns, "issues": report.Issues,
		})

	case "series_create":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, err := story.ResolveSeriesCreatePath(path)
		if err != nil {
			return storyErr(err.Error(), nil)
		}
		if _, serr := os.Stat(file); serr == nil && !argBool(args, "force") {
			return storyErr(fmt.Sprintf("%s already exists (use force=true to overwrite)", file), map[string]any{"path": file})
		}
		name := strings.TrimSpace(argString(args, "name"))
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
			if strings.EqualFold(filepath.Base(file), story.DefaultSeriesFile) {
				if dir := filepath.Base(filepath.Dir(file)); dir != "" && dir != "." {
					name = dir
				}
			}
		}
		s := story.NewSeries(name)
		if err := story.SaveSeriesFile(file, s); err != nil {
			return storyErr(err.Error(), nil)
		}
		return storyPayload(map[string]any{"path": file, "name": s.Name, "revision": s.Revision})

	case "shots_create":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		shotsFile := story.ShotsFileBeside(file)
		if _, serr := os.Stat(shotsFile); serr == nil && !argBool(args, "force") {
			return storyErr(fmt.Sprintf("%s already exists (use force=true to overwrite)", shotsFile), map[string]any{"path": file, "shots": shotsFile})
		}
		name := strings.TrimSpace(argString(args, "name"))
		if name == "" {
			if doc, derr := story.LoadFile(file); derr == nil && strings.TrimSpace(doc.Name) != "" {
				name = doc.Name
			}
		}
		s := story.NewShots(name)
		if err := story.SaveShotsFile(shotsFile, s); err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "shots": shotsFile})
		}
		return storyPayload(map[string]any{"path": file, "shots": shotsFile, "name": s.Name, "revision": s.Revision})

	case "shots_show":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		shotsFile := story.ShotsFileBeside(file)
		shots, serr := story.LoadShotsFile(shotsFile)
		if serr != nil {
			msg := serr.Error()
			if os.IsNotExist(serr) {
				msg = fmt.Sprintf("no shots ledger at %s (create one with vivat_story action=shots_create)", shotsFile)
			}
			return storyErr(msg, map[string]any{"path": file, "shots": shotsFile})
		}
		board := story.BuildShotsBoardForScript(doc, file, shots)
		if block := strings.TrimSpace(argString(args, "block")); block != "" {
			detail, derr := story.BuildShotDetail(doc, shots, board, block)
			if derr != nil {
				return storyErr(derr.Error(), map[string]any{"path": file, "shots": shotsFile})
			}
			detail.Meta = detail.Requirement.MetaForFingerprint(detail.State.Fingerprint, file)
			return storyPayload(map[string]any{"path": file, "shots": shotsFile, "detail": detail})
		}
		payload := map[string]any{"path": file, "shots": shotsFile, "board": board}
		if from, limit := argInt(args, "from"), argInt(args, "limit"); from > 1 || limit > 0 {
			var window story.ShotsWindow
			board, window = story.WindowShotsBoard(board, from, limit)
			payload["board"] = board
			payload["page"] = window
		}
		return storyPayload(payload)

	case "shots_apply":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		shotsFile := story.ShotsFileBeside(file)
		shots, serr := story.LoadShotsFile(shotsFile)
		if serr != nil {
			msg := serr.Error()
			if os.IsNotExist(serr) {
				msg = fmt.Sprintf("no shots ledger at %s (create one with vivat_story action=shots_create)", shotsFile)
			}
			return storyErr(msg, map[string]any{"path": file, "shots": shotsFile})
		}
		doc, derr := story.LoadFile(file)
		if derr != nil {
			return storyErr(derr.Error(), map[string]any{"path": file, "shots": shotsFile})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && shots.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", shotsFile, shots.Revision, expected),
				map[string]any{"path": file, "shots": shotsFile, "revision": shots.Revision, "expectedRevision": expected})
		}
		ops, oerr := decodeStoryOps(args["ops"])
		if oerr != nil {
			return storyErr(oerr.Error(), map[string]any{"path": file, "shots": shotsFile})
		}
		next, notes, aerr := story.ApplyShots(shots, doc, ops)
		if aerr != nil {
			return storyErr(aerr.Error(), map[string]any{"path": file, "shots": shotsFile, "revision": shots.Revision})
		}
		diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if werr := story.SaveShotsFile(shotsFile, next); werr != nil {
				return storyErr(werr.Error(), map[string]any{"path": file, "shots": shotsFile})
			}
			written = true
		}
		payload := map[string]any{
			"path": file, "shots": shotsFile, "applied": len(ops), "notes": notes,
			"previousRevision": shots.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written, "changed": diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		return storyPayload(payload)

	case "shots_attach":
		if path == "" {
			return storyErr("path is required", nil)
		}
		block := strings.TrimSpace(argString(args, "block"))
		if block == "" {
			return storyErr("block is required", nil)
		}
		jobID := strings.TrimSpace(argString(args, "job"))
		assetRef := strings.TrimSpace(argString(args, "asset"))
		if (jobID == "") == (assetRef == "") {
			return storyErr("pass exactly one of job or asset", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		shotsFile := story.ShotsFileBeside(file)
		shots, serr := story.LoadShotsFile(shotsFile)
		if serr != nil {
			msg := serr.Error()
			if os.IsNotExist(serr) {
				msg = fmt.Sprintf("no shots ledger at %s (create one with vivat_story action=shots_create)", shotsFile)
			}
			return storyErr(msg, map[string]any{"path": file, "shots": shotsFile})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && shots.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", shotsFile, shots.Revision, expected),
				map[string]any{"path": file, "shots": shotsFile, "revision": shots.Revision, "expectedRevision": expected})
		}
		op := story.Op{"op": "add_take", "block": block}
		if jobID != "" {
			op["job"] = jobID
		} else {
			op["asset"] = assetRef
		}
		if note := strings.TrimSpace(argString(args, "note")); note != "" {
			op["note"] = note
		}
		next, notes, aerr := story.ApplyShots(shots, doc, []story.Op{op})
		if aerr != nil {
			return storyErr(aerr.Error(), map[string]any{"path": file, "shots": shotsFile, "revision": shots.Revision})
		}
		diff := story.DiffLines(story.PrintShotsXML(shots), story.PrintShotsXML(next))
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if werr := story.SaveShotsFile(shotsFile, next); werr != nil {
				return storyErr(werr.Error(), map[string]any{"path": file, "shots": shotsFile})
			}
			written = true
		}
		payload := map[string]any{
			"path": file, "shots": shotsFile, "applied": 1, "notes": notes,
			"previousRevision": shots.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written, "changed": diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		return storyPayload(payload)

	case "shots_produce":
		if path == "" {
			return storyErr("path is required", nil)
		}
		block := strings.TrimSpace(argString(args, "block"))
		if block == "" {
			return storyErr("block is required", nil)
		}
		capStr := strings.ToLower(strings.TrimSpace(argString(args, "capability")))
		if capStr == "" {
			capStr = "video"
		}
		if capStr != "video" && capStr != "image" {
			return storyErr("capability must be video or image", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		shotsFile := story.ShotsFileBeside(file)
		shots, serr := story.LoadShotsFile(shotsFile)
		if serr != nil {
			msg := serr.Error()
			if os.IsNotExist(serr) {
				msg = fmt.Sprintf("no shots ledger at %s (create one with vivat_story action=shots_create)", shotsFile)
			}
			return storyErr(msg, map[string]any{"path": file, "shots": shotsFile})
		}
		spec, gerr := story.BuildShotGenerationSpec(doc, shots, file, block)
		if gerr != nil {
			return storyErr(gerr.Error(), map[string]any{"path": file, "shots": shotsFile})
		}
		provider := argString(args, "provider")
		if provider == "" {
			provider = spec.Provider
		}
		model := argString(args, "model")
		if model == "" {
			model = spec.Model
		}
		rawRefs := append([]string{}, argStringSlice(args, "image_refs")...)
		if payload, ok := FirstRemotePathIn(ctx, "attachment", "", rawRefs); ok {
			return storyErr(payload, nil)
		}
		refs := make([]any, 0, len(spec.Refs)+len(argStringSlice(args, "image_refs")))
		for _, r := range spec.Refs {
			refs = append(refs, r)
		}
		for _, r := range argStringSlice(args, "image_refs") {
			refs = append(refs, r)
		}
		meta := make(map[string]any, len(spec.Meta))
		for k, v := range spec.Meta {
			meta[k] = v
		}
		genArgs := map[string]any{
			"capability": capStr, "prompt": spec.Prompt, "provider": provider, "model": model,
			"image_refs": refs, "meta": meta,
			"dry_run": argBool(args, "dry_run"), "background": argBool(args, "background"),
		}
		if capStr == "video" && spec.DurationSec > 0 {
			genArgs["duration"] = int(math.Ceil(spec.DurationSec))
		}
		if capStr == "image" {
			genArgs["count"] = 1
		}
		return handleGenerate(ctx, genArgs)

	case "shots_check":
		if path == "" {
			return storyErr("path is required", nil)
		}
		requireMode := strings.ToLower(strings.TrimSpace(argString(args, "require")))
		if requireMode != "" && requireMode != "approved" {
			return storyErr("require supports only \"approved\"", nil)
		}
		file, _, rerr := story.ResolveSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		doc, err := story.LoadFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		shotsFile := story.ShotsFileBeside(file)
		shots, serr := story.LoadShotsFile(shotsFile)
		if serr != nil {
			msg := serr.Error()
			if os.IsNotExist(serr) {
				msg = fmt.Sprintf("no shots ledger at %s (create one with vivat_story action=shots_create)", shotsFile)
			}
			return storyErr(msg, map[string]any{"path": file, "shots": shotsFile})
		}
		board := story.BuildShotsBoardForScript(doc, file, shots)
		issues := story.ShotsIssues(board)
		errs, warns := 0, 0
		for _, is := range issues {
			if is.Severity == "error" {
				errs++
			} else {
				warns++
			}
		}
		unmet := []string{}
		if requireMode == "approved" {
			for _, st := range board.Shots {
				if st.Status != story.ShotStatusApproved {
					unmet = append(unmet, st.Block)
				}
			}
		}
		ok := errs == 0 && len(unmet) == 0
		payload := map[string]any{
			"ok": ok, "path": file, "shots": shotsFile, "revision": board.Revision,
			"counts": board.Counts, "issues": issues, "errors": errs, "warnings": warns,
		}
		if requireMode != "" {
			payload["require"] = requireMode
			payload["unmet"] = unmet
		}
		return storyPayload(payload)

	case "series_outline":
		if path == "" {
			return storyErr("path is required", nil)
		}
		res, oerr := story.SeriesOutlineFile(path)
		if oerr != nil {
			return storyErr(oerr.Error(), nil)
		}
		return storyPayload(map[string]any{"path": res.Path, "outline": res})

	case "series_grep":
		if path == "" {
			return storyErr("path is required", nil)
		}
		pattern := argString(args, "pattern")
		if strings.TrimSpace(pattern) == "" {
			return storyErr("pattern is required", nil)
		}
		file, _, rerr := story.ResolveSeriesSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		series, lerr := story.LoadSeriesFile(file)
		if lerr != nil {
			return storyErr(lerr.Error(), map[string]any{"path": file})
		}
		res, gerr := story.SeriesGrep(series, file, story.GrepOptions{
			Pattern: pattern, Scene: argString(args, "scene"), What: argString(args, "what"),
			CaseSensitive: argBool(args, "case_sensitive"), Limit: argInt(args, "limit"),
		})
		if gerr != nil {
			return storyErr(gerr.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "result": res})

	case "series_show":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSeriesSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		s, err := story.LoadSeriesFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		return storyPayload(map[string]any{"path": file, "series": s})

	case "series_apply":
		if path == "" {
			return storyErr("path is required", nil)
		}
		file, _, rerr := story.ResolveSeriesSource(path)
		if rerr != nil {
			return storyErr(rerr.Error(), nil)
		}
		s, err := story.LoadSeriesFile(file)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		if expected := storyExpectedRevision(args); expected >= 0 && s.Revision != expected {
			return storyErr(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, s.Revision, expected),
				map[string]any{"path": file, "revision": s.Revision, "expectedRevision": expected})
		}
		ops, err := decodeStoryOps(args["ops"])
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file})
		}
		next, notes, err := story.ApplySeries(s, ops)
		if err != nil {
			return storyErr(err.Error(), map[string]any{"path": file, "revision": s.Revision})
		}
		dryRun := argBool(args, "dry_run")
		written := false
		if !dryRun {
			if err := story.SaveSeriesFile(file, next); err != nil {
				return storyErr(err.Error(), map[string]any{"path": file})
			}
			written = true
		}
		return storyPayload(map[string]any{
			"path": file, "applied": len(ops), "notes": notes,
			"previousRevision": s.Revision, "revision": next.Revision,
			"dryRun": dryRun, "written": written,
		})

	case "series_check":
		if path == "" {
			return storyErr("path is required", nil)
		}
		report := story.CheckSeriesFile(path)
		return storyPayload(map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "revision": report.Revision,
			"episodes": report.Episodes, "totalSeconds": report.TotalSeconds,
			"errors": report.Errors, "warnings": report.Warnings, "issues": report.Issues,
		})
	}
	return storyErr(fmt.Sprintf("unknown action %q (use create|show|apply|check|simulate|leakscan|personascan|plausibilityscan|pov|outline|read|grep|refs|export|to_timeline|instantiate|devices|device|kernel_create|kernel_show|kernel_apply|kernel_check|series_create|series_show|series_apply|series_check|series_outline|series_grep|shots_create|shots_show|shots_apply|shots_attach|shots_check|shots_produce)", action), nil)
}
