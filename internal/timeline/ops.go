package timeline

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// Op is one edit operation decoded from JSON.
type Op map[string]any

// MaxOpsPerApply bounds one atomic batch.
const MaxOpsPerApply = 50

func opName(op Op) string {
	s, _ := op["op"].(string)
	return strings.TrimSpace(s)
}

func opString(op Op, key string) (string, bool) {
	v, ok := op[key]
	if !ok || v == nil {
		return "", false
	}
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if s != "" {
			return s, true
		}
	}
	return "", false
}

func opFloat(op Op, key string) (float64, bool) {
	v, ok := op[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func opInt(op Op, key string) (int, bool) {
	f, ok := opFloat(op, key)
	if !ok {
		return 0, false
	}
	return int(math.Round(f)), true
}

func opBool(op Op, key string) (bool, bool) {
	if b, ok := op[key].(bool); ok {
		return b, true
	}
	return false, false
}

func opMap(op Op, key string) (map[string]any, bool) {
	if m, ok := op[key].(map[string]any); ok {
		return m, true
	}
	return nil, false
}

// ApplyOptions carries the optional host services some ops need: resolving
// relative paths against the timeline directory, probing media durations
// (auto_edit, add_clip without a duration) and decoding audio levels
// (cut_on_beats, apply_ducking).
type ApplyOptions struct {
	BaseDir     string
	Probe       func(path string) SourceInfo
	AudioLevels func(path string, bucketSeconds float64) (*AudioLevelsResult, error)

	// index is the incremental id index of a Build (nil for Apply): it lets
	// add_overlay / add_clip / add_marker skip the per-op full-document scans.
	index *buildIndex
}

// Apply runs a batch of operations on a copy of doc, bumps the revision and
// returns the new document. It is all-or-nothing: the first failing op aborts
// the batch and doc is untouched.
func Apply(doc *Document, ops []Op) (*Document, []string, error) {
	return ApplyWithOptions(doc, ops, ApplyOptions{})
}

// ApplyWithOptions is Apply with host services available to the file/audio ops.
func ApplyWithOptions(doc *Document, ops []Op, opts ApplyOptions) (*Document, []string, error) {
	if len(ops) == 0 {
		return nil, nil, errors.New("no operations given")
	}
	if len(ops) > MaxOpsPerApply {
		return nil, nil, fmt.Errorf("too many operations in one batch (%d > %d)", len(ops), MaxOpsPerApply)
	}
	next := doc.clone()
	notes := make([]string, 0, len(ops))
	for i, op := range ops {
		name := opName(op)
		if name == "" {
			return nil, nil, fmt.Errorf("operation %d: missing op name", i+1)
		}
		if err := applyOne(next, name, op, &notes, opts); err != nil {
			return nil, nil, fmt.Errorf("operation %d (%s): %w", i+1, name, err)
		}
	}
	if err := next.Validate(); err != nil {
		return nil, nil, fmt.Errorf("result is invalid: %w", err)
	}
	// A batch that leaves every field as it was is a no-op: refuse it instead
	// of bumping the revision and reporting applied: N with no diff.
	beforeJSON, _ := json.Marshal(doc)
	afterJSON, _ := json.Marshal(next)
	if string(beforeJSON) == string(afterJSON) {
		return nil, nil, errors.New("no change: the operations left the document unchanged (nothing was written)")
	}
	next.Revision++
	return next, notes, nil
}

func applyOne(doc *Document, name string, op Op, notes *[]string, opts ApplyOptions) error {
	switch name {
	case "add_track":
		return opAddTrack(doc, op, notes)
	case "remove_track":
		return opRemoveTrack(doc, op)
	case "move_track":
		return opMoveTrack(doc, op)
	case "add_clip":
		return opAddClipWithOptions(doc, op, notes, opts)
	case "move_clip":
		return opMoveClip(doc, op)
	case "trim_clip":
		return opTrimClip(doc, op)
	case "split_clip":
		return opSplitClip(doc, op, notes)
	case "remove_clip":
		return opRemoveClip(doc, op)
	case "duplicate_clip":
		return opDuplicateClip(doc, op, notes)
	case "set_transform":
		return opSetTransform(doc, op)
	case "set_opacity":
		return opSetOpacity(doc, op)
	case "set_speed":
		return opSetSpeed(doc, op)
	case "set_transition":
		return opSetTransition(doc, op)
	case "clear_transition":
		return opClearTransition(doc, op)
	case "set_audio_transition":
		return opSetAudioTransition(doc, op)
	case "clear_audio_transition":
		return opClearAudioTransition(doc, op)
	case "set_master_fade":
		return opSetMasterFade(doc, op)
	case "add_overlay":
		return opAddOverlayIndexed(doc, op, notes, opts.index)
	case "update_overlay":
		return opUpdateOverlay(doc, op)
	case "remove_overlay":
		return opRemoveOverlay(doc, op)
	case "set_settings":
		return opSetSettings(doc, op)
	case "cut_at":
		return opCutAt(doc, op)
	case "ripple_delete":
		return opRippleDelete(doc, op)
	case "close_gap":
		return opCloseGap(doc, op)
	case "remove_gaps":
		return opRemoveGaps(doc, op)
	case "freeze_frame":
		return opFreezeFrame(doc, op)
	case "set_crop":
		return opSetCrop(doc, op)
	case "set_blend_mode":
		return opSetBlendMode(doc, op)
	case "set_effect":
		return opSetEffect(doc, op)
	case "set_keyframes":
		return opSetKeyframes(doc, op)
	case "clear_keyframes":
		return opClearKeyframes(doc, op)
	case "set_mask":
		return opSetMask(doc, op)
	case "clear_mask":
		return opClearMask(doc, op)
	case "set_audio":
		return opSetAudio(doc, op)
	case "set_fade":
		return opSetFade(doc, op)
	case "set_automation":
		return opSetAutomation(doc, op)
	case "clear_ducking":
		return opClearDucking(doc, op)
	case "set_audio_effect":
		return opSetAudioEffect(doc, op)
	case "set_track_audio":
		return opSetTrackAudio(doc, op)
	case "set_track":
		return opSetTrack(doc, op)
	case "rename":
		return opRename(doc, op)
	case "add_marker":
		return opAddMarkerIndexed(doc, op, opts.index)
	case "rename_marker":
		return opRenameMarker(doc, op)
	case "remove_marker":
		return opRemoveMarker(doc, op)
	case "move_overlay":
		return opMoveOverlay(doc, op)
	case "add_subtitles":
		return opAddSubtitles(doc, op)
	case "clear_subtitles":
		return opClearSubtitles(doc, op)
	case "shift_subtitles":
		return opShiftSubtitles(doc, op)
	case "replace_subtitle_text":
		return opReplaceSubtitleText(doc, op)
	case "dedupe_subtitles":
		return opDedupeSubtitles(doc, op)
	case "style_subtitles":
		return opStyleSubtitles(doc, op)
	case "add_clip_take":
		return opAddClipTake(doc, op)
	case "set_clip_take":
		return opSetClipTake(doc, op)
	case "remove_clip_take":
		return opRemoveClipTake(doc, op)
	case "set_generation":
		return opSetGeneration(doc, op)
	case "add_clip_marker":
		return opAddClipMarker(doc, op)
	case "update_clip_marker":
		return opUpdateClipMarker(doc, op)
	case "remove_clip_marker":
		return opRemoveClipMarker(doc, op)
	case "cut_on_beats":
		return opCutOnBeats(doc, op, opts)
	case "apply_ducking":
		return opApplyDucking(doc, op, opts)
	case "auto_edit":
		return opAutoEdit(doc, op, notes, opts)
	case "detach_audio":
		return opDetachAudio(doc, op, notes)
	case "set_clip_animation":
		return opSetClipAnimation(doc, op)
	case "set_overlay_frame":
		return opSetOverlayFrame(doc, op)
	case "set_overlay_animation":
		return opSetOverlayAnimation(doc, op)
	case "set_overlay_keyframes":
		return opSetOverlayKeyframes(doc, op)
	case "replace_src":
		return opReplaceSrc(doc, op)
	default:
		return fmt.Errorf("unknown op %q", name)
	}
}

// trackKindRank is the stack a track kind lives in, bottom to top. Sound tracks are
// listed last — they have no paint order, only a place in the stack.
var trackKindRank = map[string]int{
	"video":    0,
	"graphics": 1,
	"caption":  2,
	"text":     3,
	"audio":    4,
}

// defaultTrackIndex is where a new track of a kind goes unless `at` says otherwise:
// right after the tracks already of that kind, so it tops its own run (a second video
// track sits above V1, a second caption lane above the first). The first track of a
// kind lands in the stack's order instead: video at the bottom, graphics above the
// picture and below captions and titles, sound at the end.
func defaultTrackIndex(tracks []Track, kind string) int {
	rank := trackKindRank[kind]
	lastOfKind := -1
	firstAfter := len(tracks)
	for i, t := range tracks {
		if t.Kind == kind {
			lastOfKind = i
			continue
		}
		if lastOfKind < 0 && firstAfter == len(tracks) {
			if r, ok := trackKindRank[t.Kind]; ok && r > rank {
				firstAfter = i
			}
		}
	}
	if lastOfKind >= 0 {
		return lastOfKind + 1
	}
	return firstAfter
}

// insertTrack puts a track at its default layer and returns the index it landed on.
func insertTrack(doc *Document, track Track) int {
	at := defaultTrackIndex(doc.Tracks, track.Kind)
	doc.Tracks = append(doc.Tracks, Track{})
	copy(doc.Tracks[at+1:], doc.Tracks[at:])
	doc.Tracks[at] = track
	return at
}

func opAddTrack(doc *Document, op Op, notes *[]string) error {
	kind, ok := opString(op, "kind")
	if !ok {
		return errors.New("kind is required")
	}
	switch kind {
	case "video", "audio", "caption", "text", "graphics":
	default:
		return fmt.Errorf("unknown track kind %q", kind)
	}
	track := Track{Kind: kind}
	if hidden, ok := opBool(op, "hidden"); ok {
		track.Hidden = hidden
	}
	if lang, ok := opString(op, "language"); ok {
		track.Language = lang
	} else if lang, ok := opString(op, "lang"); ok {
		track.Language = lang
	}
	if style, ok := opMap(op, "style"); ok {
		if err := ValidateTextStyle(style, "add_track.style"); err != nil {
			return err
		}
		track.Style = style
	}
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		used[t.ID] = true
	}
	if id, ok := opString(op, "id"); ok {
		if used[id] {
			return fmt.Errorf("track id %q is already in use", id)
		}
		track.ID = id
	} else {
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
				track.ID = id
				break
			}
		}
	}
	index := defaultTrackIndex(doc.Tracks, kind)
	if at, ok := opInt(op, "index"); ok {
		if at < 0 {
			return fmt.Errorf("index %d must be >= 0", at)
		}
		if at > len(doc.Tracks) {
			at = len(doc.Tracks)
		}
		index = at
	} else if at, ok := opInt(op, "at"); ok {
		if at < 0 || at > len(doc.Tracks) {
			return fmt.Errorf("at %d is out of range (0..%d)", at, len(doc.Tracks))
		}
		index = at
	}
	doc.Tracks = append(doc.Tracks, Track{})
	copy(doc.Tracks[index+1:], doc.Tracks[index:])
	doc.Tracks[index] = track
	*notes = append(*notes, fmt.Sprintf("track %d (%s)", index, kind))
	return nil
}

