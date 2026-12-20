// Package timelinegen joins the timeline document to generation: a TTS take
// that lands as an audio clip (and optional caption cues / SRT), and an ASR
// pass that lands as caption cues mapped through a clip's window and speed.
package timelinegen

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// Cue is a timed subtitle line in timeline seconds.
type Cue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// VoiceOptions are the knobs of a voice-over take.
type VoiceOptions struct {
	Text            string
	Provider        string
	Model           string
	Voice           string
	Language        string
	Instructions    string
	Speed           float64
	SpeedSet        bool
	At              float64
	AtSet           bool
	Track           string
	SubtitleTrack   string // caption track id, or "new"
	Subtitles       bool
	Replace         bool
	SrtPath         string
	ProviderOptions map[string]map[string]any
}

// VoiceResult describes what a voice take changed.
type VoiceResult struct {
	Path            string
	Revision        int
	Audio           assets.Asset
	Format          string
	Provider        string
	Model           string
	TrackID         string
	ClipID          string
	Start           float64
	Duration        float64
	End             float64
	Voice           string
	SubtitleTrackID string
	SrtPath         string
	Cues            []Cue
}

// Voice synthesizes the script with the audio-capable model, stores the audio
// as an asset, places it on an audio track and — when asked — adds the spoken
// timings as caption cues and/or writes an SRT file. One revision bump.
func Voice(ctx context.Context, cfg *config.Config, path string, opts VoiceOptions) (*VoiceResult, error) {
	spoken := strings.TrimSpace(opts.Text)
	if spoken == "" {
		return nil, fmt.Errorf("voice needs text to speak")
	}
	if opts.SpeedSet && (opts.Speed < 0.5 || opts.Speed > 2) {
		return nil, fmt.Errorf("--speed must be between 0.5 and 2.0")
	}
	if opts.AtSet && opts.At < 0 {
		return nil, fmt.Errorf("--at must be seconds on the timeline")
	}
	file, _, err := timeline.ResolveSource(path)
	if err != nil {
		return nil, err
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return nil, err
	}
	var existingAudio *timeline.Track
	if opts.Track != "" {
		for ti := range doc.Tracks {
			if doc.Tracks[ti].ID == opts.Track {
				if doc.Tracks[ti].Kind != "audio" {
					return nil, fmt.Errorf("%s is a %s track; a voice-over needs an audio track", opts.Track, doc.Tracks[ti].Kind)
				}
				existingAudio = &doc.Tracks[ti]
			}
		}
		if existingAudio == nil {
			return nil, fmt.Errorf("no track %s in this timeline", opts.Track)
		}
	} else {
		for ti := range doc.Tracks {
			if doc.Tracks[ti].Kind == "audio" {
				existingAudio = &doc.Tracks[ti]
				break
			}
		}
	}
	start := 0.0
	if opts.AtSet {
		start = opts.At
	} else if existingAudio != nil {
		for _, c := range existingAudio.Clips {
			if end := c.At + c.For; end > start {
				start = end
			}
		}
	}
	st := strings.TrimSpace(opts.SubtitleTrack)
	if st != "" && !opts.Subtitles {
		return nil, fmt.Errorf("--subtitle-track needs --subtitles")
	}
	newSubtitleTrack := st == "new"
	var namedCaption *timeline.Track
	if st != "" && !newSubtitleTrack {
		for ti := range doc.Tracks {
			if doc.Tracks[ti].ID == st {
				if doc.Tracks[ti].Kind != "caption" {
					return nil, fmt.Errorf("%s is a %s track; subtitles need a caption track", st, doc.Tracks[ti].Kind)
				}
				namedCaption = &doc.Tracks[ti]
			}
		}
		if namedCaption == nil {
			return nil, fmt.Errorf("no track %s in this timeline", st)
		}
	}
	clipID := freeClipID(doc)
	srtPath := opts.SrtPath
	if srtPath == "auto" {
		srtPath = filepath.Join(filepath.Dir(file), clipID+".srt")
	}
	if srtPath != "" && !strings.HasSuffix(strings.ToLower(srtPath), ".srt") {
		return nil, fmt.Errorf("--srt writes SubRip — name the file .srt")
	}
	providerID, modelID, err := gen.ResolveTarget(cfg, protocol.CapabilityAudio, opts.Provider, opts.Model)
	if err != nil {
		return nil, err
	}
	providerOptions := opts.ProviderOptions
	if providerOptions == nil {
		providerOptions = map[string]map[string]any{}
	}
	protocolID := ""
	if p, ok := cfg.Providers[providerID]; ok {
		protocolID = p.Protocol
	}
	if protocolID == "" {
		protocolID = providerID
	}
	extra := map[string]any{}
	if v := strings.TrimSpace(opts.Voice); v != "" {
		extra["audioVoice"] = v
		// Protocols that model the voice as a provider option (Seed Audio 1.5
		// reads providerOptions.<protocol>.voice) get it there as well.
		ns := providerOptions[protocolID]
		if ns == nil {
			ns = map[string]any{}
			providerOptions[protocolID] = ns
		}
		if _, has := ns["voice"]; !has {
			ns["voice"] = v
		}
	}
	if opts.SpeedSet && opts.Speed != 0 {
		extra["audioSpeed"] = opts.Speed
	}
	if ins := strings.TrimSpace(opts.Instructions); ins != "" {
		parts := make([]string, 0)
		for _, entry := range strings.Split(ins, ",") {
			if s := strings.TrimSpace(entry); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			extra["audioInstructions"] = strings.Join(parts, ", ")
		}
	}
	if lang := strings.TrimSpace(opts.Language); lang != "" && lang != "auto" {
		extra["audioLanguage"] = lang
	}
	result, err := gen.Run(ctx, cfg, gen.Request{
		Capability:      protocol.CapabilityAudio,
		ProviderID:      providerID,
		Model:           modelID,
		Prompt:          spoken,
		ProviderOptions: providerOptions,
		Extra:           extra,
	})
	if err != nil {
		return nil, err
	}
	var audioAsset *assets.Asset
	var srtAsset *assets.Asset
	for i := range result.Assets {
		a := &result.Assets[i]
		if audioAsset == nil && (a.MediaType == "audio" || strings.HasPrefix(a.Mime, "audio/")) {
			audioAsset = a
		}
		if srtAsset == nil && strings.Contains(strings.ToLower(a.Mime), "subrip") {
			srtAsset = a
		}
	}
	if audioAsset == nil {
		return nil, fmt.Errorf("the synthesis returned no audio")
	}
	store := assets.NewStore(config.Home())
	blob, err := store.BlobPath(audioAsset.ID)
	if err != nil {
		return nil, err
	}
	info := timeline.ProbeFile(blob)
	if info.Duration == nil || *info.Duration <= 0 {
		msg := info.Message
		if msg == "" {
			msg = "container headers carry no duration"
		}
		return nil, fmt.Errorf("the synthesis returned audio (%s) but its length could not be measured: %s; place it manually with add_clip", audioAsset.ID, msg)
	}
	duration := *info.Duration
	if duration < 0.05 {
		duration = 0.05
	}
	var cues []Cue
	srtData := ""
	if srtAsset != nil {
		if data, rerr := store.Read(srtAsset.ID); rerr == nil {
			srtData = string(data)
			if parsed, perr := subtitles.ParseSRT(srtData); perr == nil {
				for _, c := range parsed {
					if text := strings.TrimSpace(c.Text); text != "" {
						cues = append(cues, Cue{Start: float64(c.StartMs) / 1000, End: float64(c.EndMs) / 1000, Text: text})
					}
				}
			}
		}
	}
	if srtPath != "" {
		if strings.TrimSpace(srtData) == "" {
			return nil, fmt.Errorf("could not write %s: the provider returned no timing data", srtPath)
		}
		if werr := os.WriteFile(srtPath, []byte(srtData), 0o644); werr != nil {
			return nil, fmt.Errorf("could not write %s: %v", srtPath, werr)
		}
	}

	ops := make([]timeline.Op, 0, 4)
	audioTrackID := ""
	if existingAudio != nil {
		audioTrackID = existingAudio.ID
	} else {
		audioTrackID = freeTrackID(doc, "audio")
		ops = append(ops, timeline.Op{"op": "add_track", "kind": "audio", "id": audioTrackID})
	}
	ops = append(ops, timeline.Op{
		"op": "add_clip", "id": clipID, "trackId": audioTrackID,
		"src": "asset:" + audioAsset.ID, "at": start, "for": duration,
	})
	var subtitleTrackID string
	if opts.Subtitles && len(cues) > 0 {
		if namedCaption != nil {
			subtitleTrackID = namedCaption.ID
		} else if newSubtitleTrack {
			subtitleTrackID = freeTrackID(doc, "caption")
			ops = append(ops, timeline.Op{"op": "add_track", "kind": "caption", "id": subtitleTrackID})
		} else {
			for ti := range doc.Tracks {
				if doc.Tracks[ti].Kind == "caption" {
					subtitleTrackID = doc.Tracks[ti].ID
					break
				}
			}
		}
		if opts.Replace && captionOverlayCount(doc, subtitleTrackID) > 0 {
			clear := timeline.Op{"op": "clear_subtitles"}
			if subtitleTrackID != "" {
				clear["trackId"] = subtitleTrackID
			}
			ops = append(ops, clear)
		}
		subOp := timeline.Op{"op": "add_subtitles", "cues": cuesAsOpArray(cues)}
		if subtitleTrackID != "" {
			subOp["trackId"] = subtitleTrackID
		}
		ops = append(ops, subOp)
	}
	next, _, err := timeline.Apply(doc, ops)
	if err != nil {
		return nil, err
	}
	next = timeline.QuantizeDocument(next)
	if subtitleTrackID == "" && opts.Subtitles && len(cues) > 0 {
		subtitleTrackID = addedCaptionTrack(doc, next)
	}
	if err := writeTimeline(file, next); err != nil {
		return nil, err
	}
	format := audioAsset.Mime
	if format == "" {
		format = "audio/mpeg"
	}
	return &VoiceResult{
		Path: file, Revision: next.Revision, Audio: *audioAsset, Format: format,
		Provider: providerID, Model: modelID, TrackID: audioTrackID, ClipID: clipID,
		Start: start, Duration: duration, End: start + duration, Voice: strings.TrimSpace(opts.Voice),
		SubtitleTrackID: subtitleTrackID, SrtPath: srtPath, Cues: cues,
	}, nil
}

