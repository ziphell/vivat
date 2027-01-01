package mcp

import (
	"context"
	"strings"

	"github.com/vivat-ai/vivat/internal/editing"
	"github.com/vivat-ai/vivat/internal/surface"
)

func handleEditing(ctx context.Context, args map[string]any) (string, bool) {
	prompt := argString(args, "prompt")
	if prompt == "" {
		return jsonPayload("vivat.mcp-editing@1", map[string]any{"ok": false, "error": "prompt is required"}), true
	}
	cfg, err := surface.LoadCtx(ctx)
	if err != nil {
		return jsonPayload("vivat.mcp-editing@1", map[string]any{"ok": false, "error": err.Error()}), true
	}
	session := argString(args, "session")
	if session == "" {
		session = argString(args, "thread")
	}
	res, rerr := editing.Run(ctx, cfg, editing.Options{
		Prompt:   prompt,
		Path:     argString(args, "path"),
		Project:  argString(args, "project"),
		Timeline: argString(args, "timeline"),
		Media:    argStringSlice(args, "media"),
		Width:    argInt(args, "width"),
		Height:   argInt(args, "height"),
		FPS:      argFloat(args, "fps", 0),
		Session:  session,
		Provider: argString(args, "provider"),
		Model:    argString(args, "model"),
		MaxSteps: argInt(args, "max_steps"),
		Timeout:  timeoutSecondsFrom(args, 0),
	})
	payload := map[string]any{"ok": false}
	if res != nil {
		payload["status"] = res.Status
		payload["provider"] = res.Provider
		payload["model"] = res.Model
		payload["path"] = res.Path
		payload["revision"] = res.Revision
		payload["summary"] = res.Summary
		payload["applied"] = res.Applied
		payload["steps"] = res.Steps
		payload["modelCalls"] = res.ModelCalls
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
		if res.TimelineID != "" {
			payload["timelineId"] = res.TimelineID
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
		payload["ok"] = res.OK
	}
	if rerr != nil {
		payload["ok"] = false
		payload["error"] = rerr.Error()
		return jsonPayload("vivat.mcp-editing@1", payload), true
	}
	if strings.TrimSpace(res.Error) != "" {
		payload["error"] = res.Error
	}
	return jsonPayload("vivat.mcp-editing@1", payload), !res.OK
}