func opRemoveTrack(doc *Document, op Op) error {
	if trackID := opTrackID(op); trackID != "" {
		ti, err := trackIndexByID(doc, trackID)
		if err != nil {
			return err
		}
		if doc.Tracks[ti].Kind == "video" {
			videos := 0
			for _, t := range doc.Tracks {
				if t.Kind == "video" {
					videos++
				}
			}
			if videos == 1 && len(doc.Tracks[ti].Clips) > 0 {
				return fmt.Errorf("track %s is this timeline's only video track and still holds clips — move or remove them first", trackID)
			}
		}
		doc.Tracks = append(doc.Tracks[:ti], doc.Tracks[ti+1:]...)
		pruneMasks(doc)
		return nil
	}
	index, ok := opInt(op, "index")
	if !ok {
		return errors.New("index or trackId is required")
	}
	if index < 0 || index >= len(doc.Tracks) {
		return fmt.Errorf("index %d is out of range (0..%d)", index, len(doc.Tracks)-1)
	}
	doc.Tracks = append(doc.Tracks[:index], doc.Tracks[index+1:]...)
	return nil
}

func opMoveTrack(doc *Document, op Op) error {
	if trackID := opTrackID(op); trackID != "" {
		from, err := trackIndexByID(doc, trackID)
		if err != nil {
			return err
		}
		to, ok := opInt(op, "index")
		if !ok {
			to, ok = opInt(op, "to")
		}
		if !ok {
			return errors.New("move_track needs an index (0-based, in the track stack)")
		}
		if to < 0 {
			to = 0
		}
		if to > len(doc.Tracks)-1 {
			to = len(doc.Tracks) - 1
		}
		t := doc.Tracks[from]
		doc.Tracks = append(doc.Tracks[:from], doc.Tracks[from+1:]...)
		doc.Tracks = append(doc.Tracks, Track{})
		copy(doc.Tracks[to+1:], doc.Tracks[to:])
		doc.Tracks[to] = t
		return nil
	}
	from, ok := opInt(op, "from")
	if !ok {
		return errors.New("from is required")
	}
	to, ok := opInt(op, "to")
	if !ok {
		return errors.New("to is required")
	}
	if from < 0 || from >= len(doc.Tracks) || to < 0 || to >= len(doc.Tracks) {
		return fmt.Errorf("from/to out of range (0..%d)", len(doc.Tracks)-1)
	}
	t := doc.Tracks[from]
	doc.Tracks = append(doc.Tracks[:from], doc.Tracks[from+1:]...)
	doc.Tracks = append(doc.Tracks, Track{})
	copy(doc.Tracks[to+1:], doc.Tracks[to:])
	doc.Tracks[to] = t
	return nil
}