// SubtitlesAutoOptions are the knobs of an automatic subtitle pass.
type SubtitlesAutoOptions struct {
	Src      string
	HasSrc   bool
	Clip     string
	Provider string
	Model    string
	Language string
	Preset   string
	Track    string
	Replace  bool
}

// SubtitlesAutoResult describes what the pass wrote.
type SubtitlesAutoResult struct {
	Path     string
	Revision int
	Source   string
	Provider string
	Model    string
	Cues     []Cue
	TrackID  string
	ClipID   string
}

// SubtitlesAuto transcribes a media file (or the source of a clip) with the
// configured transcription model and lays the cues on a caption track. With a
// clip, source seconds are mapped through the clip's in-point, window and speed.
func SubtitlesAuto(ctx context.Context, cfg *config.Config, path string, opts SubtitlesAutoOptions) (*SubtitlesAutoResult, error) {
	file, dir, err := timeline.ResolveSource(path)
	if err != nil {
		return nil, err
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return nil, err
	}
	var target *timeline.Clip
	if opts.Clip != "" {
		for ti := range doc.Tracks {
			for ci := range doc.Tracks[ti].Clips {
				if doc.Tracks[ti].Clips[ci].ID == opts.Clip {
					c := doc.Tracks[ti].Clips[ci]
					target = &c
				}
			}
		}
		if target == nil {
			return nil, fmt.Errorf("no clip %s in this timeline", opts.Clip)
		}
	}
	var source string
	if target != nil {
		source = timeline.ResolveSrc(dir, target.Src)
	}
	if opts.HasSrc && strings.TrimSpace(opts.Src) != "" {
		abs, aerr := filepath.Abs(opts.Src)
		if aerr != nil {
			return nil, aerr
		}
		source = abs
	}
	if source == "" {
		return nil, fmt.Errorf("subtitles --auto needs --src <media>, or --clip <id> to use that clip's file")
	}
	if st, serr := os.Stat(source); serr != nil {
		return nil, fmt.Errorf("cannot read %s: %v", source, serr)
	} else if st.IsDir() {
		return nil, fmt.Errorf("%s is a directory; give a media file", source)
	}
	providerID, modelID, err := gen.ResolveTarget(cfg, protocol.CapabilityTranscription, opts.Provider, opts.Model)
	if err != nil {
		return nil, err
	}
	refs, err := gen.ResolveMediaRefs([]string{source}, "audio")
	if err != nil {
		return nil, err
	}
	extra := map[string]any{}
	if lang := strings.TrimSpace(opts.Language); lang != "" && lang != "auto" {
		extra["language"] = lang
	}
	result, err := gen.Run(ctx, cfg, gen.Request{
		Capability: protocol.CapabilityTranscription,
		ProviderID: providerID,
		Model:      modelID,
		Audios:     refs,
		Extra:      extra,
	})
	if err != nil {
		return nil, err
	}
	if result.Transcription == nil || len(result.Transcription.Segments) == 0 {
		return nil, fmt.Errorf("no speech was detected in that recording")
	}
	speed := 1.0
	if target != nil {
		speed = timeline.ClipSpeed(target)
		if speed < 0.1 {
			speed = 0.1
		}
	}
	cues := make([]Cue, 0, len(result.Transcription.Segments))
	for _, seg := range result.Transcription.Segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		from := float64(seg.StartMs) / 1000
		to := float64(seg.EndMs) / 1000
		if target != nil {
			if from < target.In {
				from = target.In
			}
			if limit := target.In + target.For*speed; to > limit {
				to = limit
			}
			if to-from <= 0.01 {
				continue
			}
			from = target.At + (from-target.In)/speed
			to = target.At + (to-target.In)/speed
		}
		cues = append(cues, Cue{Start: from, End: to, Text: text})
	}
	if len(cues) == 0 {
		if target != nil {
			return nil, fmt.Errorf("speech was found, but none of it falls inside that clip's window")
		}
		return nil, fmt.Errorf("no speech was detected in that recording")
	}
	if opts.Preset != "" {
		valid := false
		for _, name := range timeline.OverlayPresetNames() {
			if name == opts.Preset {
				valid = true
			}
		}
		if !valid {
			return nil, fmt.Errorf("unknown subtitle preset %q (choose: %s)", opts.Preset, strings.Join(timeline.OverlayPresetNames(), ", "))
		}
	}
	subtitleTrack := ""
	if opts.Track != "" {
		found := false
		for _, t := range doc.Tracks {
			if t.ID == opts.Track {
				if t.Kind != "caption" {
					return nil, fmt.Errorf("%s is a %s track; subtitles live on caption tracks", opts.Track, t.Kind)
				}
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("no track %s in this timeline", opts.Track)
		}
		subtitleTrack = opts.Track
	} else {
		for _, t := range doc.Tracks {
			if t.Kind == "caption" {
				subtitleTrack = t.ID
				break
			}
		}
	}
	ops := make([]timeline.Op, 0, 2)
	if opts.Replace && captionOverlayCount(doc, subtitleTrack) > 0 {
		clear := timeline.Op{"op": "clear_subtitles"}
		if subtitleTrack != "" {
			clear["trackId"] = subtitleTrack
		}
		ops = append(ops, clear)
	}
	opCues := make([]any, 0, len(cues))
	for _, c := range cues {
		opCues = append(opCues, map[string]any{"start": c.Start, "end": c.End, "text": c.Text})
	}
	subOp := timeline.Op{"op": "add_subtitles", "cues": opCues}
	if subtitleTrack != "" {
		subOp["trackId"] = subtitleTrack
	}
	if opts.Preset != "" {
		subOp["preset"] = opts.Preset
	}
	ops = append(ops, subOp)
	next, _, err := timeline.Apply(doc, ops)
	if err != nil {
		return nil, err
	}
	next = timeline.QuantizeDocument(next)
	if subtitleTrack == "" {
		subtitleTrack = addedCaptionTrack(doc, next)
	}
	if err := writeTimeline(file, next); err != nil {
		return nil, err
	}
	out := &SubtitlesAutoResult{
		Path: file, Revision: next.Revision, Source: source,
		Provider: providerID, Model: modelID, Cues: cues, TrackID: subtitleTrack,
	}
	if target != nil {
		out.ClipID = target.ID
	}
	return out, nil
}

