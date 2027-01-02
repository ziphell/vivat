package gen

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// protocolSupportsDuration reports whether the protocol's manifest declares a
// duration input. Music generation models (e.g. minimax-music / music-3.0)
// have no duration field upstream: their output length is model-decided.
func protocolSupportsDuration(md protocol.Metadata) bool {
	for _, p := range md.Parameters {
		if strings.Contains(strings.ToLower(p.Name), "duration") || strings.Contains(strings.ToLower(p.Mapping), "duration") {
			return true
		}
	}
	return false
}

// trimAudioBytes shortens decoded audio to at most seconds when the source is
// longer. It renders a one-clip audio timeline to MP3 through the local
// Chromium renderer (the same pipeline timeline export uses). The original
// data is returned unchanged when no trim is needed.
func trimAudioBytes(ctx context.Context, data []byte, mimeType string, seconds int) (out []byte, outMime string, original float64, trimmed bool, err error) {
	dir, derr := os.MkdirTemp("", "vivat-audio-trim-")
	if derr != nil {
		return data, mimeType, 0, false, derr
	}
	defer os.RemoveAll(dir)
	ext := assets.ExtForMime(mimeType)
	if ext == "" {
		ext = ".bin"
	}
	src := filepath.Join(dir, "source"+ext)
	if werr := os.WriteFile(src, data, 0o600); werr != nil {
		return data, mimeType, 0, false, werr
	}
	abs, aerr := filepath.Abs(src)
	if aerr == nil {
		src = abs
	}
	probe := timeline.ProbeFile(src)
	if probe.Duration == nil || *probe.Duration <= 0 {
		return data, mimeType, 0, false, nil
	}
	original = *probe.Duration
	if original <= float64(seconds)+0.05 {
		return data, mimeType, original, false, nil
	}
	doc := &timeline.Document{
		Width: 640, Height: 360, FPS: 30, Revision: 1,
		Tracks: []timeline.Track{{
			ID: "audio", Kind: "audio",
			Clips: []timeline.Clip{{ID: "audio-1", Src: src, At: 0, For: float64(seconds)}},
		}},
	}
	expOpts := timeline.ExportOptions{Doc: doc, Container: "mp3", AudioOnly: true, Timeout: 2 * time.Minute}
	var res *timeline.ExportResult
	var xerr error
	if DaemonExport != nil {
		if r, handled, derr := DaemonExport(ctx, expOpts); handled {
			res, xerr = r, derr
		}
	}
	if res == nil && xerr == nil {
		host, herr := render.New()
		if herr != nil {
			return data, mimeType, original, false, herr
		}
		defer host.Close()
		runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		res, xerr = timeline.Export(runCtx, host, expOpts)
	}
	if xerr != nil {
		return data, mimeType, original, false, xerr
	}
	if len(res.Data) == 0 {
		return data, mimeType, original, false, os.ErrInvalid
	}
	return res.Data, "audio/mpeg", original, true, nil
}
