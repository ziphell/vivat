package ocr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/subtitles"
)

// Request is one end-to-end local OCR request (CLI / MCP / service).
type Request struct {
	Ref         string
	Model       string
	Mode        string
	FPS         float64
	MaxFrames   int
	MinScore    float64
	MinDuration float64
	MaxEdge     int
	From        float64
	To          float64
	OutPath     string
	Format      string // srt (default) | json | text
	Save        bool
	Timeout     time.Duration
}

// RunResult is the end-to-end OCR result: cues plus the draft/saved output and
// job record identifiers.
type RunResult struct {
	JobID           string          `json:"jobId"`
	Engine          string          `json:"engine"`
	Model           string          `json:"model"`
	Mode            string          `json:"mode"`
	Source          string          `json:"source,omitempty"`
	SourceAssetID   string          `json:"sourceAssetId,omitempty"`
	SourceName      string          `json:"sourceName,omitempty"`
	Cues            []subtitles.Cue `json:"cues"`
	Text            string          `json:"text"`
	SRT             string          `json:"srt,omitempty"`
	Duration        float64         `json:"duration,omitempty"`
	Frames          int             `json:"frames"`
	Timings         Timings         `json:"timings"`
	QueuedMs        int             `json:"queuedMs,omitempty"`
	Format          string          `json:"format"`
	SubtitlePath    string          `json:"subtitlePath,omitempty"`
	Scratch         bool            `json:"scratch,omitempty"`
	Saved           bool            `json:"saved,omitempty"`
	SubtitleAssetID string          `json:"subtitleAssetId,omitempty"`
	IndexNote       string          `json:"indexNote,omitempty"`
}

func normalizeFormat(format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = "srt"
	}
	switch f {
	case "srt", "json", "text":
		return f, nil
	}
	return "", fmt.Errorf("unsupported OCR output format %q (use srt|json|text)", format)
}

func sourceName(local mediaref.Local) string {
	if local.Asset != nil {
		if n := strings.TrimSpace(local.Asset.Source.Name); n != "" {
			return n
		}
		if p := strings.TrimSpace(local.Asset.Source.Prompt); p != "" {
			return p
		}
		if local.AssetID != "" {
			return local.AssetID
		}
	}
	base := filepath.Base(local.Path)
	if base != "" && base != "." && base != string(filepath.Separator) {
		return base
	}
	return "media"
}

func formatOutput(res *Result, srt string, format string) ([]byte, string, error) {
	switch format {
	case "text":
		return []byte(res.Text), ".txt", nil
	case "json":
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return nil, "", err
		}
		return append(data, '\n'), ".json", nil
	default:
		return []byte(srt), ".srt", nil
	}
}

