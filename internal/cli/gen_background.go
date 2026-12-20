package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

// runGenAndPrint executes a generation request and prints its result (shared by
// the foreground path and the --request-file helper path).
func runGenAndPrint(e *env, cfg *config.Config, req gen.Request, asJSON bool, srtOut string) int {
	result, err := gen.Run(context.Background(), cfg, req)
	if err != nil {
		if req.JobID != "" && (result == nil || result.Job == nil) {
			markJobFailed(req.JobID, err)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": err.Error(), "job": resultJob(result)})
		} else {
			fmt.Fprintln(e.err, "error:", err)
		}
		return ExitError
	}
	if req.DryRun {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen-plan@1", map[string]any{"plan": result.Plan})
			return ExitOK
		}
		fmt.Fprintf(e.out, "plan: %s %s\n", result.Plan.Method, result.Plan.URL)
		fmt.Fprintf(e.out, "provider=%s protocol=%s model=%s capability=%s\n",
			result.Plan.Provider, result.Plan.Protocol, result.Plan.Model, result.Plan.Capability)
		if len(result.Plan.MediaTransports) > 0 {
			parts := make([]string, 0, len(result.Plan.MediaTransports))
			for _, kind := range protocol.MediaKinds {
				if t, ok := result.Plan.MediaTransports[kind]; ok {
					parts = append(parts, kind+"="+t)
				}
			}
			fmt.Fprintf(e.out, "mediaTransports: %s\n", strings.Join(parts, " "))
		}
		for _, note := range result.Plan.Notes {
			fmt.Fprintf(e.out, "note: %s\n", note)
		}
		if body, err := json.MarshalIndent(result.Plan.Body, "  ", "  "); err == nil {
			fmt.Fprintf(e.out, "  body: %s\n", string(body))
		}
		return ExitOK
	}
	if srtOut != "" {
		var writeErr error
		if result.Transcription == nil {
			writeErr = fmt.Errorf("--srt: this result has no transcription")
		} else {
			cues := make([]subtitles.Cue, 0, len(result.Transcription.Segments))
			for _, seg := range result.Transcription.Segments {
				cues = append(cues, subtitles.Cue{StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text})
			}
			srt := subtitles.FormatSRT(cues)
			if srt == "" {
				writeErr = fmt.Errorf("--srt: the transcription has no timed segments to write")
			} else {
				writeErr = os.WriteFile(srtOut, []byte(srt), 0o644)
			}
		}
		if writeErr != nil {
			fmt.Fprintln(e.err, writeErr)
			return ExitError
		}
	}
	if asJSON {
		payload := map[string]any{
			"status": string(result.Status),
			"job":    result.Job,
			"assets": result.Assets,
		}
		if result.Text != "" {
			payload["text"] = result.Text
		}
		if result.Reasoning != "" {
			payload["reasoning"] = result.Reasoning
		}
		if result.Transcription != nil {
			payload["transcription"] = result.Transcription
		}
		if srtOut != "" {
			payload["srt"] = srtOut
		}
		if len(result.Usage) > 0 {
			payload["usage"] = result.Usage
		}
		_ = writeJSON(e.out, "vivat.cli-gen@1", payload)
		return ExitOK
	}
	if result.Text != "" {
		fmt.Fprintln(e.out, result.Text)
	}
	if result.Job != nil {
		fmt.Fprintf(e.out, "job %s: %s\n", result.Job.ID, result.Status)
	}
	for _, a := range result.Assets {
		fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes\n", a.ID, a.MediaType, a.Mime, a.Size)
	}
	if srtOut != "" {
		fmt.Fprintf(e.out, "srt: %s\n", srtOut)
	}
	if len(result.Assets) > 0 {
		fmt.Fprintf(e.out, "next: vivat asset get %s --out <file>\n", result.Assets[0].ID)
	}
	return ExitOK
}

