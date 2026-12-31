package gen

import (
	"encoding/json"
	"fmt"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// ResultFromJob reconstructs a Result from a terminal job record (including
// its stored result payload and asset metadata). It is used by wrappers that
// wait for a detached helper job instead of running the request in-process.
func ResultFromJob(job jobs.Job) (*Result, error) {
	out := &Result{Job: &job, Status: protocol.Status(job.Status)}
	if len(job.Result) > 0 {
		var stored struct {
			Status        protocol.Status               `json:"status"`
			Text          string                        `json:"text"`
			Reasoning     string                        `json:"reasoning"`
			Transcription *protocol.TranscriptionResult `json:"transcription"`
			Usage         map[string]any                `json:"usage"`
			Metadata      map[string]any                `json:"metadata"`
			Notes         []string                      `json:"notes"`
			Outputs       []Output                      `json:"outputs"`
			Files         []string                      `json:"files"`
		}
		if err := json.Unmarshal(job.Result, &stored); err != nil {
			return nil, fmt.Errorf("decode job result: %w", err)
		}
		if stored.Status != "" {
			out.Status = stored.Status
		}
		out.Text = stored.Text
		out.Reasoning = stored.Reasoning
		out.Transcription = stored.Transcription
		out.Usage = stored.Usage
		out.Metadata = stored.Metadata
		out.Notes = stored.Notes
		out.Outputs = stored.Outputs
		out.Files = stored.Files
	}
	if len(out.Usage) == 0 {
		out.Usage = job.Usage
	}
	if len(job.Assets) > 0 {
		store := assets.NewStore(config.Home())
		for _, id := range job.Assets {
			asset, err := store.Get(id)
			if err != nil {
				continue
			}
			out.Assets = append(out.Assets, asset)
		}
		if len(out.Outputs) == 0 {
			out.Outputs = BuildOutputs(out.Assets)
		}
	}
	return out, nil
}