// overlayTrackWithRoom picks the first item track of kind whose overlays all sit
// outside [at, at+dur); when every such track is busy it inserts a new track of
// the kind (above the existing ones, so later overlays stack on top).
func overlayTrackWithRoom(doc *Document, kind string, at, dur float64) int {
	for i := range doc.Tracks {
		t := &doc.Tracks[i]
		if t.Kind != kind {
			continue
		}
		busy := false
		for _, o := range t.Overlays {
			if o.At < at+dur-1e-6 && o.At+o.For > at+1e-6 {
				busy = true
				break
			}
		}
		if !busy {
			return i
		}
	}
	return insertTrack(doc, Track{Kind: kind})
}

func clipTrack(doc *Document, kind string) int {
	for i, t := range doc.Tracks {
		if t.Kind == kind {
			return i
		}
	}
	return -1
}

func findClip(doc *Document, id string) (int, int, error) {
	for ti := range doc.Tracks {
		for ci := range doc.Tracks[ti].Clips {
			if doc.Tracks[ti].Clips[ci].ID == id {
				return ti, ci, nil
			}
		}
	}
	return -1, -1, fmt.Errorf("clip %q not found", id)
}

func findOverlay(doc *Document, id string) (int, int, error) {
	for ti := range doc.Tracks {
		for oi := range doc.Tracks[ti].Overlays {
			if doc.Tracks[ti].Overlays[oi].ID == id {
				return ti, oi, nil
			}
		}
	}
	return -1, -1, fmt.Errorf("overlay %q not found", id)
}

func usedClipIDs(doc *Document) map[string]bool {
	used := map[string]bool{}
	for _, t := range doc.Tracks {
		for _, c := range t.Clips {
			if c.ID != "" {
				used[c.ID] = true
			}
		}
	}
	return used
}

func nextID(used map[string]bool, prefix string) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("%s-%d", prefix, i)
		if !used[id] {
			used[id] = true
			return id
		}
	}
}

func opAddClip(doc *Document, op Op, notes *[]string) error {
	return opAddClipWithOptions(doc, op, notes, ApplyOptions{})
}

func opAddClipWithOptions(doc *Document, op Op, notes *[]string, opts ApplyOptions) error {
	src, ok := opString(op, "src")
	if !ok {
		return errors.New("src is required")
	}
	src = pathx.Normalize(src)
	if IsNetworkSrc(src) {
		return NetworkSrcError(src)
	}
	dur, ok := opFloatAlias(op, "for", "duration")
	inProbe, hasIn := opFloat(op, "in")
	if (!ok || dur <= 0) && opts.Probe != nil {
		probe := opts.Probe(resolveOpPath(opts, src))
		length := SourceDuration(probe)
		if length <= 0 {
			msg := "add_clip needs a duration in seconds"
			if probe.Message != "" {
				msg = "add_clip could not read how long " + src + " is: " + probe.Message
			}
			return errors.New(msg)
		}
		if !hasIn {
			inProbe = 0
		}
		dur = length - inProbe
		ok = dur >= minClip
	}
	if !ok || dur <= 0 {
		return errors.New("for (duration) is required and must be > 0")
	}
	trackIndex := -1
	if trackID := opExplicitTrackID(op); trackID != "" {
		ti, terr := trackIndexByID(doc, trackID)
		if terr != nil {
			return terr
		}
		trackIndex = ti
	} else if ti, ok := opInt(op, "track"); ok {
		if ti < 0 || ti >= len(doc.Tracks) {
			return fmt.Errorf("track %d is out of range (0..%d)", ti, len(doc.Tracks)-1)
		}
		trackIndex = ti
	} else {
		trackIndex = clipTrack(doc, "video")
		if trackIndex < 0 {
			trackIndex = insertTrack(doc, Track{Kind: "video"})
		}
	}
	track := &doc.Tracks[trackIndex]
	if track.Kind != "video" && track.Kind != "audio" {
		return fmt.Errorf("track %d is %q; clips go on video/audio tracks", trackIndex, track.Kind)
	}
	clip := Clip{Src: src, For: dur}
	if vol, ok := opFloat(op, "volume"); ok {
		v := vol
		clip.Volume = &v
	}
	if muted, ok := opBool(op, "muted"); ok && muted {
		clip.Muted = true
	}
	{
		var fadeIn, fadeOut float64
		anyFade := false
		if v, ok := opFloat(op, "fadeIn"); ok && v > 0 {
			fadeIn = v
			anyFade = true
		}
		if v, ok := opFloat(op, "fadeOut"); ok && v > 0 {
			fadeOut = v
			anyFade = true
		}
		if anyFade {
			clip.Fade = &Fade{FadeIn: fadeIn, FadeOut: fadeOut}
		}
	}
	if at, ok := opFloatAlias(op, "at", "start"); ok {
		clip.At = at
	} else if at, ok := opString(op, "at"); ok {
		if t, err := parseTimeValue(at, doc.FPS); err == nil {
			clip.At = t
		} else {
			return fmt.Errorf("at: %w", err)
		}
	} else {
		lastEnd := 0.0
		for _, c := range track.Clips {
			if end := c.At + c.For; end > lastEnd {
				lastEnd = end
			}
		}
		clip.At = lastEnd
	}
	if in, ok := opFloat(op, "in"); ok {
		if in < 0 {
			return errors.New("in must be >= 0")
		}
		clip.In = in
	}
	if speed, ok := opFloat(op, "speed"); ok {
		if speed <= 0 {
			return errors.New("speed must be > 0")
		}
		clip.Speed = speed
	}
	if opacity, ok := opFloat(op, "opacity"); ok {
		clip.Opacity = &opacity
	}
	if freeze, ok := opBool(op, "freeze"); ok && freeze {
		clip.Freeze = true
	}
	if blend, ok := opString(op, "blend"); ok {
		clip.BlendMode = blend
	}
	if fitRaw, ok := opString(op, "fit"); ok {
		fit, err := parsePictureFit(fitRaw)
		if err != nil {
			return fmt.Errorf("fit: %w", err)
		}
		clip.Fit = fit
	}
	if tr, ok := opMap(op, "transform"); ok {
		clip.Transform = sanitizeTransformMap(tr)
	}
	if crop, ok := opMap(op, "crop"); ok {
		clip.Crop = crop
	}
	if transition, ok := opMap(op, "transition"); ok {
		kind, _ := transition["kind"].(string)
		if _, _, err := parseTransitionValue(kind, doc.FPS); err != nil {
			return fmt.Errorf("transition: %w", err)
		}
		dur, _ := transition["duration"].(float64)
		if dur <= 0 {
			dur = 0.5
		}
		clip.Transition = map[string]any{"kind": kind, "duration": dur}
	}
	if transition, ok := opMap(op, "audioTransition"); ok {
		kind, _ := transition["kind"].(string)
		if kind == "" {
			kind = "crossfade"
		}
		if _, _, err := parseAudioTransitionValue(kind, doc.FPS); err != nil {
			return fmt.Errorf("audioTransition: %w", err)
		}
		dur, _ := transition["duration"].(float64)
		if dur <= 0 {
			dur = 0.5
		}
		clip.AudioTransition = map[string]any{"kind": kind, "duration": dur}
	}
	if opts.index != nil {
		id, ierr := opts.index.clipID(op)
		if ierr != nil {
			return ierr
		}
		clip.ID = id
	} else {
		used := usedClipIDs(doc)
		if id, ok := opString(op, "id"); ok {
			if used[id] {
				return fmt.Errorf("clip id %q is already in use", id)
			}
			clip.ID = id
		} else {
			clip.ID = nextID(used, "clip")
		}
	}
	track.Clips = append(track.Clips, clip)
	*notes = append(*notes, fmt.Sprintf("clip %s on track %d", clip.ID, trackIndex))
	return nil
}

