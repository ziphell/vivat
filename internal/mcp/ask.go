package mcp

import (
	"context"
	"strings"

	"github.com/vivat-ai/vivat/internal/ask"
	"github.com/vivat-ai/vivat/internal/surface"
)

func filesFromArgs(args map[string]any) []ask.FileSpec {
	raw, ok := args["files"]
	if !ok {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]ask.FileSpec, 0, len(list))
	for _, item := range list {
		switch v := item.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				out = append(out, ask.FileSpec{Path: strings.TrimSpace(v)})
			}
		case map[string]any:
			path, _ := v["path"].(string)
			if strings.TrimSpace(path) == "" {
				continue
			}
			start := intFromAny(v["start_line"])
			end := intFromAny(v["end_line"])
			out = append(out, ask.FileSpec{Path: strings.TrimSpace(path), StartLine: start, EndLine: end})
		}
	}
	return out
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

func handleAsk(ctx context.Context, args map[string]any) (string, bool) {
	prompt := argString(args, "prompt")
	if prompt == "" {
		return jsonPayload("vivat.mcp-ask@1", map[string]any{"error": "prompt is required"}), true
	}
	images := argStringSlice(args, "images")
	files := filesFromArgs(args)
	filePaths := make([]string, 0, len(files))
	for _, f := range files {
		filePaths = append(filePaths, f.Path)
	}
	if payload, ok := FirstRemotePathIn(ctx, "attachment", "", append(images, filePaths...)); ok {
		return payload, true
	}
	cfg, err := surface.LoadCtx(ctx)
	if err != nil {
		return jsonPayload("vivat.mcp-ask@1", map[string]any{"error": err.Error()}), true
	}
	res, aerr := ask.Run(ctx, cfg, ask.Options{
		Prompt:   prompt,
		System:   argString(args, "system"),
		Thread:   argString(args, "thread"),
		Provider: argString(args, "provider"),
		Model:    argString(args, "model"),
		Images:   images,
		Files:    files,
		Timeout:  timeoutSecondsFrom(args, 0),
	})
	payload := map[string]any{}
	if res != nil {
		payload["text"] = res.Text
		if res.Facts != "" {
			payload["facts"] = res.Facts
		}
		if res.Thread != "" {
			payload["thread"] = res.Thread
		}
		if res.ParentThread != "" {
			payload["parentThread"] = res.ParentThread
		}
		if res.Provider != "" {
			payload["provider"] = res.Provider
		}
		if res.Model != "" {
			payload["model"] = res.Model
		}
		if len(res.Assets) > 0 {
			payload["assets"] = res.Assets
		}
		if res.Reused {
			payload["reused"] = true
		}
		if len(res.ReusedAssets) > 0 {
			payload["reusedAssets"] = res.ReusedAssets
		}
		if res.Job != nil {
			payload["job"] = res.Job
		}
		if len(res.Usage) > 0 {
			payload["usage"] = res.Usage
		}
	}
	if aerr != nil {
		payload["ok"] = false
		payload["error"] = aerr.Error()
		return jsonPayload("vivat.mcp-ask@1", payload), true
	}
	payload["ok"] = true
	return jsonPayload("vivat.mcp-ask@1", payload), false
}
