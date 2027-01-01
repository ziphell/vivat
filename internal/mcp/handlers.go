package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/doctor"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/taskops"
	"github.com/vivat-ai/vivat/internal/toolbox"
	"github.com/vivat-ai/vivat/internal/trace"
	"github.com/vivat-ai/vivat/internal/vindex"
	"github.com/vivat-ai/vivat/internal/voices"
)

// BuildHandlers returns the tool handlers for the fixed tool catalog.
func BuildHandlers() map[string]Handler {
	h := map[string]Handler{
		"vivat_generate":   handleGenerate,
		"vivat_understand": handleUnderstand,
		"vivat_ask":        handleAsk,
		"vivat_editing":    handleEditing,
		"vivat_recording":  handleRecording,
		"vivat_image":      handleImage,
		"vivat_video":      handleVideo,
		"vivat_ocr":        handleOCR,
		"vivat_story":      handleStory,
		"vivat_task":       handleTask,
		"vivat_asset":      handleAsset,
		"vivat_models":     handleModels,
		"vivat_voices":     handleVoices,
		"vivat_config":     handleConfig,
		"vivat_doctor":     handleDoctor,
		"vivat_project":    handleProject,
	}
	// Declarative plugin-contributed tools wrap a builtin tool handler.
	for _, pt := range toolbox.PluginTools() {
		def := pt
		base := h[def.BaseTool]
		if base == nil {
			continue
		}
		name := def.Name
		h[name] = func(ctx context.Context, args map[string]any) (string, bool) {
			return base(ctx, toolbox.ResolvePluginToolArgs(def, args))
		}
	}
	return h
}

func jsonPayload(format string, fields map[string]any) string {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["format"] = format
	data, err := json.Marshal(fields)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error())
	}
	return string(data)
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func argBool(args map[string]any, key string) bool {
	v, _ := args[key].(bool)
	return v
}

// argOptionalBool returns nil when the argument is absent, so callers can
// distinguish omitted (use protocol/upstream default) from explicit false.
func argOptionalBool(args map[string]any, key string) *bool {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	switch typed := v.(type) {
	case bool:
		return &typed
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(typed)); err == nil {
			return &b
		}
	}
	return nil
}

func argInt(args map[string]any, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	default:
		return 0
	}
}

