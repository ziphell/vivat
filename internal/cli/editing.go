package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/editing"
	"github.com/vivat-ai/vivat/internal/surface"
)

const editingUsage = `usage: vivat edit <timeline> <prompt...> [--thread <handle>] [--provider p --model m] [--max-steps 8] [--timeout 30m] [--json]
       vivat edit --project <name> --timeline <id|name> <prompt...> [options]
       vivat edit --thread <handle> <prompt...> [options]

vivat_editing is a bounded timeline-editing workflow: an internal LLM loop reads the timeline,
calls a fixed allowlist of timeline tools (state/read/ops/apply/check) and applies TLML ops.
There is no shell, no memory and no session runtime; each call returns an editing thread handle
that can be passed back with --thread to continue or branch.`

func cmdEditing(e *env, args []string) int {
	fs := newFlagSet("edit")
	promptFlag := fs.String("prompt", "", "editing instruction (alternative to positional prompt words)")
	pathFlag := fs.String("path", "", "timeline path/dir (alternative to the positional timeline target)")
	projectFlag := fs.String("project", "", "project name/id (with --timeline, or resolving the timeline target)")
	timelineFlag := fs.String("timeline", "", "timeline id/name inside --project")
	thread := fs.String("thread", "", "earlier editing thread handle to continue / branch from")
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
	if strings.TrimSpace(*thread) != "" {
		// Follow-up: target/model come from the thread; positionals are the prompt.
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
		Prompt: prompt, Path: targetPath, Project: pRef, Timeline: tRef, Thread: strings.TrimSpace(*thread),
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
	if res.Thread != "" {
		fmt.Fprintf(e.out, "— thread %s\n", res.Thread)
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
	if res.Checks != nil {
		payload["checks"] = res.Checks
	}
	if len(res.Usage) > 0 {
		payload["usage"] = res.Usage
	}
	if res.Error != "" {
		payload["error"] = res.Error
	}
	return payload
}