func sanitizeTransformMap(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		if f, ok := toNumber(v); ok {
			out[k] = f
		} else if b, ok := v.(bool); ok {
			out[k] = b
		}
	}
	return out
}

func toNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func opMoveClip(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	at, ok := opFloatAlias(op, "at", "start")
	if !ok {
		if s, ok := opString(op, "at"); ok {
			t, err := parseTimeValue(s, doc.FPS)
			if err != nil {
				return fmt.Errorf("at: %w", err)
			}
			at = t
		} else {
			return errors.New("at is required")
		}
	}
	if at < 0 {
		return errors.New("at must be >= 0")
	}
	if rawTrack, ok := op["trackId"]; ok {
		trackID, _ := rawTrack.(string)
		trackID = strings.TrimSpace(trackID)
		if trackID != "" {
			dest, err := trackIndexByID(doc, trackID)
			if err != nil {
				return err
			}
			if dest != ti {
				source := &doc.Tracks[ti]
				if destKind := doc.Tracks[dest].Kind; destKind == "caption" || destKind == "text" || destKind == "graphics" {
					return fmt.Errorf("track %s (%s) cannot hold clips", trackID, destKind)
				}
				if doc.Tracks[dest].Kind != source.Kind {
					return fmt.Errorf("clip %s cannot move from a %s track to a %s track", id, source.Kind, doc.Tracks[dest].Kind)
				}
				clip := source.Clips[ci]
				clip.At = at
				source.Clips = append(source.Clips[:ci], source.Clips[ci+1:]...)
				destTrack := &doc.Tracks[dest]
				destTrack.Clips = append(destTrack.Clips, clip)
				sort.SliceStable(destTrack.Clips, func(i, j int) bool {
					return destTrack.Clips[i].At < destTrack.Clips[j].At
				})
				return nil
			}
		}
	}
	doc.Tracks[ti].Clips[ci].At = at
	return nil
}

func opTrimClip(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	if _, hasHead := opFloat(op, "head"); hasHead {
		head, _ := opFloat(op, "head")
		tail, _ := opFloat(op, "tail")
		if head < 0 || tail < 0 {
			return errors.New("trim_clip.head/tail must be >= 0")
		}
		room := math.Max(0, clip.For-minClip)
		head = math.Min(room, head)
		tail = math.Min(room-head, tail)
		if head > 0 || tail > 0 {
			clip.At += head
			if !clip.Freeze {
				clip.In += head * ClipSpeed(clip)
			}
			clip.For = math.Max(minClip, clip.For-head-tail)
		}
		return nil
	}
	if _, hasTail := opFloat(op, "tail"); hasTail {
		tail, _ := opFloat(op, "tail")
		if tail < 0 {
			return errors.New("trim_clip.tail must be >= 0")
		}
		clip.For = math.Max(minClip, clip.For-tail)
		return nil
	}
	changed := false
	if at, ok := opFloat(op, "at"); ok {
		if at < 0 {
			return errors.New("at must be >= 0")
		}
		clip.At = at
		changed = true
	}
	if in, ok := opFloat(op, "in"); ok {
		if in < 0 {
			return errors.New("in must be >= 0")
		}
		clip.In = in
		changed = true
	}
	if dur, ok := opFloatAlias(op, "for", "duration"); ok {
		if dur <= 0 {
			return errors.New("for must be > 0")
		}
		clip.For = dur
		changed = true
	}
	if !changed {
		return errors.New("trim_clip needs at least one of at / in / for / duration / head / tail")
	}
	return nil
}

func opSplitClip(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	at, ok := opFloat(op, "at")
	if !ok {
		return errors.New("at is required")
	}
	track := &doc.Tracks[ti]
	clip := track.Clips[ci]
	if at <= clip.At || at >= clip.At+clip.For {
		return fmt.Errorf("split time %v is outside clip %s (%v..%v)", at, id, clip.At, clip.At+clip.For)
	}
	leftFor := at - clip.At
	rightFor := clip.For - leftFor
	speed := clip.Speed
	if speed <= 0 {
		speed = 1
	}
	right := clip
	right.ID = ""
	right.At = at
	right.For = rightFor
	right.In = clip.In + leftFor*speed
	// The crossfade belongs to the incoming head; the tail joins a piece of the same shot.
	right.AudioTransition = nil
	if right.Keyframes != nil {
		right.Keyframes = nil
	}
	left := clip
	left.For = leftFor
	left.Keyframes = clip.Keyframes
	used := usedClipIDs(doc)
	if id2, ok := opString(op, "new_id"); ok {
		if used[id2] {
			return fmt.Errorf("clip id %q is already in use", id2)
		}
		right.ID = id2
	} else {
		right.ID = nextID(used, id)
	}
	track.Clips[ci] = left
	rest := append([]Clip{right}, track.Clips[ci+1:]...)
	track.Clips = append(track.Clips[:ci+1], rest...)
	*notes = append(*notes, fmt.Sprintf("split %s -> %s + %s", id, left.ID, right.ID))
	return nil
}

func opRemoveClip(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	t := &doc.Tracks[ti]
	t.Clips = append(t.Clips[:ci], t.Clips[ci+1:]...)
	return nil
}