func argStringSlice(args map[string]any, key string) []string {
	raw, ok := args[key].([]any)
	if !ok {
		if list, ok := args[key].([]string); ok {
			return list
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func argObject(args map[string]any, key string) map[string]any {
	obj, _ := args[key].(map[string]any)
	return obj
}

func argStringMap(args map[string]any, key string) map[string]string {
	obj := argObject(args, key)
	if obj == nil {
		return nil
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

func argProviderOptions(args map[string]any) map[string]map[string]any {
	obj := argObject(args, "provider_options")
	if len(obj) == 0 {
		return nil
	}
	out := make(map[string]map[string]any, len(obj))
	for ns, raw := range obj {
		if inner, ok := raw.(map[string]any); ok {
			out[ns] = inner
		}
	}
	return out
}

func handleGenerate(ctx context.Context, args map[string]any) (string, bool) {
	// Remote callers can only hand over assets: guard every reference argument
	// (arrays, first/last_frame_ref, and "<role>=<path>" role-prefixed values)
	// before anything reads a file.
	guardRefs := make([]string, 0, 8)
	for _, key := range []string{"image_refs", "video_refs", "audio_refs", "srt_refs"} {
		for _, raw := range argStringSlice(args, key) {
			guardRefs = append(guardRefs, gen.MediaRefTarget(raw))
		}
	}
	for _, key := range []string{"first_frame_ref", "last_frame_ref"} {
		if v := strings.TrimSpace(argString(args, key)); v != "" {
			guardRefs = append(guardRefs, gen.MediaRefTarget(v))
		}
	}
	if payload, ok := FirstRemotePathIn(ctx, "attachment", "", guardRefs); ok {
		return payload, true
	}
	capStr := strings.ToLower(argString(args, "capability"))
	var capability protocol.Capability
	switch capStr {
	case "image":
		capability = protocol.CapabilityImage
	case "video":
		capability = protocol.CapabilityVideo
	case "audio", "tts":
		capability = protocol.CapabilityAudio
	case "transcription", "asr":
		capability = protocol.CapabilityTranscription
	case "text", "chat", "llm":
		capability = protocol.CapabilityText
	default:
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": fmt.Sprintf("unknown capability %q (image|video|audio|transcription|text)", capStr)}), true
	}
	cfg, err := config.Load()
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	var frameRefs []string
	if v := strings.TrimSpace(argString(args, "first_frame_ref")); v != "" {
		frameRefs = append(frameRefs, gen.MediaRoleFirstFrame+"="+v)
	}
	if v := strings.TrimSpace(argString(args, "last_frame_ref")); v != "" {
		frameRefs = append(frameRefs, gen.MediaRoleLastFrame+"="+v)
	}
	imageRefArgs := append(frameRefs, argStringSlice(args, "image_refs")...)
	imageRefs, err := gen.ResolveMediaRefs(imageRefArgs, "image")
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	videoRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "video_refs"), "video")
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	audioRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "audio_refs"), "audio")
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	subtitleRefs, err := gen.ResolveMediaRefs(argStringSlice(args, "srt_refs"), "subtitle")
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	providerID, modelID, err := surface.ResolveTargetFor(cfg, surface.ActiveCtx(ctx), capability, argString(args, "provider"), argString(args, "model"))
	if action := strings.TrimSpace(argString(args, "action")); action != "" {
		if strings.TrimSpace(argString(args, "provider")) != "" || strings.TrimSpace(argString(args, "model")) != "" {
			return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": "action cannot be combined with provider/model"}), true
		}
		providerID, modelID, err = surface.ResolveActionFor(cfg, surface.ActiveCtx(ctx), capability, action)
	}
	if err != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": err.Error()}), true
	}
	dryRun := argBool(args, "dry_run")
	if argBool(args, "background") && dryRun {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": "dry_run cannot be combined with background"}), true
	}
	idempotencyKey := strings.TrimSpace(argString(args, "idempotency_key"))
	timeout := time.Duration(argFloat(args, "timeout_seconds", 0) * float64(time.Second))
	maxCost := argFloat(args, "max_cost", 0)
	if maxCost < 0 {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": "max_cost must be zero or positive"}), true
	}
	maxCostCurrency := strings.ToUpper(strings.TrimSpace(argString(args, "max_cost_currency")))
	if maxCostCurrency != "" && !pricing.ValidCurrencyCode(maxCostCurrency) {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": "max_cost_currency must be an ISO-style currency code like USD or CNY"}), true
	}
	imageParameters := argObject(args, "image_parameters")
	if imageParameters == nil {
		imageParameters = argObject(args, "imageParameters")
	}
	req := gen.Request{
		Capability:       capability,
		ProviderID:       providerID,
		Model:            modelID,
		Prompt:           argString(args, "prompt"),
		Instructions:     argString(args, "instructions"),
		Images:           imageRefs,
		Videos:           videoRefs,
		Audios:           audioRefs,
		Subtitles:        subtitleRefs,
		AspectRatio:      argString(args, "aspect_ratio"),
		Resolution:       argString(args, "resolution"),
		Quality:          argString(args, "quality"),
		Duration:         argInt(args, "duration"),
		ImageCount:       argInt(args, "count"),
		GenerateAudio:    argOptionalBool(args, "generate_audio"),
		Watermark:        argBool(args, "watermark"),
		Mode:             argString(args, "mode"),
		Trace:            argBool(args, "trace"),
		ProviderOptions:  argProviderOptions(args),
		ImageParameters:  imageParameters,
		Extra:            argObject(args, "extra"),
		Meta:             argStringMap(args, "meta"),
		IdempotencyKey:   idempotencyKey,
		DryRun:           dryRun,
		MaxCostMicros:    int64(math.Round(maxCost * 1_000_000)),
		MaxCostCurrency:  maxCostCurrency,
		TranscriptFormat: argString(args, "transcript_format"),
		Timeout:          timeout,
	}
	if argBool(args, "mute_video_refs") || argBool(args, "mute_video_ref") {
		if req.Extra == nil {
			req.Extra = map[string]any{}
		}
		req.Extra["muteVideoRefs"] = true
	}
	if derr := gen.ApplyRequestDefaults(cfg, &req); derr != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": derr.Error()}), true
	}
	if !dryRun {
		reservation, rerr := gen.ReserveIdempotency(&req)
		if rerr != nil {
			return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": rerr.Error()}), true
		}
		if reservation != nil && reservation.Replayed {
			return replayGenerateMCP(ctx, req, reservation, argBool(args, "background"))
		}
	}
	if dryRun || genbg.InlineMode() {
		result, err := gen.Run(ctx, cfg, req)
		fields := map[string]any{}
		if result != nil {
			for k, v := range generateResultFields(result) {
				fields[k] = v
			}
		}
		if err != nil {
			fields["error"] = err.Error()
			return jsonPayload("vivat.mcp-generate@1", fields), true
		}
		return jsonPayload("vivat.mcp-generate@1", fields), false
	}
	protocolID := cfg.Providers[providerID].Protocol
	if protocolID == "" {
		protocolID = providerID
	}
	spec := genbg.Spec{
		Capability: string(capability), Protocol: protocolID, Provider: providerID, Model: modelID,
		Prompt: req.Prompt, Instructions: req.Instructions,
		ImageRefs: imageRefArgs, VideoRefs: argStringSlice(args, "video_refs"),
		AudioRefs: argStringSlice(args, "audio_refs"), SrtRefs: argStringSlice(args, "srt_refs"),
		AspectRatio: req.AspectRatio, Resolution: req.Resolution, Quality: req.Quality,
		Duration: req.Duration, Count: req.ImageCount,
		GenerateAudio: req.GenerateAudio, Watermark: req.Watermark, Mode: req.Mode, Trace: req.Trace,
		ProviderOptions: req.ProviderOptions, ImageParameters: req.ImageParameters, Extra: req.Extra,
		Meta:             req.Meta,
		IdempotencyKey:   req.IdempotencyKey,
		TranscriptFormat: req.TranscriptFormat,
		TimeoutSeconds:   timeout.Seconds(),
		MaxCostMicros:    req.MaxCostMicros,
		MaxCostCurrency:  req.MaxCostCurrency,
	}
	store := jobs.NewStore(config.Home())
	jobID := strings.TrimSpace(req.JobID)
	if jobID == "" {
		jobID = jobs.NewID()
	}
	placeholder := jobs.Job{
		ID: jobID, Kind: "generate", Capability: string(capability), Status: jobs.StatusRunning,
		Provider: providerID, Protocol: protocolID, Model: modelID,
		PromptChars: len([]rune(req.Prompt)), CreatedAt: time.Now().UTC(), Stage: "starting",
		IdempotencyKey: req.IdempotencyKey,
	}
	if serr := store.Save(placeholder); serr != nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": serr.Error()}), true
	}
	logPath, pid, lerr := genbg.Launch(jobID, spec)
	if lerr != nil {
		placeholder.Status = jobs.StatusFailed
		placeholder.Error = lerr.Error()
		now := time.Now().UTC()
		placeholder.FinishedAt = &now
		_ = store.Save(placeholder)
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": lerr.Error(), "job": placeholder}), true
	}
	if cur, lerr := store.Load(jobID); lerr == nil && cur.PID == 0 {
		cur.PID = pid
		cur.UpdatedAt = time.Now().UTC()
		_ = store.Save(cur)
		placeholder = cur
	} else if lerr == nil {
		placeholder = cur
	} else {
		placeholder.PID = pid
		placeholder.UpdatedAt = time.Now().UTC()
		_ = store.Save(placeholder)
	}
	if argBool(args, "background") {
		status := placeholder.Status
		if status == "" {
			status = jobs.StatusRunning
		}
		payload := map[string]any{
			"ok": true, "background": true, "status": status, "job": placeholder, "log": logPath,
		}
		if trace.Enabled() {
			payload["trace"] = trace.Path(config.Home(), jobID)
		}
		return jsonPayload("vivat.mcp-generate@1", payload), false
	}

	// Default: every generation is a task executed by the detached helper; the
	// MCP call waits for the terminal record. If this call is cancelled or the
	// client times out, the helper keeps running and the result stays on the
	// job (recoverable via vivat_task show/wait).
	return waitForGenerateJobMCP(ctx, store, jobID, placeholder, timeout, false)
}

// replayGenerateMCP returns a job already bound to an idempotency key instead
// of creating a new job or calling the provider again.
func replayGenerateMCP(ctx context.Context, req gen.Request, reservation *gen.IdempotencyReservation, background bool) (string, bool) {
	job := reservation.Job
	if job == nil {
		return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": "idempotency replay has no job record"}), true
	}
	if background {
		status := job.Status
		if status == "" {
			status = jobs.StatusRunning
		}
		return jsonPayload("vivat.mcp-generate@1", map[string]any{
			"ok": true, "background": true, "replayed": true, "status": status, "job": job,
		}), false
	}
	if job.Status == jobs.StatusSucceeded {
		res, rerr := gen.ResultFromJob(*job)
		if rerr != nil {
			return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": rerr.Error(), "job": job}), true
		}
		res.Replayed = true
		return jsonPayload("vivat.mcp-generate@1", generateResultFields(res)), false
	}
	store := jobs.NewStore(config.Home())
	return waitForGenerateJobMCP(ctx, store, job.ID, *job, req.Timeout, true)
}

