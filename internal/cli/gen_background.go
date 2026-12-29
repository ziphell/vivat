package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/trace"
)

// runGenAndPrint executes a generation request in-process and prints its result.
func runGenAndPrint(e *env, cfg *config.Config, req gen.Request, asJSON bool, srtOut string, quiet bool) int {
	result, err := gen.Run(context.Background(), cfg, req)
	if err != nil {
		if req.JobID != "" && (result == nil || result.Job == nil) {
			markJobFailed(req.JobID, err)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": err.Error(), "job": resultJob(result), "baseCurrency": currentCurrency()})
		} else {
			fmt.Fprintln(e.err, "error:", err)
		}
		return ExitError
	}
	return printGenResult(e, result, asJSON, srtOut, quiet)
}

// printGenResult renders a generation result (dry-run plan, JSON or text).
func printGenResult(e *env, result *gen.Result, asJSON bool, srtOut string, quiet bool) int {
	if result.DryRun {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen-plan@1", map[string]any{"plan": result.Plan, "baseCurrency": currentCurrency()})
			return ExitOK
		}
		fmt.Fprintf(e.out, "plan: %s %s\n", result.Plan.Method, result.Plan.URL)
		fmt.Fprintf(e.out, "provider=%s protocol=%s model=%s capability=%s\n",
			result.Plan.Provider, result.Plan.Protocol, result.Plan.Model, result.Plan.Capability)
		if result.Plan.Quote != nil {
			fmt.Fprintf(e.out, "quote: %s\n", formatQuote(result.Plan.Quote))
		}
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
	paths := assetPathsFor(result.Assets)
	tracePath := ""
	if result.Job != nil {
		tracePath = traceFileFor(result.Job.ID)
	}
	if quiet {
		if result.Text != "" {
			fmt.Fprintln(e.out, result.Text)
		} else {
			for _, a := range result.Assets {
				fmt.Fprintln(e.out, a.ID)
			}
		}
		return ExitOK
	}
	if asJSON {
		payload := map[string]any{
			"status":       string(result.Status),
			"job":          result.Job,
			"assets":       result.Assets,
			"baseCurrency": currentCurrency(),
		}
		if len(paths) > 0 {
			payload["assetPaths"] = paths
		}
		if tracePath != "" {
			payload["trace"] = tracePath
		}
		if result.Replayed {
			payload["replayed"] = true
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
		if len(result.Outputs) > 0 {
			payload["outputs"] = result.Outputs
		}
		if len(result.Notes) > 0 {
			payload["notes"] = result.Notes
		}
		_ = writeJSON(e.out, "vivat.cli-gen@1", payload)
		return ExitOK
	}
	if result.Text != "" {
		fmt.Fprintln(e.out, result.Text)
	}
	if result.Job != nil {
		if result.Replayed {
			fmt.Fprintf(e.out, "job %s: %s (replayed)\n", result.Job.ID, result.Status)
		} else {
			fmt.Fprintf(e.out, "job %s: %s\n", result.Job.ID, result.Status)
		}
	}
	for i, a := range result.Assets {
		role := ""
		if i < len(result.Outputs) && result.Outputs[i].AssetID == a.ID {
			role = result.Outputs[i].Role
		}
		if p := paths[a.ID]; p != "" {
			if role != "" {
				fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes  %s  (%s)\n", a.ID, a.MediaType, a.Mime, a.Size, p, role)
			} else {
				fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes  %s\n", a.ID, a.MediaType, a.Mime, a.Size, p)
			}
		} else if role != "" {
			fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes  (%s)\n", a.ID, a.MediaType, a.Mime, a.Size, role)
		} else {
			fmt.Fprintf(e.out, "  %s  %-10s %s  %d bytes\n", a.ID, a.MediaType, a.Mime, a.Size)
		}
	}
	if srtOut != "" {
		fmt.Fprintf(e.out, "srt: %s\n", srtOut)
	}
	for _, n := range result.Notes {
		fmt.Fprintf(e.out, "note: %s\n", n)
	}
	if tracePath != "" {
		fmt.Fprintf(e.out, "trace: %s\n", tracePath)
	}
	if len(result.Assets) > 0 && len(paths) == 0 {
		fmt.Fprintf(e.out, "next: vivat asset get %s --out <file>\n", result.Assets[0].ID)
	}
	return ExitOK
}

// assetPathsFor maps stored asset ids to their local blob paths so callers do
// not need a separate `vivat asset get` step to find the generated file.
func assetPathsFor(list []assets.Asset) map[string]string {
	if len(list) == 0 {
		return nil
	}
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
	// The helper uses the surface recorded in the spec (not the inherited
	// environment): the requesting process is authoritative.
	surface.Reset()
	if spec.Surface != "" {
		if berr := surface.Bind(spec.Surface); berr != nil {
			if jobID != "" {
				markJobFailed(jobID, berr)
			}
			fmt.Fprintln(e.err, berr)
			return ExitError
		}
		defer surface.Reset()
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
	providerID, modelID, err := surface.ResolveTarget(cfg, capability, spec.Provider, spec.Model)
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
		Mode:             spec.Mode,
		Trace:            spec.Trace,
		ProviderOptions:  spec.ProviderOptions,
		ImageParameters:  spec.ImageParameters,
		Extra:            spec.Extra,
		Meta:             spec.Meta,
		IdempotencyKey:   spec.IdempotencyKey,
		TranscriptFormat: spec.TranscriptFormat,
		PollInterval:     pollInterval,
		Timeout:          timeout,
		MaxCostMicros:    spec.MaxCostMicros,
		MaxCostCurrency:  spec.MaxCostCurrency,
		JobID:            jobID,
	}, asJSON, srtOut, false)
}