func opDuplicateClip(doc *Document, op Op, notes *[]string) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	t := &doc.Tracks[ti]
	src := t.Clips[ci]
	dup := src
	dup.ID = ""
	if at, ok := opFloat(op, "at"); ok {
		dup.At = at
	} else {
		dup.At = src.At + src.For
	}
	used := usedClipIDs(doc)
	dup.ID = nextID(used, "clip")
	t.Clips = append(t.Clips, dup)
	*notes = append(*notes, fmt.Sprintf("clip %s (copy of %s)", dup.ID, id))
	return nil
}

func opSetTransform(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	clip := &doc.Tracks[ti].Clips[ci]
	hadTransform := clip.Transform != nil
	if clip.Transform == nil {
		clip.Transform = map[string]any{}
	}
	set := false
	for _, key := range []string{"x", "y", "scale", "rotation", "radius"} {
		if v, ok := opFloat(op, key); ok {
			clip.Transform[key] = v
			set = true
		}
	}
	if v, ok := opFloat(op, "rotate"); ok {
		clip.Transform["rotation"] = v
		set = true
	}
	if v, ok := opFloat(op, "border-radius"); ok {
		clip.Transform["radius"] = v
		set = true
	}
	if v, ok := opBool(op, "flipX"); ok {
		clip.Transform["flipX"] = v
		set = true
	}
	if fitRaw, ok := opString(op, "fit"); ok {
		fit, err := parsePictureFit(fitRaw)
		if err != nil {
			return fmt.Errorf("fit: %w", err)
		}
		clip.Fit = fit
		set = true
	}
	if !set {
		return errors.New("set_transform needs at least one of x / y / scale / rotate / border-radius / flipX / fit")
	}
	if !hadTransform && len(clip.Transform) == 0 {
		clip.Transform = nil
	}
	return nil
}

func opSetOpacity(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	v, ok := opFloat(op, "opacity")
	if !ok {
		return errors.New("opacity is required")
	}
	if v < 0 || v > 1 {
		return errors.New("opacity must be within 0..1")
	}
	doc.Tracks[ti].Clips[ci].Opacity = &v
	return nil
}

func opSetSpeed(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	v, ok := opFloat(op, "speed")
	if !ok || v <= 0 {
		return errors.New("speed is required and must be > 0")
	}
	track := &doc.Tracks[ti]
	clip := &track.Clips[ci]
	if clip.Freeze {
		return fmt.Errorf("%s is a held frame — change its duration with trim_clip, not its speed", id)
	}
	next := math.Min(100, math.Max(0.1, v))
	previous := ClipSpeed(clip)
	if next == previous {
		return nil
	}
	duration := math.Max(minClip, clip.For*previous/next)
	shift := duration - clip.For
	after := clip.At + clip.For
	ripple := true
	if r, ok := opBool(op, "ripple"); ok {
		ripple = r
	}
	clip.For = duration
	if next == 1 {
		clip.Speed = 0
	} else {
		clip.Speed = next
	}
	if ripple && shift != 0 {
		for i := range track.Clips {
			if i != ci && track.Clips[i].At >= after {
				track.Clips[i].At = math.Max(0, track.Clips[i].At+shift)
			}
		}
	}
	return nil
}

func opSetTransition(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	kind, ok := opString(op, "kind")
	if !ok {
		return errors.New("kind is required")
	}
	if _, _, err := parseTransitionValue(kind, doc.FPS); err != nil {
		return err
	}
	dur := 0.5
	if v, ok := opFloat(op, "duration"); ok {
		if v <= 0 {
			return errors.New("duration must be > 0")
		}
		dur = v
	}
	doc.Tracks[ti].Clips[ci].Transition = map[string]any{"kind": kind, "duration": dur}
	return nil
}

func opClearTransition(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	doc.Tracks[ti].Clips[ci].Transition = nil
	return nil
}

func opSetAudioTransition(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	kind, _ := opString(op, "kind")
	if kind == "" {
		kind = "crossfade"
	}
	if _, _, err := parseAudioTransitionValue(kind, doc.FPS); err != nil {
		return err
	}
	dur := 0.5
	if v, ok := opFloat(op, "duration"); ok {
		if v <= 0 {
			return errors.New("duration must be > 0")
		}
		dur = v
	}
	track := &doc.Tracks[ti]
	if track.Kind != "video" && track.Kind != "audio" {
		return fmt.Errorf("clip %s is not on a clip track", id)
	}
	clip := track.Clips[ci]
	var before *Clip
	for i := range track.Clips {
		if i == ci {
			continue
		}
		candidate := &track.Clips[i]
		if math.Abs(candidate.At+candidate.For-clip.At) <= 1e-3 {
			if before == nil || candidate.At > before.At {
				before = candidate
			}
		}
	}
	if before == nil {
		return fmt.Errorf("clip %s starts at %.2fs, but no adjacent clip on %s ends there; an audio crossfade is centred on a cut", id, clip.At, track.ID)
	}
	limit := math.Min(clip.For, before.For) * 2
	if dur > limit {
		dur = limit
	}
	track.Clips[ci].AudioTransition = map[string]any{"kind": kind, "duration": dur}
	return nil
}

func opClearAudioTransition(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	doc.Tracks[ti].Clips[ci].AudioTransition = nil
	return nil
}

func opSetMasterFade(doc *Document, op Op) error {
	fadeIn, hasIn := opFloat(op, "fadeIn")
	fadeOut, hasOut := opFloat(op, "fadeOut")
	if !hasIn && !hasOut {
		return errors.New("set_master_fade needs fadeIn or fadeOut (0 clears that side)")
	}
	if hasIn && fadeIn < 0 {
		return errors.New("set_master_fade.fadeIn must be >= 0")
	}
	if hasOut && fadeOut < 0 {
		return errors.New("set_master_fade.fadeOut must be >= 0")
	}
	current := Fade{}
	if doc.MasterFade != nil {
		current = *doc.MasterFade
	}
	if hasIn {
		current.FadeIn = fadeIn
	}
	if hasOut {
		current.FadeOut = fadeOut
	}
	if current.FadeIn > 0 || current.FadeOut > 0 {
		doc.MasterFade = &current
	} else {
		doc.MasterFade = nil
	}
	return nil
}

func opAddOverlay(doc *Document, op Op, notes *[]string) error {
	return opAddOverlayIndexed(doc, op, notes, nil)
}

