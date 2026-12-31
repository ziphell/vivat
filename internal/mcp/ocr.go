package mcp

import (
	"context"
	"strings"

	"github.com/vivat-ai/vivat/internal/ocr"
)

func handleOCR(ctx context.Context, args map[string]any) (string, bool) {
	ref := argString(args, "media")
	if ref == "" {
		ref = argString(args, "ref")
	}
	if ref == "" {
		return jsonPayload("vivat.mcp-ocr@1", map[string]any{"ok": false, "error": "media (asset:<id> or local path) is required"}), true
	}
	if payload, ok := remotePathProblem(ctx, "attachment", "", ref); ok {
		return payload, true
	}
	action := strings.ToLower(strings.TrimSpace(argString(args, "action")))
	if action == "" {
		action = "run"
	}
	if action != "run" && action != "extract" {
		return jsonPayload("vivat.mcp-ocr@1", map[string]any{"ok": false, "action": action, "error": "unknown action (use run); manage local OCR models with vivat_models target=ocr"}), true
	}
	req := ocr.Request{
		Ref: ref, Model: argString(args, "model"), Mode: argString(args, "mode"),
		FPS: argFloat(args, "fps", 0), MaxFrames: argInt(args, "max_frames"),
		MinScore: argFloat(args, "min_score", 0), MinDuration: argFloat(args, "min_duration", 0),
		MaxEdge: argInt(args, "max_edge"), From: argFloat(args, "from", 0), To: argFloat(args, "to", 0),
		OutPath: argString(args, "out"), Format: argString(args, "format"),
		Save: argBool(args, "save"), Timeout: timeoutSecondsFrom(args, 0),
	}
	res, err := ocr.Run(ctx, req)
	if err != nil {
		return jsonPayload("vivat.mcp-ocr@1", map[string]any{"ok": false, "media": ref, "error": err.Error()}), true
	}
	payload := map[string]any{
		"ok": true, "jobId": res.JobID, "engine": res.Engine, "model": res.Model, "mode": res.Mode,
		"source": res.Source, "sourceAssetId": res.SourceAssetID, "sourceName": res.SourceName,
		"cues": res.Cues, "text": res.Text, "srt": res.SRT, "duration": res.Duration, "frames": res.Frames,
		"timings": res.Timings, "format": res.Format, "subtitlePath": res.SubtitlePath,
		"scratch": res.Scratch, "saved": res.Saved, "subtitleAssetId": res.SubtitleAssetID,
		"indexNote": res.IndexNote,
	}
	if !res.Saved {
		payload["note"] = "subtitle file is a draft (not in the asset library); re-run with save=true to store the SRT as an asset"
	}
	return jsonPayload("vivat.mcp-ocr@1", payload), false
}