// progressTracker turns job polling into notifications/progress updates for
// clients that asked for progress (progressToken): at most one update every
// two seconds, or immediately when the job status or its percent changes. The
// progress number is elapsed seconds (monotonic, as the spec requires); total
// is the wait budget when known.
type progressTracker struct {
	start      time.Time
	last       time.Time
	lastStatus string
	lastPct    int
}

func newProgressTracker() *progressTracker { return &progressTracker{start: time.Now()} }

func (p *progressTracker) tick(ctx context.Context, status string, pct float64, totalSeconds float64) {
	now := time.Now()
	pctInt := int(pct * 100)
	if status == p.lastStatus && pctInt == p.lastPct && now.Sub(p.last) < 2*time.Second {
		return
	}
	p.lastStatus, p.lastPct, p.last = status, pctInt, now
	msg := "job status: " + status
	if status == "" {
		msg = "waiting for job"
	}
	if pctInt > 0 {
		msg = fmt.Sprintf("%s (%d%%)", msg, pctInt)
	}
	ReportProgress(ctx, now.Sub(p.start).Seconds(), totalSeconds, msg)
}

// waitForGenerateJobMCP polls a job until terminal and renders the MCP
// payload. replayed marks results served from the local idempotency ledger.
func waitForGenerateJobMCP(ctx context.Context, store *jobs.Store, jobID string, placeholder jobs.Job, timeout time.Duration, replayed bool) (string, bool) {
	effectiveTimeout := timeout
	if effectiveTimeout <= 0 {
		effectiveTimeout = gen.DefaultTimeout
	}
	deadline := time.Now().Add(effectiveTimeout + 2*time.Minute)
	tracker := newProgressTracker()
	for {
		job, lerr := store.Load(jobID)
		if lerr != nil {
			return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": lerr.Error(), "job": placeholder}), true
		}
		tracker.tick(ctx, string(job.Status), job.Progress, effectiveTimeout.Seconds())
		switch job.Status {
		case jobs.StatusSucceeded:
			res, rerr := gen.ResultFromJob(job)
			if rerr != nil {
				return jsonPayload("vivat.mcp-generate@1", map[string]any{"error": rerr.Error(), "job": job}), true
			}
			res.Replayed = replayed
			return jsonPayload("vivat.mcp-generate@1", generateResultFields(res)), false
		case jobs.StatusFailed, jobs.StatusCanceled, jobs.StatusInterrupted:
			detail := job.Error
			if detail == "" {
				detail = job.Status
			}
			payload := map[string]any{"status": string(protocol.StatusFailed), "error": detail, "job": job}
			if job.Status == jobs.StatusInterrupted {
				payload["hint"] = "the helper exited; call vivat_task with action=resume to keep polling a recorded remote task"
			}
			return jsonPayload("vivat.mcp-generate@1", payload), true
		}
		if !time.Now().Before(deadline) {
			return jsonPayload("vivat.mcp-generate@1", map[string]any{
				"ok": false, "timedOut": true, "status": job.Status, "job": job,
				"error": fmt.Sprintf("timed out after %s waiting for job %s (still %s; it was not cancelled and the helper keeps running)", (effectiveTimeout + 2*time.Minute).String(), job.ID, job.Status),
			}), true
		}
		select {
		case <-ctx.Done():
			return jsonPayload("vivat.mcp-generate@1", map[string]any{
				"ok": false, "status": job.Status, "job": job, "error": ctx.Err().Error(),
				"hint": "the generation continues in the background; call vivat_task action=show or action=wait with this job id",
			}), true
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func mcpAssetPaths(list []assets.Asset) map[string]string {
	store := assets.NewStore(config.Home())
	out := make(map[string]string, len(list))
	for _, a := range list {
		if a.ID == "" {
			continue
		}
		p, err := store.BlobPath(a.ID)
		if err != nil || p == "" {
			continue
		}
		if abs, aerr := pathx.Abs(p); aerr == nil {
			p = abs
		}
		out[a.ID] = p
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func generateResultFields(result *gen.Result) map[string]any {
	fields := map[string]any{}
	if result == nil {
		return fields
	}
	if result.DryRun && result.Plan != nil {
		fields["dryRun"] = true
		fields["plan"] = result.Plan
	}
	if result.Job != nil {
		fields["job"] = result.Job
	}
	if len(result.Assets) > 0 {
		fields["assets"] = result.Assets
		if paths := mcpAssetPaths(result.Assets); len(paths) > 0 {
			fields["assetPaths"] = paths
		}
	}
	if result.Status != "" {
		fields["status"] = string(result.Status)
	}
	if len(result.Usage) > 0 {
		fields["usage"] = result.Usage
	}
	if len(result.Metadata) > 0 {
		fields["metadata"] = result.Metadata
	}
	if result.Text != "" {
		fields["text"] = result.Text
	}
	if result.Reasoning != "" {
		fields["reasoning"] = result.Reasoning
	}
	if result.Transcription != nil {
		fields["transcription"] = result.Transcription
	}
	if result.Replayed {
		fields["replayed"] = true
	}
	if result.Job != nil {
		if tp := mcpTracePath(result.Job.ID); tp != "" {
			fields["trace"] = tp
		}
	}
	return fields
}

// mcpTracePath returns the trace JSONL path when a non-empty trace exists.
func mcpTracePath(jobID string) string {
	if strings.TrimSpace(jobID) == "" {
		return ""
	}
	p := trace.Path(config.Home(), jobID)
	if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 0 {
		return p
	}
	return ""
}

// mcpTaskSummary is the compact task-list view: enough to find the job and
// call vivat_task action=show for its full record.
type mcpTaskSummary struct {
	ID         string            `json:"id"`
	Kind       string            `json:"kind,omitempty"`
	Capability string            `json:"capability,omitempty"`
	Status     string            `json:"status"`
	Provider   string            `json:"provider,omitempty"`
	Model      string            `json:"model,omitempty"`
	Stage      string            `json:"stage,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
	FinishedAt *time.Time        `json:"finishedAt,omitempty"`
	Assets     []string          `json:"assets,omitempty"`
	Error      string            `json:"error,omitempty"`
	Meta       map[string]string `json:"meta,omitempty"`
}

func summarizeTask(job jobs.Job) mcpTaskSummary {
	return mcpTaskSummary{
		ID: job.ID, Kind: job.Kind, Capability: job.Capability, Status: job.Status,
		Provider: job.Provider, Model: job.Model, Stage: job.Stage,
		CreatedAt: job.CreatedAt, FinishedAt: job.FinishedAt, Assets: job.Assets, Error: job.Error,
		Meta: job.Meta,
	}
}

func parseTaskSince(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t, nil
	}
	if strings.HasSuffix(strings.ToLower(raw), "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(raw), "d")); err == nil && n >= 0 {
			return time.Now().Add(-time.Duration(n) * 24 * time.Hour), nil
		}
	}
	if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
		return time.Now().Add(-d), nil
	}
	return time.Time{}, fmt.Errorf("invalid since %q (use RFC3339, YYYY-MM-DD, or a duration like 24h / 7d)", raw)
}

func handleTask(ctx context.Context, args map[string]any) (string, bool) {
	store := jobs.NewStore(config.Home())
	switch argString(args, "action") {
	case "add":
		return handleAssetAdd(ctx, args)
	case "list":
		kind := strings.ToLower(strings.TrimSpace(argString(args, "kind")))
		var list []jobs.Job
		if kind == "" || kind == "all" || kind == "generate" || kind == "index" {
			jobsList, err := store.List()
			if err != nil {
				return jsonPayload("vivat.mcp-task@1", map[string]any{"error": err.Error()}), true
			}
			for _, job := range jobsList {
				switch kind {
				case "generate":
					if job.Kind != "generate" {
						continue
					}
				case "index":
					if job.Kind != "index" {
						continue
					}
				}
				list = append(list, job)
			}
		}
		if kind == "" || kind == "all" || kind == "export" {
			list = append(list, exportjob.AsTasks()...)
		}
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].CreatedAt.Equal(list[j].CreatedAt) {
				return list[i].ID > list[j].ID
			}
			return list[i].CreatedAt.After(list[j].CreatedAt)
		})
		if metaFilter := argStringMap(args, "meta"); len(metaFilter) > 0 {
			filtered := list[:0]
			for _, job := range list {
				match := true
				for k, v := range metaFilter {
					if job.Meta[k] != v {
						match = false
						break
					}
				}
				if match {
					filtered = append(filtered, job)
				}
			}
			list = filtered
		}
		if sinceRaw := strings.TrimSpace(argString(args, "since")); sinceRaw != "" {
			since, serr := parseTaskSince(sinceRaw)
			if serr != nil {
				return jsonPayload("vivat.mcp-task@1", map[string]any{"error": serr.Error()}), true
			}
			filtered := list[:0]
			for _, job := range list {
				if !job.CreatedAt.Before(since) {
					filtered = append(filtered, job)
				}
			}
			list = filtered
		}
		total := len(list)
		limit := argInt(args, "limit")
		if limit <= 0 {
			limit = 20
		}
		if limit > 200 {
			limit = 200
		}
		offset := argInt(args, "offset")
		if offset < 0 {
			offset = 0
		}
		if offset > total {
			offset = total
		}
		end := offset + limit
		if end > total {
			end = total
		}
		page := list[offset:end]
		var tasks any
		if argBool(args, "full") {
			tasks = page
		} else {
			summaries := make([]mcpTaskSummary, 0, len(page))
			for _, job := range page {
				summaries = append(summaries, summarizeTask(job))
			}
			tasks = summaries
		}
		return jsonPayload("vivat.mcp-task@1", map[string]any{
			"count": len(page), "total": total, "offset": offset, "limit": limit,
			"hasMore": offset+len(page) < total, "full": argBool(args, "full"), "tasks": tasks,
		}), false
	case "show":
		id := argString(args, "id")
		if id == "" {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": "id is required for action show"}), true
		}
		job, err := store.Load(id)
		if err != nil {
			if rec, eerr := exportjob.Get(id); eerr == nil {
				return jsonPayload("vivat.mcp-task@1", map[string]any{"task": exportjob.TaskFromRecord(rec), "export": rec}), false
			}
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": err.Error()}), true
		}
		fields := map[string]any{"task": job}
		if job.Status == jobs.StatusInterrupted {
			fields["hint"] = "the process that owned this job exited; call vivat_task with action=resume to keep polling the upstream task"
		}
		return jsonPayload("vivat.mcp-task@1", fields), false
	case "resume":
		id := argString(args, "id")
		if id == "" {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": "id is required for action resume"}), true
		}
		if _, eerr := exportjob.Get(id); eerr == nil {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": "export tasks cannot be resumed; start a new export with vivat_timeline action=export or vivat_project action=export"}), true
		}
		cfg, cerr := surface.LoadCtx(ctx)
		if cerr != nil {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": cerr.Error()}), true
		}
		timeout := time.Duration(argFloat(args, "timeout_seconds", 0) * float64(time.Second))
		res, rerr := gen.Resume(ctx, cfg, id, gen.ResumeOptions{Timeout: timeout})
		if rerr != nil {
			payload := map[string]any{"error": rerr.Error()}
			if res != nil && res.Job != nil {
				payload["task"] = res.Job
			}
			return jsonPayload("vivat.mcp-task@1", payload), true
		}
		return jsonPayload("vivat.mcp-task@1", map[string]any{
			"ok": true, "status": string(res.Status), "task": res.Job, "assets": res.Assets,
		}), false
	case "wait":
		id := argString(args, "id")
		if id == "" {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": "id is required for action wait"}), true
		}
		timeoutSec := argFloat(args, "timeout_seconds", 1800)
		if timeoutSec <= 0 {
			timeoutSec = 1800
		}
		pollSec := argFloat(args, "poll_interval_seconds", 1)
		if pollSec <= 0 {
			pollSec = 1
		}
		deadline := time.Now().Add(time.Duration(timeoutSec * float64(time.Second)))
		tracker := newProgressTracker()
		for {
			job, lerr := store.Load(id)
			if lerr != nil {
				if rec, eerr := exportjob.Get(id); eerr == nil {
					job = exportjob.TaskFromRecord(rec)
					lerr = nil
				}
			}
			if lerr != nil {
				return jsonPayload("vivat.mcp-task@1", map[string]any{"ok": false, "error": lerr.Error()}), true
			}
			tracker.tick(ctx, string(job.Status), job.Progress, timeoutSec)
			switch job.Status {
			case jobs.StatusSucceeded:
				return jsonPayload("vivat.mcp-task@1", map[string]any{"ok": true, "status": job.Status, "task": job}), false
			case jobs.StatusFailed, jobs.StatusCanceled, jobs.StatusInterrupted:
				detail := job.Error
				if detail == "" {
					detail = job.Status
				}
				payload := map[string]any{"ok": false, "status": job.Status, "error": detail, "task": job}
				if job.Status == jobs.StatusInterrupted {
					payload["hint"] = "call vivat_task with action=resume to keep polling the upstream task"
				}
				return jsonPayload("vivat.mcp-task@1", payload), true
			}
			if !time.Now().Before(deadline) {
				return jsonPayload("vivat.mcp-task@1", map[string]any{
					"ok": false, "timedOut": true, "status": job.Status, "task": job,
					"error": fmt.Sprintf("timed out after %.0fs waiting for job %s (still %s; it was not cancelled)", timeoutSec, job.ID, job.Status),
				}), true
			}
			select {
			case <-ctx.Done():
				return jsonPayload("vivat.mcp-task@1", map[string]any{"ok": false, "error": ctx.Err().Error(), "task": job}), true
			case <-time.After(time.Duration(pollSec * float64(time.Second))):
			}
		}
	case "cancel":
		id := argString(args, "id")
		if id == "" {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": "id is required for action cancel"}), true
		}
		cfg, cerr := surface.LoadCtx(ctx)
		if cerr != nil {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": cerr.Error()}), true
		}
		job, xerr := gen.Cancel(ctx, cfg, id)
		if xerr != nil {
			if rec, eerr := exportjob.Cancel(id); eerr == nil {
				return jsonPayload("vivat.mcp-task@1", map[string]any{"ok": true, "task": exportjob.TaskFromRecord(rec)}), false
			}
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": xerr.Error()}), true
		}
		return jsonPayload("vivat.mcp-task@1", map[string]any{"ok": true, "task": job}), false
	case "prune":
		older := strings.TrimSpace(argString(args, "older_than"))
		if older == "" {
			older = "7d"
		}
		age, aerr := taskops.ParseAge(older)
		if aerr != nil {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": aerr.Error()}), true
		}
		dryRun := argBool(args, "dry_run")
		tasks, exports, perr := taskops.Prune(config.Home(), time.Now().Add(-age), dryRun)
		if perr != nil {
			return jsonPayload("vivat.mcp-task@1", map[string]any{"error": perr.Error()}), true
		}
		return jsonPayload("vivat.mcp-task@1", map[string]any{
			"ok": true, "olderThan": older, "dryRun": dryRun, "tasks": tasks, "exportJobs": exports,
		}), false
	default:
		return jsonPayload("vivat.mcp-task@1", map[string]any{"error": fmt.Sprintf("unknown action %q (list|show|wait|resume|cancel|prune)", argString(args, "action"))}), true
	}
}

func handleAsset(ctx context.Context, args map[string]any) (string, bool) {
	store := assets.NewStore(config.Home())
	switch argString(args, "action") {
	case "add":
		return handleAssetAdd(ctx, args)
	case "list":
		scope := argString(args, "scope")
		res, lerr := store.Search(assets.ListOptions{Scope: scope})
		if lerr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": lerr.Error()}), true
		}
		list := res.Assets
		if list == nil {
			list = []assets.Asset{}
		}
		payload := map[string]any{"count": len(list), "assets": list}
		if res.Scope != "" {
			payload["scope"] = res.Scope
		}
		return jsonPayload("vivat.mcp-asset@1", payload), false
	case "search", "find":
		q := strings.TrimSpace(argString(args, "query"))
		if q == "" {
			q = strings.TrimSpace(argString(args, "q"))
		}
		imageRef := strings.TrimSpace(argString(args, "image"))
		if q == "" && imageRef == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "query or image is required for action search"}), true
		}
		limit := argInt(args, "limit")
		if limit <= 0 {
			limit = 10
		}
		if limit > 50 {
			limit = 50
		}
		var kinds []string
		for _, k := range strings.Split(argString(args, "kind"), ",") {
			if k = strings.TrimSpace(k); k != "" {
				kinds = append(kinds, k)
			}
		}
		minScore := argFloat(args, "min_score", 0)
		if minScore < 0 || minScore > 1 {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "min_score must be between 0 and 1"}), true
		}
		hybrid := argBool(args, "hybrid")
		opts := vindex.SearchOptions{Limit: limit, Kinds: kinds, MinScore: float32(minScore), Hybrid: hybrid}
		var hits []vindex.Hit
		var serr error
		if imageRef != "" {
			hits, serr = vindex.SearchByImage(ctx, config.Home(), vindex.Embed, imageRef, opts)
		} else {
			hits, serr = vindex.Search(ctx, config.Home(), vindex.Embed, q, opts)
		}
		if serr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": serr.Error()}), true
		}
		payload := map[string]any{"ok": true, "action": "search", "query": q, "count": len(hits), "hits": hits}
		if imageRef != "" {
			payload["image"] = imageRef
		}
		if hybrid {
			payload["hybrid"] = true
		}
		if minScore > 0 {
			payload["minScore"] = minScore
		}
		return jsonPayload("vivat.mcp-asset@1", payload), false
	case "index":
		videoRefs := argStringList(args, "video_refs")
		opts := vindex.SyncOptions{Force: argBool(args, "force"), Videos: argBool(args, "videos") || len(videoRefs) > 0,
			VideoRefs: videoRefs, VideoSampling: argString(args, "video_sampling"), VideoFrames: argInt(args, "video_frames")}
		for _, k := range strings.Split(argString(args, "kinds"), ",") {
			if k = strings.TrimSpace(k); k != "" {
				opts.Kinds = append(opts.Kinds, k)
			}
		}
		stats, jobID, ierr := vindex.RunJob(ctx, config.Home(), vindex.Embed, opts)
		if ierr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": ierr.Error(), "jobId": jobID}), true
		}
		return jsonPayload("vivat.mcp-asset@1", map[string]any{
			"ok": true, "action": "index", "jobId": jobID, "model": stats.Model, "dim": stats.Dim,
			"records": stats.Records, "desired": stats.Desired, "added": stats.Added, "updated": stats.Updated,
			"removed": stats.Removed, "skipped": stats.Skipped, "embeddedTexts": stats.EmbeddedTexts, "embeddedImages": stats.EmbeddedImages,
		}), false
	case "show":
		id := argString(args, "id")
		if id == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "id is required for action show"}), true
		}
		asset, err := store.Get(id)
		if err != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": err.Error()}), true
		}
		payload := map[string]any{"asset": asset}
		if p := assetFilePath(asset.ID); p != "" {
			payload["path"] = p
		}
		return jsonPayload("vivat.mcp-asset@1", payload), false
	case "delete", "rm", "remove":
		id := strings.TrimPrefix(strings.TrimSpace(argString(args, "id")), "asset:")
		if id == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "id is required for action delete"}), true
		}
		if derr := store.Delete(id); derr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": derr.Error()}), true
		}
		payload := map[string]any{"ok": true, "action": "delete", "removed": id}
		if n, perr := vindex.PruneAsset(config.Home(), id); perr == nil {
			payload["indexRecordsRemoved"] = n
		} else {
			payload["indexError"] = perr.Error()
		}
		return jsonPayload("vivat.mcp-asset@1", payload), false
	case "url":
		id := strings.TrimPrefix(strings.TrimSpace(argString(args, "id")), "asset:")
		// Local paths (path / paths): materialize the bytes directly to a
		// fetchable URL without importing them into the library.
		rawPaths := append([]string{}, argStringSlice(args, "paths")...)
		if p := argString(args, "path"); p != "" {
			rawPaths = append([]string{p}, rawPaths...)
		}
		if id == "" && len(rawPaths) > 0 {
			if payload, ok := FirstRemotePathIn(ctx, "attachment", "", rawPaths); ok {
				return payload, true
			}
			cfg, cerr := config.Load()
			if cerr != nil {
				return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": cerr.Error()}), true
			}
			up, uerr := materialize.NewOSS(cfg)
			if uerr != nil {
				return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "asset url requires your own object storage (storage.oss); official temporary files only return vivat_file://<id> through the gateway: " + uerr.Error()}), true
			}
			urls := make([]map[string]any, 0, len(rawPaths))
			for _, raw := range rawPaths {
				path := strings.TrimSpace(raw)
				if path == "" {
					continue
				}
				data, rerr := os.ReadFile(path)
				if rerr != nil {
					return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": rerr.Error(), "path": path}), true
				}
				head := data
				if len(head) > 512 {
					head = head[:512]
				}
				mimeType := assets.GuessMime("", head, path)
				fetchURL, uploaded, perr := up.PublicFetchURLFrom(ctx, data, mimeType, path)
				if perr != nil {
					return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": perr.Error(), "path": path}), true
				}
				urls = append(urls, map[string]any{"path": path, "url": fetchURL, "uploaded": uploaded, "mime": mimeType})
			}
			payload := map[string]any{"ok": true, "action": "url", "urls": urls, "count": len(urls),
				"provider": up.Setting.Provider, "bucket": up.Setting.Bucket}
			if len(urls) == 1 {
				payload["url"] = urls[0]["url"]
			}
			return jsonPayload("vivat.mcp-asset@1", payload), false
		}
		if id == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "id (or path/paths) is required for action url"}), true
		}
		asset, err := store.Get(id)
		if err != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": err.Error()}), true
		}
		cfg, err := config.Load()
		if err != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": err.Error()}), true
		}
		up, uerr := materialize.NewOSS(cfg)
		if uerr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "asset url requires your own object storage (storage.oss); official temporary files only return vivat_file://<id> through the gateway: " + uerr.Error(), "asset": asset}), true
		}
		url, uploaded, err := up.PublicAssetURL(ctx, store, id)
		if err != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": err.Error(), "asset": asset}), true
		}
		ttl := up.ObjectTTL()
		ttlText := "never"
		if ttl > 0 {
			ttlText = ttl.String()
		}
		return jsonPayload("vivat.mcp-asset@1", map[string]any{
			"ok": true, "action": "url", "asset": asset, "url": url, "uploaded": uploaded,
			"objectTtl": ttlText, "provider": up.Setting.Provider, "bucket": up.Setting.Bucket, "pathPrefix": up.Setting.PathPrefix,
		}), false
	case "promote":
		id := strings.TrimPrefix(strings.TrimSpace(argString(args, "id")), "asset:")
		if id == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": "id is required for action promote"}), true
		}
		asset, perr := store.PromoteToLibrary(id)
		if perr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": perr.Error()}), true
		}
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": true, "action": "promote", "asset": asset, "ref": "asset:" + asset.ID}), false
	case "upload_hint":
		kind := strings.ToLower(strings.TrimSpace(argString(args, "scope")))
		if kind == "" {
			kind = "asset"
		}
		projectRef := strings.TrimSpace(argString(args, "project"))
		if kind == "project" && projectRef == "" {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "error": "upload_hint with scope=project needs project (name or id)"}), true
		}
		hint, ok := requestUploadHint(ctx, kind, projectRef, argString(args, "filename"))
		if !ok {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "error": "upload_hint is only available on the remote MCP endpoint (HTTP); the local stdio MCP runs on the same machine and reads local paths directly"}), true
		}
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": true, "action": "upload_hint", "upload": hint}), false
	default:
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"error": fmt.Sprintf("unknown action %q (add|list|search|index|show|delete|url|upload_hint|promote)", argString(args, "action"))}), true
	}
}

func handleModels(ctx context.Context, args map[string]any) (string, bool) {
	cfg, err := surface.LoadCtx(ctx)
	if err != nil {
		return jsonPayload("vivat.mcp-models@1", map[string]any{"error": err.Error()}), true
	}
	action := strings.ToLower(strings.TrimSpace(argString(args, "action")))
	switch action {
	case "install", "remove":
		target := strings.ToLower(strings.TrimSpace(argString(args, "target")))
		id := strings.TrimSpace(argString(args, "id"))
		home := config.Home()
		opErr := func(e error) (string, bool) {
			return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": false, "action": action, "target": target, "error": e.Error()}), true
		}
		if target == "" {
			return opErr(fmt.Errorf("target is required (asr | embed | cutout | ocr)"))
		}
		if action == "install" {
			switch target {
			case "asr":
				if id == "" {
					id = asr.DefaultModel
				}
				spec, ierr := asr.InstallModel(ctx, home, id, nil)
				if ierr != nil {
					return opErr(ierr)
				}
				return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": true, "action": "install", "target": target, "model": spec.ID, "installed": true}), false
			case "embed":
				if id == "" {
					id = embed.DefaultModel
				}
				spec, ierr := embed.InstallModel(ctx, home, id, nil)
				if ierr != nil {
					return opErr(ierr)
				}
				return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": true, "action": "install", "target": target, "model": spec.ID, "installed": true,
					"note": "the embedding model is installed; the index is never built automatically — call vivat_asset action=index (or the WebUI button) when you want semantic search"}), false
			case "cutout":
				if id == "" {
					id = "birefnet-lite"
				}
				spec, ierr := matting.InstallModel(ctx, home, id, nil)
				if ierr != nil {
					return opErr(ierr)
				}
				return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": true, "action": "install", "target": target, "model": spec.ID, "installed": true}), false
			case "ocr":
				if id == "" {
					id = ocr.DefaultModel
				}
				spec, ierr := ocr.InstallModel(ctx, home, id, nil)
				if ierr != nil {
					return opErr(ierr)
				}
				return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": true, "action": "install", "target": target, "model": spec.ID, "installed": true,
					"note": "OCR models are installed; OCR never adds assets or builds the index automatically — run vivat_ocr on a video/image when needed, then vivat_asset action=index (or the WebUI button) to index OCR cues"}), false
			default:
				return opErr(fmt.Errorf("unknown target %q (asr | embed | cutout | ocr)", target))
			}
		}
		// remove
		switch target {
		case "asr":
			if id == "" {
				id = asr.DefaultModel
			}
			if rerr := asr.RemoveModel(home, id); rerr != nil {
				return opErr(rerr)
			}
		case "embed":
			if id == "" {
				id = embed.DefaultModel
			}
			if rerr := embed.RemoveModel(home, id); rerr != nil {
				return opErr(rerr)
			}
		case "cutout":
			if id == "" {
				id = "birefnet-lite"
			}
			if rerr := matting.RemoveModel(home, id); rerr != nil {
				return opErr(rerr)
			}
		case "ocr":
			if id == "" {
				id = ocr.DefaultModel
			}
			if rerr := ocr.RemoveModel(home, id); rerr != nil {
				return opErr(rerr)
			}
		default:
			return opErr(fmt.Errorf("unknown target %q (asr | embed | cutout | ocr)", target))
		}
		return jsonPayload("vivat.mcp-models@1", map[string]any{"ok": true, "action": "remove", "target": target, "model": id}), false
	}
	bound := surface.ActiveCtx(ctx)
	allowPatterns := []string(nil)
	if bound != "" {
		if s, ok := cfg.Surfaces[bound]; ok {
			allowPatterns = s.Models.Allow
		}
	}
	home := config.Home()
	entries := modelview.Describe(cfg, modelview.Options{
		Allow: allowPatterns, Capability: argString(args, "capability"), Model: argString(args, "model"), Action: argString(args, "action"), Home: home,
	})
	localModels := map[string]any{}
	asrList := make([]map[string]any, 0)
	for _, m := range asr.Status(home) {
		asrList = append(asrList, map[string]any{"id": m.ID, "installed": m.Installed, "bytes": m.Size})
	}
	embedList := make([]map[string]any, 0)
	for _, m := range embed.Status(home) {
		embedList = append(embedList, map[string]any{"id": m.ID, "installed": m.Installed, "bytes": m.Size})
	}
	cutoutList := make([]map[string]any, 0)
	for _, m := range matting.Status(home) {
		cutoutList = append(cutoutList, map[string]any{"id": m.ID, "installed": m.Installed})
	}
	ocrList := make([]map[string]any, 0)
	for _, m := range ocr.Status(home) {
		ocrList = append(ocrList, map[string]any{"id": m.ID, "installed": m.Installed, "bytes": m.Size})
	}
	localModels["asr"] = asrList
	localModels["embed"] = embedList
	localModels["cutout"] = cutoutList
	localModels["ocr"] = ocrList
	payload := map[string]any{"count": len(entries), "models": entries, "localModels": localModels}
	if actionFilter := strings.TrimSpace(argString(args, "action")); actionFilter != "" && len(entries) == 0 {
		if bundled := gen.ActionProviders(actionFilter, protocol.Capability(strings.ToLower(strings.TrimSpace(argString(args, "capability"))))); len(bundled) > 0 {
			payload["bundledProviders"] = bundled
			payload["hint"] = "no configured model has this action; configure one with `vivat provider add <id> --protocol <provider-id> --key-env <VAR> --model <model>`"
		}
	}
	return jsonPayload("vivat.mcp-models@1", payload), false
}

func handleDoctor(_ context.Context, _ map[string]any) (string, bool) {
	checks := doctor.RunChecks()
	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}
	return jsonPayload("vivat.mcp-doctor@1", map[string]any{"ok": ok, "checks": checks}), false
}

func mcpProtocolExists(id string) bool {
	list, err := manifests.List()
	if err != nil {
		return false
	}
	type providerShape struct {
		ID string `json:"id"`
	}
	for _, m := range list {
		if m.ID == id {
			return true
		}
		if m.Error != "" {
			continue
		}
		var shape struct {
			Contributes struct {
				Providers []providerShape `json:"providers"`
			} `json:"contributes"`
		}
		if json.Unmarshal(m.Data, &shape) == nil {
			for _, p := range shape.Contributes.Providers {
				if p.ID == id {
					return true
				}
			}
		}
	}
	return false
}

type mcpProviderView struct {
	ID              string                  `json:"id"`
	Protocol        string                  `json:"protocol"`
	BaseURL         string                  `json:"baseUrl,omitempty"`
	Models          []string                `json:"models,omitempty"`
	Defaults        map[string]string       `json:"defaults,omitempty"`
	APIKey          string                  `json:"apiKey,omitempty"`
	RequestDefaults *config.RequestDefaults `json:"requestDefaults,omitempty"`
}

func redactedProviderView(cfg *config.Config, id string) mcpProviderView {
	p := cfg.Providers[id]
	key := ""
	if strings.TrimSpace(p.APIKey) != "" {
		key = "<redacted>"
	}
	return mcpProviderView{ID: id, Protocol: p.Protocol, BaseURL: p.BaseURL, Models: p.Models, Defaults: p.Defaults, APIKey: key, RequestDefaults: p.RequestDefaults}
}

func providerTestChecks(cfg *config.Config, id string) ([]doctor.Check, bool) {
	p, ok := cfg.Providers[id]
	if !ok {
		return []doctor.Check{{Name: "provider", Status: "fail", Detail: fmt.Sprintf("provider %q is not configured", id)}}, false
	}
	proto := strings.TrimSpace(p.Protocol)
	if proto == "" {
		proto = id
	}
	checks := make([]doctor.Check, 0, 3)
	adapter, err := gen.LoadAdapter(proto, "")
	if err != nil {
		checks = append(checks, doctor.Check{Name: "protocol", Status: "fail", Detail: err.Error()})
	} else {
		md := adapter.Metadata()
		checks = append(checks, doctor.Check{Name: "protocol", Status: "ok", Detail: md.ID})
		authType := strings.ToLower(strings.TrimSpace(md.Auth.Type))
		if authType == "" || authType == "none" {
			checks = append(checks, doctor.Check{Name: "credential", Status: "ok", Detail: "no credential required"})
		} else if strings.TrimSpace(p.APIKey) == "" {
			checks = append(checks, doctor.Check{Name: "credential", Status: "fail", Detail: "apiKey is missing (auth: " + md.Auth.Type + ")"})
		} else {
			checks = append(checks, doctor.Check{Name: "credential", Status: "ok", Detail: "apiKey present"})
		}
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" && adapter != nil {
		baseURL = manifests.DefaultBaseURL(proto)
	}
	if baseURL == "" {
		checks = append(checks, doctor.Check{Name: "baseUrl", Status: "fail", Detail: "no base URL configured"})
	} else {
		checks = append(checks, doctor.Check{Name: "baseUrl", Status: "ok", Detail: baseURL})
	}
	okAll := true
	for _, c := range checks {
		if c.Status == "fail" {
			okAll = false
		}
	}
	return checks, okAll
}

func handleConfig(ctx context.Context, args map[string]any) (string, bool) {
	cfg, err := config.Load()
	if err != nil {
		return jsonPayload("vivat.mcp-config@1", map[string]any{"error": err.Error()}), true
	}
	action := argString(args, "action")
	fail := func(msg string) (string, bool) {
		return jsonPayload("vivat.mcp-config@1", map[string]any{"error": msg}), true
	}
	switch action {
	case "config_show":
		return jsonPayload("vivat.mcp-config@1", map[string]any{"path": config.Path(), "config": cfg.Redacted()}), false
	case "provider_list":
		ids := make([]string, 0, len(cfg.Providers))
		for id := range cfg.Providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		views := make([]mcpProviderView, 0, len(ids))
		for _, id := range ids {
			views = append(views, redactedProviderView(cfg, id))
		}
		return jsonPayload("vivat.mcp-config@1", map[string]any{"count": len(views), "providers": views}), false
	case "provider_show":
		id := argString(args, "id")
		if id == "" {
			return fail("id is required")
		}
		if _, ok := cfg.Providers[id]; !ok {
			return fail(fmt.Sprintf("provider %q is not configured", id))
		}
		return jsonPayload("vivat.mcp-config@1", map[string]any{"provider": redactedProviderView(cfg, id)}), false
	case "provider_test":
		id := argString(args, "id")
		if id == "" {
			return fail("id is required")
		}
		checks, okAll := providerTestChecks(cfg, id)
		return jsonPayload("vivat.mcp-config@1", map[string]any{"id": id, "ok": okAll, "checks": checks}), !okAll
	case "provider_add":
		if !surface.ConfigWritesAllowedCtx(ctx, cfg) {
			return fail(configWritesDisabledMessage(ctx))
		}
		id, created, err := addProviderFromArgs(cfg, args)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-config@1", map[string]any{"id": id, "created": created, "provider": redactedProviderView(cfg, id)}), false
	case "provider_remove":
		if !surface.ConfigWritesAllowedCtx(ctx, cfg) {
			return fail(configWritesDisabledMessage(ctx))
		}
		id := argString(args, "id")
		if id == "" {
			return fail("id is required")
		}
		if _, ok := cfg.Providers[id]; !ok {
			return fail(fmt.Sprintf("provider %q is not configured", id))
		}
		delete(cfg.Providers, id)
		if err := config.Save(cfg); err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-config@1", map[string]any{"removed": id}), false
	default:
		return fail(fmt.Sprintf("unknown action %q", action))
	}
}

func configWritesDisabledMessage(ctx context.Context) string {
	if name := surface.ActiveCtx(ctx); name != "" {
		return fmt.Sprintf("config writes are disabled by surface %q (config writes need tools.allowConfig=true in ~/.vivat/config.json and the surface policy.allowConfig not false)", name)
	}
	return "config writes are disabled: set tools.allowConfig=true in ~/.vivat/config.json to let agents add/remove providers"
}

func addProviderFromArgs(cfg *config.Config, args map[string]any) (string, bool, error) {
	id := argString(args, "id")
	if id == "" {
		return "", false, errors.New("id is required")
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]config.Provider{}
	}
	existing, exists := cfg.Providers[id]
	proto := strings.TrimSpace(argString(args, "protocol"))
	if proto == "" {
		if exists && strings.TrimSpace(existing.Protocol) != "" {
			proto = existing.Protocol
		} else {
			proto = id
		}
	}
	if !mcpProtocolExists(proto) {
		return "", false, fmt.Errorf("protocol %q not found (see vivat protocol list)", proto)
	}
	key := argString(args, "key")
	if key == "" {
		if envName := argString(args, "key_env"); envName != "" {
			key = strings.TrimSpace(os.Getenv(envName))
			if key == "" {
				return "", false, fmt.Errorf("environment variable %s is not set", envName)
			}
		}
	}
	if !exists && key == "" {
		return "", false, errors.New("key_env (or key) is required for a new provider")
	}
	p := existing
	p.Protocol = proto
	if key != "" {
		p.APIKey = key
	}
	if base := argString(args, "base_url"); base != "" {
		p.BaseURL = base
	}
	if models := argStringSlice(args, "models"); len(models) > 0 {
		p.Models = dedupeList(models)
	}
	for _, m := range argStringSlice(args, "add_models") {
		m = strings.TrimSpace(m)
		if m != "" && !containsList(p.Models, m) {
			p.Models = append(p.Models, m)
		}
	}
	if removes := argStringSlice(args, "remove_models"); len(removes) > 0 {
		kept := make([]string, 0, len(p.Models))
		for _, m := range p.Models {
			if !containsList(removes, m) {
				kept = append(kept, m)
			}
		}
		p.Models = kept
	}
	p.DisabledModels = config.PruneDisabledModels(p.Models, p.DisabledModels)
	if headers := argStringMap(args, "headers"); len(headers) > 0 {
		if p.Headers == nil {
			p.Headers = map[string]string{}
		}
		for k, v := range headers {
			p.Headers[k] = v
		}
	}
	if defaults := argStringMap(args, "defaults"); len(defaults) > 0 {
		if p.Defaults == nil {
			p.Defaults = map[string]string{}
		}
		for k, v := range defaults {
			p.Defaults[k] = v
		}
	}
	cfg.Providers[id] = p
	if err := config.Save(cfg); err != nil {
		return "", false, err
	}
	return id, !exists, nil
}

func containsList(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func dedupeList(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func handleVoices(_ context.Context, args map[string]any) (string, bool) {
	families, err := voices.Filter(argString(args, "family"), argString(args, "search"))
	if err != nil {
		return jsonPayload("vivat.mcp-voices@1", map[string]any{"error": err.Error()}), true
	}
	return jsonPayload("vivat.mcp-voices@1", map[string]any{"families": families}), false
}

// handleAssetAdd imports one or more local files into the content-addressed
// asset library (same streamed import as `vivat asset add`).
func handleAssetAdd(ctx context.Context, args map[string]any) (string, bool) {
	paths := make([]string, 0, 4)
	if p := argString(args, "path"); p != "" {
		paths = append(paths, p)
	}
	if list := argStringSlice(args, "paths"); len(list) > 0 {
		paths = append(paths, list...)
	}
	if len(paths) == 0 {
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": "path or paths is required for action add"}), true
	}
	if payload, ok := FirstRemotePathIn(ctx, "asset", "", paths); ok {
		return payload, true
	}
	mimeOverride := argString(args, "mime")
	scopeKind := strings.ToLower(strings.TrimSpace(argString(args, "scope")))
	scope := assets.Scope{}
	switch scopeKind {
	case "", "asset", "library":
		scopeKind = "asset"
	case "attachment":
		scope = assets.Scope{Kind: assets.KindAttachment}
	default:
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": fmt.Sprintf("unknown scope %q (asset|attachment)", scopeKind)}), true
	}
	store := assets.NewStore(config.Home())
	imported := make([]assets.Asset, 0, len(paths))
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		abs := path
		if a, aerr := pathx.Abs(path); aerr == nil {
			abs = a
		}
		f, err := os.Open(abs)
		if err != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": err.Error()}), true
		}
		if info, serr := f.Stat(); serr == nil && info.IsDir() {
			_ = f.Close()
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": fmt.Sprintf("%s is a directory, not a file", abs)}), true
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		head = head[:n]
		mimeType := assets.GuessMime(mimeOverride, head, abs)
		asset, perr := store.PutReaderScoped(io.MultiReader(bytes.NewReader(head), f), mimeType, assets.Source{Kind: "file", Name: filepath.Base(abs)}, scope)
		_ = f.Close()
		if perr != nil {
			return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": perr.Error()}), true
		}
		imported = append(imported, asset)
	}
	if len(imported) == 0 {
		return jsonPayload("vivat.mcp-asset@1", map[string]any{"ok": false, "action": "add", "error": "no files were imported"}), true
	}
	payload := map[string]any{"ok": true, "action": "add", "count": len(imported), "assets": imported}
	if len(imported) == 1 {
		payload["asset"] = imported[0]
	}
	return jsonPayload("vivat.mcp-asset@1", payload), false
}