// runGenFromRequestFile is the helper-process path: it reads the JSON spec
// written by genbg and runs the same generation the foreground command would.
func runGenFromRequestFile(e *env, capability protocol.Capability, requestPath, jobID string, asJSON bool, srtOutFlag string) int {
	raw, err := os.ReadFile(requestPath)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	var spec genbg.Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		fmt.Fprintf(e.err, "parse request file: %v\n", err)
		return ExitError
	}
	if spec.Capability != "" && spec.Capability != string(capability) {
		fmt.Fprintf(e.err, "request file capability %q does not match %q\n", spec.Capability, capability)
		return ExitUsage
	}
	imageRefs, err := gen.ResolveMediaRefs(spec.ImageRefs, "image")
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	videoRefs, err := gen.ResolveMediaRefs(spec.VideoRefs, "video")
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	audioRefs, err := gen.ResolveMediaRefs(spec.AudioRefs, "audio")
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	srtRefs, err := gen.ResolveMediaRefs(spec.SrtRefs, "subtitle")
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	cfg, err := config.Load()
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	providerID, modelID, err := gen.ResolveTarget(cfg, capability, spec.Provider, spec.Model)
	if err != nil {
		if jobID != "" {
			markJobFailed(jobID, err)
		}
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	pollInterval := time.Duration(spec.PollIntervalSecs * float64(time.Second))
	timeout := time.Duration(spec.TimeoutSeconds * float64(time.Second))
	srtOut := srtOutFlag
	if srtOut == "" {
		srtOut = spec.SrtOut
	}
	if srtOut != "" && !filepathIsAbs(srtOut) {
		// keep the caller's relative path semantics (helper cwd == caller cwd)
		_ = srtOut
	}
	return runGenAndPrint(e, cfg, gen.Request{
		Capability:       capability,
		ProviderID:       providerID,
		Model:            modelID,
		Prompt:           spec.Prompt,
		Instructions:     spec.Instructions,
		Images:           imageRefs,
		Videos:           videoRefs,
		Audios:           audioRefs,
		Subtitles:        srtRefs,
		AspectRatio:      spec.AspectRatio,
		Resolution:       spec.Resolution,
		Quality:          spec.Quality,
		Duration:         spec.Duration,
		ImageCount:       spec.Count,
		GenerateAudio:    spec.GenerateAudio,
		Watermark:        spec.Watermark,
		ProviderOptions:  spec.ProviderOptions,
		Extra:            spec.Extra,
		TranscriptFormat: spec.TranscriptFormat,
		PollInterval:     pollInterval,
		Timeout:          timeout,
		JobID:            jobID,
	}, asJSON, srtOut)
}

func filepathIsAbs(p string) bool {
	return strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':')
}

// startBackgroundGen reserves the job id, launches the detached helper and
// returns immediately with the running job record.
func startBackgroundGen(e *env, req gen.Request, spec genbg.Spec, asJSON bool) int {
	if req.DryRun {
		msg := "--dry-run cannot be combined with --background"
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	jobID := jobs.NewID()
	store := jobs.NewStore(config.Home())
	placeholder := jobs.Job{
		ID: jobID, Kind: "generate", Capability: string(req.Capability), Status: jobs.StatusRunning,
		Provider: req.ProviderID, Protocol: spec.Protocol, Model: req.Model,
		PromptChars: len([]rune(req.Prompt)), CreatedAt: time.Now().UTC(), Stage: "starting",
	}
	if err := store.Save(placeholder); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	logPath, pid, err := genbg.Launch(jobID, spec)
	if err != nil {
		markJobFailed(jobID, err)
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	placeholder.PID = pid
	placeholder.UpdatedAt = time.Now().UTC()
	_ = store.Save(placeholder)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-gen@1", map[string]any{
			"ok": true, "background": true, "status": jobs.StatusRunning,
			"job": placeholder, "log": logPath,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "job %s: running (background) — %s/%s\n", jobID, req.ProviderID, req.Model)
	fmt.Fprintf(e.out, "  log:  %s\n", logPath)
	fmt.Fprintf(e.out, "  show: vivat task show %s\n  wait: vivat task wait %s\n", jobID, jobID)
	return ExitOK
}

func markJobFailed(jobID string, cause error) {
	if strings.TrimSpace(jobID) == "" {
		return
	}
	store := jobs.NewStore(config.Home())
	job, err := store.Load(jobID)
	if err != nil {
		return
	}
	job.Status = jobs.StatusFailed
	job.Error = cause.Error()
	now := time.Now().UTC()
	job.FinishedAt = &now
	_ = store.Save(job)
}
