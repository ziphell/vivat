package recording

import (
	"context"
	"errors"
	"fmt"

	"github.com/vivat-ai/vivat/internal/mediaref"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// LoudnessResult is the BS.1770 loudness measurement of a media source's soundtrack.
type LoudnessResult struct {
	Ref      string                   `json:"ref"`
	Duration float64                  `json:"duration"`
	HasAudio bool                     `json:"hasAudio"`
	Loudness *timeline.LoudnessReport `json:"loudness"`
}

// Loudness measures the sound of a source video/audio with WebAudio + BS.1770-4
// (ITU-R BS.1770-4 / EBU R128): gated programme loudness in LUFS, inter-sample
// true peak in dBTP, max momentary (400 ms) / short-term (3 s) loudness and the
// EBU Tech 3342 loudness range. No shell, no ffmpeg; the samples are the ones
// the Chromium audio decoder holds.
func Loudness(ctx context.Context, host *render.Host, ref string, opts timeline.LoudnessOptions) (*LoudnessResult, error) {
	local, err := mediaref.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if host == nil {
		return nil, errors.New("loudness analysis needs the system Chromium render host")
	}
	probe, err := ProbeMedia(ref)
	if err != nil {
		return nil, err
	}
	if probe.MediaType == "image" {
		return nil, fmt.Errorf("%s is an image; loudness analysis needs audio", local.Path)
	}
	if probe.Width > 0 && !probe.HasAudio {
		return nil, fmt.Errorf("%s has no audio track", local.Path)
	}
	levels, err := timeline.AudioLoudness(ctx, host, local.Path, opts)
	if err != nil {
		return nil, err
	}
	if !levels.OK {
		return nil, fmt.Errorf("audio loudness: %s", levels.Message)
	}
	if levels.Loudness == nil {
		return nil, errors.New("the audio decoder returned no loudness measurement")
	}
	return &LoudnessResult{Ref: local.Ref, Duration: levels.Duration, HasAudio: true, Loudness: levels.Loudness}, nil
}