func filepathIsAbs(p string) bool {
	return strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':')
}

// startGenTask reserves the job id, launches the detached helper and either
// returns immediately (background) or waits for the job to finish and prints
// its result. Running every generation as a detached helper means a caller
// timeout or disconnect cannot lose a paid synchronous upstream response: the
// helper keeps the HTTP request alive and stores the result on the job/assets.
func startGenTask(e *env, req gen.Request, spec genbg.Spec, asJSON bool, srtOut string, background bool, quiet bool) int {
	if req.DryRun {
		msg := "--dry-run cannot be combined with --background"
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	jobID := strings.TrimSpace(req.JobID)
	if jobID == "" {
		jobID = jobs.NewID()
	}
	store := jobs.NewStore(config.Home())
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		if v, ok := req.Extra["idempotencyKey"].(string); ok {
			key = strings.TrimSpace(v)
		}
	}
	placeholder := jobs.Job{
		ID: jobID, Kind: "generate", Capability: string(req.Capability), Status: jobs.StatusRunning,
		Provider: req.ProviderID, Protocol: spec.Protocol, Model: req.Model,
		PromptChars: len([]rune(req.Prompt)), CreatedAt: time.Now().UTC(), Stage: "starting",
		Helper: true, IdempotencyKey: key, Meta: req.Meta,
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
	// The helper may already have written its own job record (running with its
	// own PID, or even a terminal state) before this write-back. Stamp the PID
	// only on the untouched placeholder; the locked Update never clobbers a
	// newer record written by the helper or a concurrent cancel.
	if cur, lerr := store.Update(jobID, func(j *jobs.Job) error {
		if j.PID == 0 {
			j.PID = pid
		}
		return nil
	}); lerr == nil {
		placeholder = cur
	} else {
		placeholder.PID = pid
		placeholder.UpdatedAt = time.Now().UTC()
		_ = store.Save(placeholder)
	}
	if background {
		bgTrace := ""
		if trace.Enabled() {
			bgTrace = trace.Path(config.Home(), jobID)
		}
		if asJSON {
			payload := map[string]any{
				"ok": true, "background": true, "status": jobs.StatusRunning,
				"job": placeholder, "log": logPath, "baseCurrency": currentCurrency(),
			}
			if bgTrace != "" {
				payload["trace"] = bgTrace
			}
			_ = writeJSON(e.out, "vivat.cli-gen@1", payload)
			return ExitOK
		}
		if quiet {
			fmt.Fprintln(e.out, jobID)
			return ExitOK
		}
		fmt.Fprintf(e.out, "job %s: running (background) — %s/%s\n", jobID, req.ProviderID, req.Model)
		fmt.Fprintf(e.out, "  log:  %s\n", logPath)
		if bgTrace != "" {
			fmt.Fprintf(e.out, "  trace: %s\n", bgTrace)
		}
		fmt.Fprintf(e.out, "  show: vivat task show %s\n  wait: vivat task wait %s\n", jobID, jobID)
		return ExitOK
	}

	return waitGenJob(e, jobID, placeholder, asJSON, srtOut, req.Timeout, false, quiet)
}

// replayGenResult returns a job from the local idempotency ledger without
// creating a new job or calling the provider again.
func replayGenResult(e *env, req gen.Request, reservation *gen.IdempotencyReservation, asJSON bool, srtOut string, background bool, quiet bool) int {
	job := reservation.Job
	if job == nil {
		msg := "idempotency replay has no job record"
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": msg})
		} else {
			fmt.Fprintln(e.err, "error:", msg)
		}
		return ExitError
	}
	if background {
		status := job.Status
		if status == "" {
			status = jobs.StatusRunning
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-gen@1", map[string]any{
				"ok": true, "background": true, "replayed": true, "status": status, "job": job,
				"baseCurrency": currentCurrency(),
			})
			return ExitOK
		}
		if quiet {
			fmt.Fprintln(e.out, job.ID)
			return ExitOK
		}
		fmt.Fprintf(e.out, "job %s: %s (replayed — idempotency key %s)\n", job.ID, status, reservation.Key)
		fmt.Fprintf(e.out, "  show: vivat task show %s\n", job.ID)
		if status == jobs.StatusRunning {
			fmt.Fprintf(e.out, "  wait: vivat task wait %s\n", job.ID)
		}
		return ExitOK
	}
	if job.Status == jobs.StatusSucceeded {
		res, rerr := gen.ResultFromJob(*job)
		if rerr != nil {
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": rerr.Error(), "job": job})
			} else {
				fmt.Fprintln(e.err, rerr)
			}
			return ExitError
		}
		res.Replayed = true
		return printGenResult(e, res, asJSON, srtOut, quiet)
	}
	return waitGenJob(e, job.ID, *job, asJSON, srtOut, req.Timeout, true, quiet)
}

