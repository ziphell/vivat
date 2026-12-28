package story

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// ToTimelineOptions controls the story → TLML projection.
type ToTimelineOptions struct {
	Width              int
	Height             int
	FPS                float64
	DefaultShotSeconds float64 // shot without durationSec (default 2)
	Force              bool    // overwrite an existing index.tlml.html
	// BaseDir is the story file's directory, used to resolve relative shot.ref paths.
	BaseDir string
	// Refs controls shot.ref handling: "auto" (default) projects a shot whose
	// ref resolves to an existing image/video asset or file as a real TLML clip;
	// "off" projects every shot as a text card.
	Refs string
}

// ToTimelineResult summarizes one projection run.
type ToTimelineResult struct {
	Path     string  `json:"path"`
	Name     string  `json:"name,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	FPS      float64 `json:"fps"`
	Duration float64 `json:"duration"`
	Revision int     `json:"revision"`
	Scenes   int     `json:"scenes"`
	Beats    int     `json:"beats"`
	Shots    int     `json:"shots"`
	Cards    int     `json:"cards"`
	Clips    int     `json:"clips"`
	// FromLedger / FromRef count shot clips resolved from the sibling
	// shots.xml selection (ledger) or the script's shot.ref; RefSource maps
	// each resolved shot block id to "ledger" | "ref".
	FromLedger int               `json:"fromLedger,omitempty"`
	FromRef    int               `json:"fromRef,omitempty"`
	RefSource  map[string]string `json:"refSource,omitempty"`
	Captions   int               `json:"captions"`
	Markers    int               `json:"markers"`
}

const (
	storyCardsTrackID = "story-cards"
	storySubsTrackID  = "story-subs"
)

func roundSec(v float64) float64 { return math.Round(v*100) / 100 }

func runeCountNoSpace(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		n++
	}
	return n
}

func dialogueSeconds(text string) float64 {
	d := float64(runeCountNoSpace(text)) / 5.0
	if d < 1.2 {
		d = 1.2
	}
	return roundSec(d)
}

func cardSeconds(text string) float64 {
	d := float64(runeCountNoSpace(text)) / 8.0
	if d < 1.5 {
		d = 1.5
	}
	return roundSec(d)
}

func shotCardText(beat *Beat, blk *Block) string {
	parts := []string{blk.ID}
	if blk.Shot != nil {
		if f := strings.TrimSpace(blk.Shot.Framing); f != "" {
			parts = append(parts, f)
		}
		if m := strings.TrimSpace(blk.Shot.Movement); m != "" {
			parts = append(parts, m)
		}
	}
	head := strings.Join(parts, " · ")
	body := strings.TrimSpace(blk.Text)
	if body == "" {
		body = strings.TrimSpace(beat.Summary)
	}
	if body == "" {
		return head
	}
	return head + "\n" + body
}

func dialogueCaptionText(blk *Block) string {
	text := strings.TrimSpace(blk.Text)
	if who := strings.TrimSpace(blk.Character); who != "" {
		if p := strings.TrimSpace(blk.Parenthetical); p != "" {
			who += "（" + strings.TrimLeft(strings.TrimRight(p, ")"), "(") + "）"
		}
		return who + "：" + text
	}
	return text
}

// resolveShotRef resolves a shot's ref (asset:<id> | asset_<id> | file path) to
// a TLML clip source. ok is false when the ref is empty, the asset/file is
// missing, or the media type is not image/video — the caller then falls back to
// a text card. Relative paths resolve against baseDir (the story file's dir).
func resolveShotRef(ref, baseDir string) (src string, isVideo bool, ok bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false, false
	}
	if strings.HasPrefix(ref, "asset:") || strings.HasPrefix(ref, "asset_") {
		id := strings.TrimPrefix(ref, "asset:")
		if strings.HasPrefix(ref, "asset_") {
			id = ref
		}
		a, err := assets.NewStore(config.Home()).Get(id)
		if err != nil {
			return "", false, false
		}
		switch a.MediaType {
		case "image":
			return "asset:" + id, false, true
		case "video":
			return "asset:" + id, true, true
		}
		return "", false, false
	}
	p := pathx.Normalize(ref)
	if !filepath.IsAbs(p) && strings.TrimSpace(baseDir) != "" {
		p = filepath.Join(baseDir, p)
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return "", false, false
	}
	kind := shotRefKind(p)
	if kind == "" {
		return "", false, false
	}
	if abs, aerr := filepath.Abs(p); aerr == nil {
		p = abs
	}
	return p, kind == "video", true
}

func shotRefKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".avi":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".avif", ".tif", ".tiff", ".svg":
		return "image"
	}
	return ""
}

// ProjectToTimeline projects a script-source document into a TLML timeline
// directory (index.tlml.html + timeline-runtime.js): every scene and beat
// becomes a marker, every shot becomes a text card with its duration estimate
// (shot.durationSec, default DefaultShotSeconds), dialogue lines become caption
// cues timed by reading length, and — for beats without shots — action/prose
// (or the beat summary) becomes a proxy card. Cards stay on one text track and
// captions on one caption track, sequentially, so nothing overlaps.
func ProjectToTimeline(doc *Document, outDir string, opts ToTimelineOptions) (*ToTimelineResult, error) {
	if doc == nil {
		return nil, fmt.Errorf("nil document")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	// The sibling shots.xml (when present) supplies the selected take for a
	// shot block — preferred over shot.ref — and may override its duration.
	var ledger *Shots
	if strings.TrimSpace(opts.Refs) != "off" && strings.TrimSpace(opts.BaseDir) != "" {
		shotsPath := filepath.Join(opts.BaseDir, DefaultShotsFile)
		if _, serr := os.Stat(shotsPath); serr == nil {
			loaded, lerr := LoadShotsFile(shotsPath)
			if lerr != nil {
				return nil, lerr
			}
			ledger = loaded
		}
	}
	if opts.Width <= 0 {
		opts.Width = 1080
	}
	if opts.Height <= 0 {
		opts.Height = 1920
	}
	if opts.FPS <= 0 {
		opts.FPS = 30
	}
	if opts.DefaultShotSeconds <= 0 {
		opts.DefaultShotSeconds = 2
	}
	refs := strings.ToLower(strings.TrimSpace(opts.Refs))
	if refs == "" {
		refs = "auto"
	}
	if refs != "auto" && refs != "off" {
		return nil, fmt.Errorf("refs must be auto|off (got %q)", opts.Refs)
	}
	outDir = strings.TrimSpace(outDir)
	if outDir == "" {
		return nil, fmt.Errorf("output directory is required")
	}
	indexPath := filepath.Join(outDir, timeline.DefaultSourceFile)
	if _, err := os.Stat(indexPath); err == nil && !opts.Force {
		return nil, fmt.Errorf("%s already exists (use --force to overwrite)", indexPath)
	}

	res := &ToTimelineResult{Path: indexPath, Name: doc.Name, Width: opts.Width, Height: opts.Height, FPS: opts.FPS}
	ops := make([]timeline.Op, 0, 32)
	ops = append(ops,
		timeline.Op{"op": "add_track", "kind": "text", "id": storyCardsTrackID},
		timeline.Op{"op": "add_track", "kind": "caption", "id": storySubsTrackID},
	)
	addMarker := func(at float64, name string) {
		ops = append(ops, timeline.Op{"op": "add_marker", "time": at, "name": name})
		res.Markers++
	}
	addCard := func(id string, at, dur float64, text string) {
		ops = append(ops, timeline.Op{
			"op": "add_overlay", "kind": "text", "id": id, "text": text,
			"at": at, "for": dur, "trackId": storyCardsTrackID,
			"box": map[string]any{"x": 0.08, "y": 0.30, "w": 0.84, "h": 0.40},
		})
		res.Cards++
	}
	addCaption := func(id string, at, dur float64, text string) {
		ops = append(ops, timeline.Op{
			"op": "add_overlay", "kind": "caption", "id": id, "text": text,
			"at": at, "for": dur, "trackId": storySubsTrackID, "preset": "subtitle",
		})
		res.Captions++
	}
	addClip := func(id, src string, at, dur float64) {
		ops = append(ops, timeline.Op{"op": "add_clip", "id": id, "src": src, "at": at, "for": dur})
		res.Clips++
	}

	cursor := 0.0
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		res.Scenes++
		addMarker(cursor, strings.TrimSpace(sc.ID+" · "+SceneHeading(*sc)))
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			res.Beats++
			marker := beat.ID
			if r := strings.TrimSpace(beat.Role); r != "" {
				marker += " [" + r + "]"
			}
			if s := strings.TrimSpace(beat.Summary); s != "" {
				marker += " " + s
			}
			addMarker(cursor, marker)

			hasShots := false
			for ki := range beat.Blocks {
				if beat.Blocks[ki].Kind == KindShot {
					hasShots = true
					break
				}
			}
			emitted := false
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				switch blk.Kind {
				case KindShot:
					entry := ledger.entry(blk.ID)
					dur := opts.DefaultShotSeconds
					overrideDur := 0.0
					if entry != nil && entry.DurationSec > 0 {
						overrideDur = entry.DurationSec
						dur = entry.DurationSec
					} else if blk.Shot != nil && blk.Shot.Duration > 0 {
						dur = blk.Shot.Duration
					}
					resolved := false
					if refs != "off" {
						type refCandidate struct{ ref, source string }
						candidates := make([]refCandidate, 0, 2)
						if entry != nil {
							if r := strings.TrimSpace(entry.Selected); r != "" {
								candidates = append(candidates, refCandidate{r, "ledger"})
							}
						}
						if blk.Shot != nil {
							if r := strings.TrimSpace(blk.Shot.Ref); r != "" {
								candidates = append(candidates, refCandidate{r, "ref"})
							}
						}
						for _, c := range candidates {
							src, isVideo, ok := resolveShotRef(c.ref, opts.BaseDir)
							if !ok {
								continue
							}
							clipDur := dur
							if overrideDur <= 0 && (blk.Shot == nil || blk.Shot.Duration <= 0) && isVideo {
								if probed := timeline.SourceDuration(timeline.ProbeResolved("", src)); probed > 0 {
									clipDur = roundSec(probed)
								}
							}
							addClip(blk.ID, src, cursor, clipDur)
							cursor += clipDur
							emitted = true
							resolved = true
							res.Shots++
							if c.source == "ledger" {
								res.FromLedger++
							} else {
								res.FromRef++
							}
							if res.RefSource == nil {
								res.RefSource = map[string]string{}
							}
							res.RefSource[blk.ID] = c.source
							break
						}
					}
					if resolved {
						break
					}
					addCard(blk.ID, cursor, dur, shotCardText(beat, blk))
					cursor += dur
					emitted = true
					res.Shots++
				case KindDialogue:
					text := dialogueCaptionText(blk)
					if text == "" {
						continue
					}
					dur := dialogueSeconds(blk.Text)
					addCaption(blk.ID, cursor, dur, text)
					cursor += dur
					emitted = true
				case KindAction, KindProse:
					if hasShots {
						continue // the shots already carry the beat's picture
					}
					text := strings.TrimSpace(blk.Text)
					if text == "" {
						continue
					}
					dur := cardSeconds(text)
					addCard(blk.ID, cursor, dur, text)
					cursor += dur
					emitted = true
				}
			}
			if !emitted {
				text := strings.TrimSpace(beat.Summary)
				if text == "" {
					text = beat.ID
					if r := strings.TrimSpace(beat.Role); r != "" {
						text += " [" + r + "]"
					}
				}
				dur := opts.DefaultShotSeconds
				addCard(beat.ID, cursor, dur, text)
				cursor += dur
			}
		}
	}

	// Build the timeline in place with one validation at the end: Apply would
	// clone the whole growing timeline per batch (quadratic in the document size).
	tl := &timeline.Document{Width: opts.Width, Height: opts.Height, FPS: opts.FPS, Tracks: []timeline.Track{}}
	if _, err := timeline.Build(tl, ops); err != nil {
		return nil, fmt.Errorf("timeline projection: %w", err)
	}
	tl.Name = doc.Name
	if err := tl.Validate(); err != nil {
		return nil, fmt.Errorf("timeline projection: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(indexPath, []byte(timeline.PrintTLML(tl)), 0o644); err != nil {
		return nil, err
	}
	if _, err := timeline.WriteRuntimeFile(outDir); err != nil {
		return nil, err
	}
	res.Duration = roundSec(cursor)
	res.Revision = tl.Revision
	return res, nil
}