func opAddOverlayIndexed(doc *Document, op Op, notes *[]string, idx *buildIndex) error {
	if nested, ok := op["overlay"].(map[string]any); ok {
		merged := Op{}
		for k, v := range op {
			switch k {
			case "op", "overlay":
			default:
				merged[k] = v
			}
		}
		for k, v := range nested {
			merged[k] = v
		}
		if _, ok := merged["at"]; !ok {
			if v, ok := merged["start"]; ok {
				merged["at"] = v
			}
		}
		if _, ok := merged["for"]; !ok {
			if v, ok := merged["duration"]; ok {
				merged["for"] = v
			}
		}
		if s, ok := opString(merged, "trackId"); ok {
			if ti, err := trackIndexByID(doc, s); err == nil {
				merged["track"] = ti
			}
		}
		op = merged
	}
	if _, has := op["track"]; !has {
		if trackID := opExplicitTrackID(op); trackID != "" {
			if ti, err := trackIndexByID(doc, trackID); err == nil {
				op["track"] = ti
			} else {
				return err
			}
		}
	}
	if templateID, ok := opString(op, "template"); ok && templateID != "" {
		tpl, exists := TemplateByID(templateID)
		if !exists {
			return fmt.Errorf("unknown text template %s", templateID)
		}
		op["kind"] = "text"
		if _, has := opString(op, "text"); !has {
			op["text"] = tpl.Sample
		}
		if _, has := op["box"]; !has {
			op["box"] = map[string]any{"x": tpl.Box.X, "y": tpl.Box.Y, "w": tpl.Box.W, "h": tpl.Box.H}
		}
		if _, has := opString(op, "preset"); !has && tpl.Preset != "" {
			op["preset"] = tpl.Preset
		}
		style := map[string]any{}
		for k, v := range tpl.Style {
			style[k] = v
		}
		if m, has := opMap(op, "style"); has {
			for k, v := range m {
				style[k] = v
			}
		}
		op["style"] = style
		if _, has := op["animation"]; !has && tpl.Animation != nil {
			anim := map[string]any{}
			for k, v := range tpl.Animation {
				anim[k] = v
			}
			op["animation"] = anim
		}
	}
	kind, _ := opString(op, "kind")
	if kind == "" {
		// Legacy rule: a preset "subtitle" without kind is a caption; a src is media.
		if preset, ok := opString(op, "preset"); ok && preset == "subtitle" {
			kind = "caption"
		} else if _, ok := opString(op, "src"); ok {
			kind = "media"
		}
	}
	if kind == "" {
		kind = "caption"
	}
	if kind != "caption" && kind != "text" && kind != "media" && kind != "motion" && kind != "shape" {
		return fmt.Errorf("overlay kind must be caption|text|media|motion|shape, got %q", kind)
	}
	text, _ := opString(op, "text")
	if (kind == "caption" || kind == "text") && text == "" {
		return errors.New("text is required for caption/text overlays")
	}
	dur, ok := opFloat(op, "for")
	if !ok || dur <= 0 {
		return errors.New("for (duration) is required and must be > 0")
	}
	at, _ := opFloat(op, "at")
	if at < 0 {
		return errors.New("at must be >= 0")
	}
	trackKind := "caption"
	if kind == "text" {
		trackKind = "text"
	} else if kind == "media" || kind == "motion" || kind == "shape" {
		trackKind = "graphics"
	}
	ti := -1
	if explicit, ok := opInt(op, "track"); ok {
		if explicit < 0 || explicit >= len(doc.Tracks) {
			return fmt.Errorf("track %d is out of range (0..%d)", explicit, len(doc.Tracks)-1)
		}
		if doc.Tracks[explicit].Kind != trackKind {
			return fmt.Errorf("track %d is %q; %s overlays go on a %s track", explicit, doc.Tracks[explicit].Kind, kind, trackKind)
		}
		ti = explicit
	} else {
		ti = overlayTrackWithRoom(doc, trackKind, at, dur)
	}
	ov := Overlay{Kind: kind, Text: text, At: at, For: dur}
	if src, ok := opString(op, "src"); ok {
		ov.Src = pathx.Normalize(src)
		if IsNetworkSrc(ov.Src) {
			return NetworkSrcError(ov.Src)
		}
	}
	if kind == "motion" {
		if err := applyMotionFields(&ov, op, true); err != nil {
			return err
		}
	}
	if kind == "shape" {
		if err := applyShapeFields(&ov, op); err != nil {
			return err
		}
	}
	if preset, ok := opString(op, "preset"); ok {
		ov.Preset = preset
	}
	if opacity, ok := opFloat(op, "opacity"); ok {
		ov.Opacity = &opacity
	}
	if volume, ok := opFloat(op, "volume"); ok {
		ov.Volume = &volume
	}
	if muted, ok := opBool(op, "muted"); ok {
		m := muted
		ov.Muted = &m
	}
	if style, ok := opMap(op, "style"); ok {
		if err := ValidateTextStyle(style, "add_overlay.style"); err != nil {
			return err
		}
		ov.Style = style
	}
	if anim, err := overlayAnimationOf(op); err != nil {
		return err
	} else if anim != nil {
		ov.Animation = anim
	}
	if rawKf, has := op["keyframes"]; has {
		kfs, kerr := keyframesFromValue(rawKf)
		if kerr != nil {
			return kerr
		}
		ov.Keyframes = kfs
	}
	if box, ok := opMap(op, "box"); ok {
		b := &Box{X: 0, Y: 0, W: 0, H: 0}
		if v, ok := toNumber(box["x"]); ok {
			b.X = v
		}
		if v, ok := toNumber(box["y"]); ok {
			b.Y = v
		}
		if v, ok := toNumber(box["w"]); ok {
			b.W = v
		}
		if v, ok := toNumber(box["h"]); ok {
			b.H = v
		}
		ov.Box = b
	}
	if idx != nil {
		id, ierr := idx.overlayID(op)
		if ierr != nil {
			return ierr
		}
		ov.ID = id
	} else {
		used := map[string]bool{}
		for _, t := range doc.Tracks {
			for _, o := range t.Overlays {
				if o.ID != "" {
					used[o.ID] = true
				}
			}
		}
		if id, ok := opString(op, "id"); ok {
			if used[id] {
				return fmt.Errorf("overlay id %q is already in use", id)
			}
			ov.ID = id
		} else {
			ov.ID = nextID(used, "ov")
		}
	}
	doc.Tracks[ti].Overlays = append(doc.Tracks[ti].Overlays, ov)
	*notes = append(*notes, fmt.Sprintf("overlay %s on track %d", ov.ID, ti))
	return nil
}

// updateOverlayAllowed lists the overlay fields update_overlay accepts (top
// level or inside change{...}). Position/duration accept the same aliases as
// add_clip: at/start and for/duration.
var updateOverlayAllowed = []string{
	"text", "at", "start", "for", "duration", "preset", "src", "opacity", "volume", "muted",
	"style", "box", "animation", "clearAnimation", "keyframes", "clearKeyframes",
	"component", "componentId", "version", "params", "seed",
	"shape", "fill", "gradient", "stroke", "radius", "rotate",
}

