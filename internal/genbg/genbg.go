// Package genbg launches a generation request as a detached background helper
// process. The helper is the vivat CLI itself (`gen <capability> --request-file
// <spec> --job-id <id> --json`), so the job record, stage/remote task tracking
// and resume machinery are exactly those of a foreground run.
package genbg

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/proc"
)

// Executable resolves the CLI binary used for the helper (tests may override).
var Executable = os.Executable

// InlineMode reports whether generation should run in-process instead of the
// detached helper. It is an escape hatch for embedded/test environments
// (VIVAT_GEN_INLINE=1); normal CLI and MCP usage is taskized by default.
func InlineMode() bool {
	return os.Getenv("VIVAT_GEN_INLINE") == "1"
}

// HelperEnv marks the detached helper process launched for a generation job
// (the job record carries helper=true so `vivat task cancel` may stop it).
const HelperEnv = "VIVAT_GEN_HELPER"

// Spec is the JSON request written for the helper process. References stay as
// the original strings (path / URL / asset:<id>) and are resolved by the helper.
type Spec struct {
	Capability string `json:"capability"`
	// Surface is the surface bound when the job was created; the helper
	// rebinds it (the requesting process is authoritative, not the helper env).
	Surface          string                    `json:"surface,omitempty"`
	Protocol         string                    `json:"protocol,omitempty"`
	Provider         string                    `json:"provider,omitempty"`
	Model            string                    `json:"model,omitempty"`
	Prompt           string                    `json:"prompt,omitempty"`
	Instructions     string                    `json:"instructions,omitempty"`
	ImageRefs        []string                  `json:"image_refs,omitempty"`
	VideoRefs        []string                  `json:"video_refs,omitempty"`
	AudioRefs        []string                  `json:"audio_refs,omitempty"`
	SrtRefs          []string                  `json:"srt_refs,omitempty"`
	AspectRatio      string                    `json:"aspect_ratio,omitempty"`
	Resolution       string                    `json:"resolution,omitempty"`
	Quality          string                    `json:"quality,omitempty"`
	Duration         int                       `json:"duration,omitempty"`
	Count            int                       `json:"count,omitempty"`
	GenerateAudio    *bool                     `json:"generate_audio,omitempty"`
	Watermark        bool                      `json:"watermark,omitempty"`
	Mode             string                    `json:"mode,omitempty"`
	Trace            bool                      `json:"trace,omitempty"`
	ProviderOptions  map[string]map[string]any `json:"provider_options,omitempty"`
	ImageParameters  map[string]any            `json:"image_parameters,omitempty"`
	Extra            map[string]any            `json:"extra,omitempty"`
	Meta             map[string]string         `json:"meta,omitempty"`
	IdempotencyKey   string                    `json:"idempotency_key,omitempty"`
	TranscriptFormat string                    `json:"transcript_format,omitempty"`
	SrtOut           string                    `json:"srt_out,omitempty"`
	TimeoutSeconds   float64                   `json:"timeout_seconds,omitempty"`
	PollIntervalSecs float64                   `json:"poll_interval_seconds,omitempty"`
	MaxCostMicros    int64                     `json:"max_cost_micros,omitempty"`
	MaxCostCurrency  string                    `json:"max_cost_currency,omitempty"`
}

// Dir is where helper specs and logs live ($VIVAT_HOME/tmp, TTL-cleaned).
func Dir() string {
	return filepath.Join(config.Home(), "tmp")
}

// WriteSpec stores the request JSON and returns its path.
func WriteSpec(jobID string, spec Spec) (string, error) {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(Dir(), "gen-"+jobID+".request.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// Launch starts the detached helper for jobID and returns its log path and pid.
func Launch(jobID string, spec Spec) (string, int, error) {
	specPath, err := WriteSpec(jobID, spec)
	if err != nil {
		return "", 0, err
	}
	exe, err := Executable()
	if err != nil {
		return "", 0, err
	}
	logPath := filepath.Join(Dir(), "gen-"+jobID+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return "", 0, err
	}
	cmd := exec.Command(exe, "gen", spec.Capability, "--request-file", specPath, "--job-id", jobID, "--json")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), HelperEnv+"=1")
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return "", 0, err
	}
	_ = logFile.Close()
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return logPath, pid, nil
}