// Run validates the request, records an OCR job, runs the local engine and
// writes a draft/--out subtitle file (and optionally saves an SRT asset).
func Run(ctx context.Context, req Request) (*RunResult, error) {
	opts := Options{
		Model: req.Model, Mode: req.Mode, FPS: req.FPS, MaxFrames: req.MaxFrames,
		MinScore: req.MinScore, MinDuration: req.MinDuration, MaxEdge: req.MaxEdge,
		From: req.From, To: req.To, Timeout: req.Timeout,
	}
	opts, modelID, err := NormalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	format, err := normalizeFormat(req.Format)
	if err != nil {
		return nil, err
	}
	local, err := mediaref.Resolve(req.Ref)
	if err != nil {
		return nil, err
	}
	home := config.Home()
	jobStore := jobs.NewStore(home)
	now := time.Now().UTC()
	job := jobs.Job{
		ID: jobs.NewID(), Kind: "generate", Capability: "ocr", Status: jobs.StatusRunning,
		Provider: "local", Protocol: "local-ocr", Model: modelID,
		CreatedAt: now, UpdatedAt: now, PID: os.Getpid(),
	}
	if local.AssetID != "" {
		job.InputAssets = []string{local.AssetID}
	}
	if err := jobStore.Save(job); err != nil {
		return nil, fmt.Errorf("save OCR job: %w", err)
	}
	fail := func(ferr error) (*RunResult, error) {
		fin := time.Now().UTC()
		job.Status = jobs.StatusFailed
		job.Error = ferr.Error()
		job.UpdatedAt = fin
		job.FinishedAt = &fin
		_ = jobStore.Save(job)
		return nil, ferr
	}

	var res *Result
	if DaemonRunner != nil {
		if dr, handled, derr := DaemonRunner(ctx, req.Ref, opts); handled {
			if derr != nil {
				return fail(derr)
			}
			res = dr
		}
	}
	if res == nil {
		host, nerr := render.New()
		if nerr != nil {
			return fail(fmt.Errorf("local OCR needs the system Chromium render host: %w", nerr))
		}
		inproc, rerr := RunLocal(ctx, host, req.Ref, opts)
		host.Close()
		if rerr != nil {
			return fail(rerr)
		}
		res = inproc
	}
	if res == nil {
		return fail(errors.New("local OCR returned no result"))
	}
	if res.Cues == nil {
		res.Cues = []subtitles.Cue{}
	}
	res.SourceAssetID = local.AssetID
	srt := subtitles.FormatSRT(res.Cues)
	content, ext, ferr := formatOutput(res, srt, format)
	if ferr != nil {
		return fail(ferr)
	}

	// Write the requested output, or a draft subtitle file under $VIVAT_HOME/tmp.
	subtitlePath := ""
	scratch := false
	if out := strings.TrimSpace(req.OutPath); out != "" {
		abs, aerr := filepath.Abs(out)
		if aerr != nil {
			abs = out
		}
		if derr := os.MkdirAll(filepath.Dir(abs), 0o755); derr != nil {
			return fail(derr)
		}
		if werr := os.WriteFile(abs, content, 0o644); werr != nil {
			return fail(werr)
		}
		subtitlePath = abs
	} else {
		dir, derr := config.NewScratchDir("ocr")
		if derr != nil {
			return fail(derr)
		}
		subtitlePath = filepath.Join(dir, "subtitles"+ext)
		if werr := os.WriteFile(subtitlePath, content, 0o644); werr != nil {
			return fail(werr)
		}
		scratch = true
	}

	// Explicit --save stores the subtitle SRT as a library asset; default is draft only.
	var savedAssetID string
	saved := false
	if req.Save && strings.TrimSpace(srt) != "" {
		store := assets.NewStore(home)
		name := sourceName(local)
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ".ocr.srt"
		src := assets.Source{Kind: "ocr", Name: name, Parent: local.AssetID, JobID: job.ID, Model: modelID}
		asset, aerr := store.PutBytes([]byte(srt), assets.MimeSRT, src)
		if aerr != nil {
			return fail(aerr)
		}
		savedAssetID = asset.ID
		saved = true
		job.Assets = append(job.Assets, asset.ID)
	}

	// Timed segments in the same shape as ASR transcription jobs so the asset
	// index can pick up OCR cues alongside ASR transcripts (engine=ocr).
	segments := make([]protocol.TranscriptionSegment, 0, len(res.Cues))
	for _, c := range res.Cues {
		segments = append(segments, protocol.TranscriptionSegment{StartMs: c.StartMs, EndMs: c.EndMs, Text: c.Text})
	}
	tr := &protocol.TranscriptionResult{Segments: segments}
	indexNote := ""
	if local.AssetID != "" {
		indexNote = "run `vivat embed index` (or the WebUI 更新嵌入索引 button) to index these OCR cues; ASR transcripts stay as separate engine=asr records"
	}
	resultPayload := map[string]any{
		"status":        jobs.StatusSucceeded,
		"model":         res.Model,
		"mode":          res.Mode,
		"cues":          res.Cues,
		"text":          res.Text,
		"transcription": tr,
		"frames":        res.Frames,
		"duration":      res.Duration,
		"timings":       res.Timings,
		"sourceAsset":   local.AssetID,
	}
	if raw, merr := json.Marshal(resultPayload); merr == nil {
		job.Result = raw
	}
	fin := time.Now().UTC()
	job.Status = jobs.StatusSucceeded
	job.UpdatedAt = fin
	job.FinishedAt = &fin
	if err := jobStore.Save(job); err != nil {
		return fail(fmt.Errorf("save OCR job result: %w", err))
	}

	return &RunResult{
		JobID: job.ID, Engine: res.Engine, Model: res.Model, Mode: res.Mode,
		Source: res.Source, SourceAssetID: local.AssetID, SourceName: sourceName(local),
		Cues: res.Cues, Text: res.Text, SRT: srt, Duration: res.Duration, Frames: res.Frames,
		Timings: res.Timings, QueuedMs: res.QueuedMs,
		Format: format, SubtitlePath: subtitlePath, Scratch: scratch,
		Saved: saved, SubtitleAssetID: savedAssetID, IndexNote: indexNote,
	}, nil
}
