package understand

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// resolveTimelineInput recognises a timeline project argument: a directory holding
// index.tlml.html, or that source file itself. Ordinary media paths return ok=false.
func resolveTimelineInput(ref string) (source string, doc *timeline.Document, ok bool, err error) {
	raw := strings.TrimSpace(ref)
	if raw == "" {
		return "", nil, false, nil
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "asset:") || strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
		return "", nil, false, nil
	}
	path := raw
	if abs, aerr := pathx.Abs(path); aerr == nil {
		path = abs
	}
	st, serr := os.Stat(path)
	if serr != nil {
		return "", nil, false, nil
	}
	if st.IsDir() {
		candidate := filepath.Join(path, timeline.DefaultSourceFile)
		cst, cerr := os.Stat(candidate)
		if cerr != nil || cst.IsDir() {
			return "", nil, false, nil
		}
		source = candidate
	} else {
		if !strings.EqualFold(filepath.Base(path), timeline.DefaultSourceFile) {
			return "", nil, false, nil
		}
		source = path
	}
	loaded, _, lerr := timeline.Load(source)
	if lerr != nil {
		return "", nil, true, fmt.Errorf("could not read timeline %s: %w", source, lerr)
	}
	if verr := loaded.Validate(); verr != nil {
		return "", nil, true, fmt.Errorf("timeline %s is invalid: %w", source, verr)
	}
	hasContent := false
	for _, tr := range loaded.Tracks {
		if len(tr.Clips) > 0 || len(tr.Overlays) > 0 {
			hasContent = true
			break
		}
	}
	if !hasContent {
		return "", nil, true, fmt.Errorf("timeline %s is empty — add a clip before asking about it", source)
	}
	return source, loaded, true, nil
}

// timelineHasSound mirrors the browser player's audibility rules.
func timelineHasSound(doc *timeline.Document) bool {
	anySolo := false
	for i := range doc.Tracks {
		if doc.Tracks[i].Solo {
			anySolo = true
			break
		}
	}
	for i := range doc.Tracks {
		track := &doc.Tracks[i]
		if track.Muted || (anySolo && !track.Solo) {
			continue
		}
		if track.Kind == "audio" && track.Hidden {
			continue
		}
		for _, clip := range track.Clips {
			if clip.Muted {
				continue
			}
			if clip.Volume != nil && *clip.Volume <= 0 {
				continue
			}
			if timeline.IsStill(clip.Src) {
				continue
			}
			if track.Kind == "audio" || track.Kind == "video" {
				return true
			}
		}
		for _, overlay := range track.Overlays {
			if overlay.Kind != "media" || strings.TrimSpace(overlay.Src) == "" {
				continue
			}
			if overlay.Muted != nil && *overlay.Muted {
				continue
			}
			if overlay.Volume != nil && *overlay.Volume <= 0 {
				continue
			}
			if !timeline.IsStill(overlay.Src) {
				return true
			}
		}
	}
	return false
}

// exportTimelineAudio renders a timeline's sound as an MP3 asset (audio-only export) for
// understand's audio/transcript routes — no video is encoded.
func exportTimelineAudio(ctx context.Context, host *render.Host, source string, doc *timeline.Document, fromMs, toMs int64, store *assets.Store) (*recording.AudioResult, error) {
	total := doc.Duration()
	from := float64(fromMs) / 1000
	to := float64(toMs) / 1000
	if from < 0 {
		from = 0
	}
	if to <= 0 || to > total {
		to = total
	}
	if from >= to {
		return nil, fmt.Errorf("empty audio window: from %.3fs >= to %.3fs", from, to)
	}
	opts := timeline.ExportOptions{
		DocumentPath: source,
		Doc:          doc,
		Container:    "mp3",
		AudioOnly:    true,
		Timeout:      180 * time.Second,
	}
	if from > 0 || to < total-1e-6 {
		opts.Range = &timeline.ExportRange{From: from, To: to}
	}
	res, err := timeline.Export(ctx, host, opts)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(source)
	if n := strings.TrimSpace(doc.Name); n != "" {
		name = n
	}
	asset, err := store.PutBytes(res.Data, res.Mime, assets.Source{Kind: "understand", Name: name})
	if err != nil {
		return nil, err
	}
	blob, _ := store.BlobPath(asset.ID)
	if abs, aerr := pathx.Abs(blob); aerr == nil {
		blob = abs
	}
	return &recording.AudioResult{
		Asset: asset, Path: blob, Mime: res.Mime, Bytes: res.Bytes, Format: "mp3",
		From: from, To: to, Duration: to - from,
	}, nil
}