func writeTimeline(file string, doc *timeline.Document) error {
	perm := os.FileMode(0o644)
	if st, err := os.Stat(file); err == nil {
		perm = st.Mode().Perm()
	}
	return os.WriteFile(file, []byte(timeline.PrintTLML(doc)), perm)
}

func freeTrackID(doc *timeline.Document, kind string) string {
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		used[t.ID] = true
	}
	n := 0
	for _, t := range doc.Tracks {
		if t.Kind == kind {
			n++
		}
	}
	for {
		n++
		id := fmt.Sprintf("%s-%d", kind, n)
		if !used[id] {
			return id
		}
	}
}

func freeClipID(doc *timeline.Document) string {
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		for _, c := range t.Clips {
			used[c.ID] = true
		}
	}
	for n := 1; ; n++ {
		id := fmt.Sprintf("voice-%d", n)
		if !used[id] {
			return id
		}
	}
}

func cuesAsOpArray(cues []Cue) []any {
	out := make([]any, 0, len(cues))
	for _, c := range cues {
		out = append(out, map[string]any{"start": c.Start, "end": c.End, "text": c.Text})
	}
	return out
}

func captionOverlayCount(doc *timeline.Document, trackID string) int {
	count := 0
	for _, t := range doc.Tracks {
		if t.Kind != "caption" || (trackID != "" && t.ID != trackID) {
			continue
		}
		for _, o := range t.Overlays {
			if o.Kind == "" || o.Kind == "caption" {
				count++
			}
		}
	}
	return count
}

func addedCaptionTrack(before, after *timeline.Document) string {
	had := map[string]bool{}
	for _, t := range before.Tracks {
		had[t.ID] = true
	}
	for _, t := range after.Tracks {
		if t.Kind == "caption" && !had[t.ID] {
			return t.ID
		}
	}
	return ""
}
