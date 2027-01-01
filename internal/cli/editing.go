package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/editing"
	"github.com/vivat-ai/vivat/internal/surface"
)

const editingUsage = `usage: vivat edit --project <name> [--timeline <id|new-name>] <prompt...> [--media ref]... [--session <id>] [--provider p --model m] [--max-steps 8] [--timeout 30m] [--json]
       vivat edit <project-timeline-path> <prompt...> [options]
       vivat edit --session <id> <prompt...> [options]

vivat_editing is a bounded, project-scoped editing workflow: an internal LLM loop works inside
ONE project and can read/edit ANY of its timelines (timeline_list; timeline tools accept a
timeline selector, timeline_create adds a new timeline to the project), plus media tools
(recording, understand, transcribe/ASR, tts/voices, generate, import_media, story/shots tools, timeline_reproject and timeline_export single/batch). --project is required; --timeline is only
the initial active timeline (an existing id/name, or a new name creates it). --media exposes
asset:<id>/local files as editing material. Sessions belong to the project and are persisted at
$VIVAT_HOME/projects/<project>/sessions/<id>/session.jsonl (synced with the project bundle);
pass --session (or --thread) to continue. There is no shell and no external memory.`

func cmdEditing(e *env, args []string) int {
	fs := newFlagSet("edit")
	promptFlag := fs.String("prompt", "", "editing instruction (alternative to positional prompt words)")
	pathFlag := fs.String("path", "", "timeline path/dir (alternative to the positional timeline target)")
	projectFlag := fs.String("project", "", "existing project name/id; with --timeline edits or creates that timeline, alone lets the loop create a new timeline in it")
	timelineFlag := fs.String("timeline", "", "timeline id/name inside --project (missing name creates a new timeline with that name)")
	var media stringList
	fs.Var(&media, "media", "media reference exposed to the loop as editing material: asset:<id> or local path (repeatable)")
	width := fs.Int("width", 0, "width in pixels for a newly created timeline (default 1920)")
	height := fs.Int("height", 0, "height in pixels for a newly created timeline (default 1080)")
	fps := fs.Float64("fps", 0, "frame rate for a newly created timeline (default 30)")
	sessionFlag := fs.String("session", "", "existing editing session id to continue (appends to its session.jsonl)")
	thread := fs.String("thread", "", "alias of --session")
	provider := fs.String("provider", "", "text model provider (default: models.defaults.text)")
	model := fs.String("model", "", "text model id, <provider>://<model>")
	maxSteps := fs.Int("max-steps", editing.DefaultMaxSteps, "maximum model/tool loop steps")
	timeout := fs.Duration("timeout", editing.DefaultTimeout, "timeout per model call, e.g. 30m (the loop is bounded by --max-steps)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	targetPath := strings.TrimSpace(*pathFlag)
	pRef := strings.TrimSpace(*projectFlag)
	tRef := strings.TrimSpace(*timelineFlag)
	prompt := strings.TrimSpace(*promptFlag)
	sessionID := strings.TrimSpace(*sessionFlag)
	if sessionID == "" {
		sessionID = strings.TrimSpace(*thread)
	}
	if sessionID != "" {
		// Follow-up: target/model come from the session; positionals are the prompt.
		if prompt == "" && len(rest) > 0 {
			prompt = strings.Join(rest, " ")
		}
	} else {
		if targetPath == "" && pRef == "" && tRef == "" {
			if len(rest) == 0 {
				fmt.Fprintln(e.err, editingUsage)
				return ExitUsage
			}
			targetPath = rest[0]
			rest = rest[1:]
		}
		if prompt == "" && len(rest) > 0 {
			prompt = strings.Join(rest, " ")
		}
	}
	if prompt == "" {
		fmt.Fprintln(e.err, editingUsage)
		return ExitUsage
	}
	cfg, cerr := surface.Load()
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	res, rerr := editing.Run(context.Background(), cfg, editing.Options{
		Prompt: prompt, Path: targetPath, Project: pRef, Timeline: tRef, Media: []string(media),
		Width: *width, Height: *height, FPS: *fps,
		Thread:   strings.TrimSpace(*thread),
		Provider: *provider, Model: *model, MaxSteps: *maxSteps, Timeout: *timeout,
		Progress: func(stage string) {
			if !*asJSON {
				fmt.Fprintln(e.err, "[edit]", stage)
			}
		},
	})
	payload := map[string]any{"ok": false}
	if res != nil {
		payload = editingPayload(res)
	}
	if rerr != nil {
		payload["ok"] = false
		payload["error"] = rerr.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-editing@1", payload)
		} else {
			fmt.Fprintln(e.err, "error:", rerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-editing@1", payload)
		if !res.OK {
			return ExitError
		}
		return ExitOK
	}
	if res.Summary != "" {
		fmt.Fprintln(e.out, res.Summary)
	}
	if res.Status != "succeeded" && res.Error != "" {
		fmt.Fprintln(e.err, "status:", res.Status, "—", res.Error)
	}
	fmt.Fprintf(e.out, "— timeline %s revision %d · %d op(s) applied · %d step(s)\n", res.Path, res.Revision, res.Applied, len(res.Steps))
	if res.Checks != nil {
		state := "ok"
		if !res.Checks.OK {
			state = fmt.Sprintf("%d issue(s)", len(res.Checks.Issues))
		}
		fmt.Fprintf(e.out, "— check %s\n", state)
	}
	if res.Session != "" {
		fmt.Fprintf(e.out, "— session %s\n", res.Session)
	}
	if !res.OK {
		return ExitError
	}
	return ExitOK
}

func editingPayload(res *editing.Result) map[string]any {
	payload := map[string]any{
		"ok":         res.OK,
		"status":     res.Status,
		"provider":   res.Provider,
		"model":      res.Model,
		"path":       res.Path,
		"revision":   res.Revision,
		"summary":    res.Summary,
		"applied":    res.Applied,
		"steps":      res.Steps,
		"modelCalls": res.ModelCalls,
	}
	if res.TimelineID != "" {
		payload["timelineId"] = res.TimelineID
	}
	if res.Session != "" {
		payload["session"] = res.Session
	}
	if res.Thread != "" {
		payload["thread"] = res.Thread
	}
	if res.ParentThread != "" {
		payload["parentThread"] = res.ParentThread
	}
	if res.Project != "" {
		payload["project"] = res.Project
	}
	if res.Timeline != "" {
		payload["timeline"] = res.Timeline
	}
	if res.Created {
		payload["created"] = true
	}
	if res.Checks != nil {
		payload["checks"] = res.Checks
	}
	if len(res.TimelineChecks) > 0 {
		payload["timelineChecks"] = res.TimelineChecks
	}
	if len(res.Exports) > 0 {
		payload["exports"] = res.Exports
	}
	if len(res.Usage) > 0 {
		payload["usage"] = res.Usage
	}
	if res.Error != "" {
		payload["error"] = res.Error
	}
	return payload
}