// traceFileFor returns the trace JSONL path when a non-empty trace exists.
func traceFileFor(jobID string) string {
	if strings.TrimSpace(jobID) == "" {
		return ""
	}
	p := trace.Path(config.Home(), jobID)
	if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 0 {
		return p
	}
	return ""
}

// waitGenJob polls a job record until it reaches a terminal state and prints
// the result. replayed marks results served from the idempotency ledger.
func waitGenJob(e *env, jobID string, placeholder jobs.Job, asJSON bool, srtOut string, timeout time.Duration, replayed bool, quiet bool) int {
	store := jobs.NewStore(config.Home())
	effectiveTimeout := timeout
	if effectiveTimeout <= 0 {
		effectiveTimeout = gen.DefaultTimeout
	}
	deadline := time.Now().Add(effectiveTimeout + 2*time.Minute)
	lastStage := ""
	for {
		job, lerr := store.Load(jobID)
		if lerr != nil {
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": lerr.Error(), "job": placeholder})
			} else {
				fmt.Fprintln(e.err, lerr)
			}
			return ExitError
		}
		if !asJSON && !quiet && job.Stage != "" && job.Stage != lastStage {
			lastStage = job.Stage
			fmt.Fprintf(e.err, "[%s] %s\n", job.ID, job.Stage)
		}
		switch job.Status {
		case jobs.StatusSucceeded:
			res, rerr := gen.ResultFromJob(job)
			if rerr != nil {
				if asJSON {
					_ = writeJSON(e.out, "vivat.cli-error@1", map[string]any{"error": rerr.Error(), "job": job})
				} else {
					fmt.Fprintln(e.err, rerr)
				}
				return ExitError
			}
			res.Replayed = replayed
			return printGenResult(e, res, asJSON, srtOut, quiet)
		case jobs.StatusFailed, jobs.StatusCanceled, jobs.StatusInterrupted:
			msg := job.Error
			if msg == "" {
				msg = job.Status
			}
			if job.Status == jobs.StatusInterrupted {
				msg += " (helper exited before finishing; `vivat task resume " + job.ID + "` continues polling when a remote task was recorded)"
			}
			if asJSON {
				payload := map[string]any{"error": msg, "job": job}
				if tp := traceFileFor(job.ID); tp != "" {
					payload["trace"] = tp
				}
				_ = writeJSON(e.out, "vivat.cli-error@1", payload)
			} else {
				fmt.Fprintln(e.err, "error:", msg)
				if tp := traceFileFor(job.ID); tp != "" {
					fmt.Fprintln(e.err, "trace:", tp)
				}
			}
			return ExitError
		}
		if !time.Now().Before(deadline) {
			msg := fmt.Sprintf("job %s is still %s after %s — it was not cancelled; the helper keeps running (`vivat task show %s`)", job.ID, job.Status, (effectiveTimeout + 2*time.Minute).String(), job.ID)
			if asJSON {
				payload := map[string]any{"ok": false, "timedOut": true, "status": job.Status, "job": job, "error": msg}
				if tp := traceFileFor(job.ID); tp != "" {
					payload["trace"] = tp
				}
				_ = writeJSON(e.out, "vivat.cli-gen@1", payload)
			} else {
				fmt.Fprintln(e.err, msg)
				if tp := traceFileFor(job.ID); tp != "" {
					fmt.Fprintln(e.err, "trace:", tp)
				}
			}
			return ExitTimeout
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func markJobFailed(jobID string, cause error) {
	if strings.TrimSpace(jobID) == "" {
		return
	}
	store := jobs.NewStore(config.Home())
	_, _ = store.Update(jobID, func(job *jobs.Job) error {
		if job.Status == jobs.StatusCanceled || job.Status == jobs.StatusSucceeded {
			return nil
		}
		job.Status = jobs.StatusFailed
		job.Error = cause.Error()
		now := time.Now().UTC()
		job.FinishedAt = &now
		return nil
	})
}