func opUpdateOverlay(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	ov := &doc.Tracks[ti].Overlays[oi]
	// Field patch: top-level fields first, change{...} merged on top. A field
	// that is not in updateOverlayAllowed is an error, never a silent no-op.
	patch := Op{}
	for k, v := range op {
		switch k {
		case "op", "id", "change":
		default:
			patch[k] = v
		}
	}
	if rawChange, has := op["change"]; has && rawChange != nil {
		change, ok := rawChange.(map[string]any)
		if !ok {
			return errors.New("change must be an object of overlay fields")
		}
		for k, v := range change {
			patch[k] = v
		}
	}
	if len(patch) == 0 {
		return errors.New("update_overlay needs fields to change (top-level or inside change{...})")
	}
	if _, has := patch["at"]; !has {
		if v, ok := patch["start"]; ok {
			patch["at"] = v
		}
	}
	if _, has := patch["for"]; !has {
		if v, ok := patch["duration"]; ok {
			patch["for"] = v
		}
	}
	for k := range patch {
		known := false
		for _, a := range updateOverlayAllowed {
			if k == a {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("unknown field %q (allowed: %s)", k, strings.Join(updateOverlayAllowed, ", "))
		}
	}
	before, _ := json.Marshal(*ov)
	if text, ok := opString(patch, "text"); ok {
		ov.Text = text
	}
	if raw, has := patch["at"]; has {
		at, ok := opFloat(patch, "at")
		if !ok {
			if s, isStr := raw.(string); isStr {
				if t, perr := parseTimeValue(s, doc.FPS); perr == nil {
					at, ok = t, true
				} else {
					return fmt.Errorf("at: %w", perr)
				}
			}
		}
		if !ok {
			return errors.New("at must be a number of seconds")
		}
		if at < 0 {
			return errors.New("at must be >= 0")
		}
		ov.At = at
	}
	if dur, ok := opFloat(patch, "for"); ok {
		if dur <= 0 {
			return errors.New("for must be > 0")
		}
		ov.For = dur
	} else if _, has := patch["for"]; has {
		return errors.New("for must be a number of seconds > 0")
	}
	if src, ok := opString(patch, "src"); ok {
		if IsNetworkSrc(src) {
			return NetworkSrcError(src)
		}
		ov.Src = pathx.Normalize(src)
	}
	if preset, ok := opString(patch, "preset"); ok {
		ov.Preset = preset
	}
	if opacity, ok := opFloat(patch, "opacity"); ok {
		ov.Opacity = &opacity
	}
	if volume, ok := opFloat(patch, "volume"); ok {
		ov.Volume = &volume
	}
	if muted, ok := opBool(patch, "muted"); ok {
		m := muted
		ov.Muted = &m
	}
	if anim, err := overlayAnimationOf(patch); err != nil {
		return err
	} else if opBoolTrue(patch, "clearAnimation") {
		ov.Animation = nil
	} else if anim != nil {
		ov.Animation = anim
	}
	if rawKf, has := patch["keyframes"]; has {
		kfs, kerr := keyframesFromValue(rawKf)
		if kerr != nil {
			return kerr
		}
		ov.Keyframes = kfs
	} else if opBoolTrue(patch, "clearKeyframes") {
		ov.Keyframes = nil
	}
	if style, ok := opMap(patch, "style"); ok {
		merged := map[string]any{}
		for k, v := range ov.Style {
			merged[k] = v
		}
		for k, v := range style {
			merged[k] = v
		}
		if err := ValidateTextStyle(merged, "update_overlay.style"); err != nil {
			return err
		}
		ov.Style = merged
	}
	if box, ok := opMap(patch, "box"); ok {
		if ov.Box == nil {
			ov.Box = &Box{X: 0, Y: 0, W: 1, H: 1}
		}
		if v, ok := toNumber(box["x"]); ok {
			ov.Box.X = v
		}
		if v, ok := toNumber(box["y"]); ok {
			ov.Box.Y = v
		}
		if v, ok := toNumber(box["w"]); ok {
			ov.Box.W = v
		}
		if v, ok := toNumber(box["h"]); ok {
			ov.Box.H = v
		}
	}
	if ov.Kind == "motion" {
		if err := applyMotionFields(ov, patch, false); err != nil {
			return err
		}
	}
	if ov.Kind == "shape" {
		if err := applyShapeFields(ov, patch); err != nil {
			return err
		}
	}
	after, _ := json.Marshal(*ov)
	if string(before) == string(after) {
		return fmt.Errorf("no field changed (the given values already match overlay %s; nothing was written)", id)
	}
	return nil
}

func opRemoveOverlay(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	t := &doc.Tracks[ti]
	t.Overlays = append(t.Overlays[:oi], t.Overlays[oi+1:]...)
	return nil
}

func opSetSettings(doc *Document, op Op) error {
	changed := false
	if w, ok := opInt(op, "width"); ok {
		if w <= 0 {
			return errors.New("width must be > 0")
		}
		doc.Width = w
		changed = true
	}
	if h, ok := opInt(op, "height"); ok {
		if h <= 0 {
			return errors.New("height must be > 0")
		}
		doc.Height = h
		changed = true
	}
	if fps, ok := opFloatAlias(op, "fps", "frameRate"); ok {
		if fps <= 0 || fps > 240 {
			return errors.New("fps must be within 1..240")
		}
		doc.FPS = fps
		changed = true
	}
	if !changed {
		return errors.New("set_settings needs at least one of width / height / fps")
	}
	return nil
}

func opBoolTrue(op Op, key string) bool {
	v, ok := opBool(op, key)
	return ok && v
}

// overlayAnimationOf reads an overlay animation object: {"preset": "fade", "inDuration": 0.5,
// "outDuration": 0.3, "delay": 0.2, "easing": "back", "distance": 0.3,
// "loop": "pulse", "loopPeriod": 2}. Unknown fields and bad values are refused.
func overlayAnimationOf(op Op) (map[string]any, error) {
	m, ok := opMap(op, "animation")
	if !ok {
		return nil, nil
	}
	out := map[string]any{"preset": "fade"}
	if preset, ok := opString(m, "preset"); ok && preset != "" {
		if !isTextAnimationName(preset) {
			return nil, fmt.Errorf("unknown animation %q", preset)
		}
		out["preset"] = preset
	}
	for _, key := range []string{"inDuration", "outDuration", "delay", "distance", "loopPeriod"} {
		if v, exists := m[key]; exists {
			n, ok := toNumber(v)
			if !ok {
				return nil, fmt.Errorf("animation.%s must be a number", key)
			}
			out[key] = n
		}
	}
	for _, key := range []string{"easing", "loop"} {
		if v, exists := m[key]; exists {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("animation.%s must be a string", key)
			}
			out[key] = s
		}
	}
	for key := range m {
		switch key {
		case "preset", "inDuration", "outDuration", "delay", "distance", "easing", "loop", "loopPeriod":
		default:
			return nil, fmt.Errorf("unknown animation field %q (allowed: preset, inDuration, outDuration, delay, distance, easing, loop, loopPeriod)", key)
		}
	}
	if err := validateOverlayAnimation(out); err != nil {
		return nil, err
	}
	return out, nil
}

func opSetOverlayKeyframes(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	if opBoolTrue(op, "clear") {
		doc.Tracks[ti].Overlays[oi].Keyframes = nil
		return nil
	}
	raw, has := op["keyframes"]
	if !has {
		return errors.New("set_overlay_keyframes needs keyframes or clear=true")
	}
	kfs, err := keyframesFromValue(raw)
	if err != nil {
		return err
	}
	doc.Tracks[ti].Overlays[oi].Keyframes = kfs
	return nil
}

func opSetOverlayAnimation(doc *Document, op Op) error {
	id, ok := opString(op, "id")
	if !ok {
		return errors.New("id is required")
	}
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	if opBoolTrue(op, "clear") {
		doc.Tracks[ti].Overlays[oi].Animation = nil
		return nil
	}
	anim, err := overlayAnimationOf(op)
	if err != nil {
		return err
	}
	if anim == nil {
		if preset, has := opString(op, "preset"); has {
			if !isTextAnimationName(preset) {
				return fmt.Errorf("unknown animation %q", preset)
			}
			anim = map[string]any{"preset": preset}
		} else {
			return errors.New("set_overlay_animation needs an animation object, preset or clear")
		}
	}
	doc.Tracks[ti].Overlays[oi].Animation = anim
	return nil
}

// applyMotionFields reads motion-only overlay fields (component, version, params, seed).
func applyMotionFields(ov *Overlay, op Op, requireComponent bool) error {
	if component, ok := opString(op, "component"); ok && strings.TrimSpace(component) != "" {
		ov.ComponentID = strings.TrimSpace(component)
	} else if component, ok := opString(op, "componentId"); ok && strings.TrimSpace(component) != "" {
		ov.ComponentID = strings.TrimSpace(component)
	}
	if requireComponent && ov.ComponentID == "" {
		return errors.New("motion overlays need a component (the template id, e.g. builtin/title-rise)")
	}
	if v, ok := opFloat(op, "version"); ok {
		if v < 1 || v != math.Trunc(v) {
			return fmt.Errorf("version must be a positive integer, got %v", v)
		}
		ov.ComponentVersion = int(v)
	}
	if params, ok := opMap(op, "params"); ok {
		out := map[string]any{}
		for k, v := range params {
			switch val := v.(type) {
			case string, float64, bool, nil:
				out[k] = val
			case int:
				out[k] = float64(val)
			case []any:
				list := make([]string, 0, len(val))
				for _, entry := range val {
					list = append(list, fmt.Sprint(entry))
				}
				out[k] = list
			default:
				out[k] = fmt.Sprint(v)
			}
		}
		if len(out) > 0 {
			if ov.Params == nil {
				ov.Params = map[string]any{}
			}
			for k, v := range out {
				ov.Params[k] = v
			}
		}
	}
	if v, ok := opFloat(op, "seed"); ok {
		ov.Seed = &v
	}
	if ov.Box == nil {
		if manifest, ok := MotionManifestFor("", ov.ComponentID); ok {
			ov.Box = MotionDefaultBox(manifest)
		}
	}
	return nil
}

// applyShapeFields reads shape-only overlay fields (shape, fill, gradient, stroke, radius, rotate).
func applyShapeFields(ov *Overlay, op Op) error {
	if shape, ok := opString(op, "shape"); ok && shape != "" {
		switch shape {
		case "rect", "ellipse", "line", "arrow":
			ov.Shape = shape
		default:
			return fmt.Errorf("shape must be rect|ellipse|line|arrow, got %q", shape)
		}
	}
	if ov.Shape == "" {
		ov.Shape = "rect"
	}
	if fill, ok := opString(op, "fill"); ok {
		ov.Fill = fill
	}
	if raw, exists := op["gradient"]; exists {
		switch v := raw.(type) {
		case nil:
			ov.Gradient = nil
		case string:
			if strings.TrimSpace(v) == "" {
				ov.Gradient = nil
			} else {
				g, err := parseLinearGradient(v)
				if err != nil {
					return fmt.Errorf("gradient: %w", err)
				}
				ov.Gradient = g
			}
		case map[string]any:
			if colors, ok := v["colors"].([]any); ok && len(colors) < 2 {
				return errors.New("gradient needs at least two colors")
			}
			ov.Gradient = v
		default:
			return errors.New("gradient must be a CSS linear-gradient string or {colors, angle?, stops?}")
		}
	}
	if raw, exists := op["stroke"]; exists {
		switch v := raw.(type) {
		case nil:
			ov.Stroke = nil
		case string:
			if strings.TrimSpace(v) == "" {
				ov.Stroke = nil
			} else {
				st, err := parseShapeStroke(v)
				if err != nil {
					return fmt.Errorf("stroke: %w", err)
				}
				ov.Stroke = st
			}
		case map[string]any:
			if _, ok := toNumber(v["width"]); !ok {
				return errors.New("stroke needs a numeric width")
			}
			if color, ok := opString(v, "color"); !ok || strings.TrimSpace(color) == "" {
				return errors.New("stroke needs a color")
			}
			ov.Stroke = v
		default:
			return errors.New("stroke must be a \"<width>px <colour>\" string or {width, color}")
		}
	}
	if v, ok := opFloat(op, "radius"); ok {
		if v < 0 || v > 0.5 {
			return fmt.Errorf("radius must be within 0..0.5, got %v", v)
		}
		ov.Radius = &v
	}
	if v, ok := opFloat(op, "rotate"); ok {
		if v < -360 || v > 360 {
			return fmt.Errorf("rotate must be within -360..360, got %v", v)
		}
		ov.Rotate = &v
	}
	if ov.Box == nil {
		ov.Box = &Box{X: 0.1, Y: 0.3, W: 0.8, H: 0.4}
	}
	return nil
}

// opReplaceSrc rewrites every clip / take / overlay source equal to "from"
// (aliases "old") to "to" (alias "new"). Used by project-level media
// replacement so all clips referencing a replaced source follow along in one
// revision.
func opReplaceSrc(doc *Document, op Op) error {
	from, _ := opString(op, "from")
	if strings.TrimSpace(from) == "" {
		from, _ = opString(op, "old")
	}
	to, _ := opString(op, "to")
	if strings.TrimSpace(to) == "" {
		to, _ = opString(op, "new")
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return errors.New("replace_src needs from and to")
	}
	if IsNetworkSrc(to) {
		return NetworkSrcError(to)
	}
	replaced := 0
	for ti := range doc.Tracks {
		tr := &doc.Tracks[ti]
		for ci := range tr.Clips {
			c := &tr.Clips[ci]
			if c.Src == from {
				c.Src = to
				replaced++
			}
			for i, t := range c.Takes {
				if t == from {
					c.Takes[i] = to
					replaced++
				}
			}
		}
		for oi := range tr.Overlays {
			o := &tr.Overlays[oi]
			if o.Src == from {
				o.Src = to
				replaced++
			}
		}
	}
	if replaced == 0 {
		return fmt.Errorf("replace_src: no clip or overlay references %q", from)
	}
	return nil
}
