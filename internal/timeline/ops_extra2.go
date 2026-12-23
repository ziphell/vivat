package timeline

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

func resolveOpPath(opts ApplyOptions, src string) string {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "asset:") {
		return ResolveSrc("", src)
	}
	return ResolveSrc(opts.BaseDir, src)
}

func cutDocAtTimes(doc *Document, times []float64) bool {
	seen := map[float64]bool{}
	grid := make([]float64, 0, len(times))
	for _, t := range times {
		if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			continue
		}
		key := math.Round(t*1e6) / 1e6
		if seen[key] {
			continue
		}
		seen[key] = true
		grid = append(grid, t)
	}
	if len(grid) == 0 {
		return false
	}
	sort.Float64s(grid)
	before := countClips(doc)
	for _, t := range grid {
		for ti := range doc.Tracks {
			track := &doc.Tracks[ti]
			for ci := 0; ci < len(track.Clips); ci++ {
				head, tail, ok := splitAtPoint(track, ci, t)
				if !ok {
					continue
				}
				track.Clips[ci] = head
				rest := append([]Clip{tail}, track.Clips[ci+1:]...)
				track.Clips = append(track.Clips[:ci+1], rest...)
				ci++
			}
		}
	}
	return countClips(doc) > before
}

func opCutOnBeats(doc *Document, op Op, opts ApplyOptions) error {
	id := opID(op)
	if id == "" {
		if s, ok := opString(op, "clipId"); ok {
			id = s
		}
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return errors.New("cut_on_beats needs clipId so the beat grid can be mapped onto the timeline")
	}
	clip := doc.Tracks[ti].Clips[ci]
	src := clip.Src
	if s, ok := opString(op, "src"); ok {
		src = s
	}
	if opts.AudioLevels == nil {
		return errors.New("cut_on_beats needs the audio decoder (Chromium WebAudio) — run it from a host with a browser")
	}
	levels, err := opts.AudioLevels(resolveOpPath(opts, src), 0.01)
	if err != nil {
		return err
	}
	mode := "beats"
	if m, ok := opString(op, "mode"); ok {
		mode = m
	}
	if mode != "beats" && mode != "downbeats" && mode != "onsets" {
		return errors.New("cut_on_beats.mode must be beats, downbeats or onsets")
	}
	analysis := AnalyzeBeats(levels.RMS, BeatAnalyzeOptions{BucketSeconds: levels.BucketSeconds})
	mapped := ClipBeatsOf(clip.At, clip.In, clip.For, ClipSpeed(&clip), analysis)
	var times []float64
	switch mode {
	case "downbeats":
		times = mapped.Downbeats
	case "onsets":
		times = mapped.Onsets
	default:
		for _, b := range mapped.Beats {
			times = append(times, b.Time)
		}
	}
	if len(times) == 0 {
		return errors.New("no beats or onsets were found in that source")
	}
	if !cutDocAtTimes(doc, times) {
		return errors.New("cut_on_beats found no clip to cut at those beats")
	}
	return nil
}

func clipVolumeOf(c *Clip) float64 {
	if c.Muted {
		return 0
	}
	if c.Volume == nil {
		return 1
	}
	return clampF(*c.Volume, 0, 1)
}

func opApplyDucking(doc *Document, op Op, opts ApplyOptions) error {
	id := opID(op)
	if id == "" {
		if s, ok := opString(op, "clipId"); ok {
			id = s
		}
	}
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	sourceTrackID, ok := opString(op, "sourceTrackId")
	if !ok {
		return errors.New("apply_ducking needs sourceTrackId (the track whose sound triggers the duck)")
	}
	sti, err := trackIndexByID(doc, sourceTrackID)
	if err != nil {
		return err
	}
	if doc.Tracks[ti].ID == sourceTrackID {
		return errors.New("a clip cannot duck itself — name another track as the trigger")
	}
	settings := DuckingPresets["moderate"]
	if preset, ok := opString(op, "preset"); ok {
		p, exists := DuckingPresets[preset]
		if !exists {
			return fmt.Errorf("apply_ducking.preset must be one of subtle, moderate, aggressive, podcast")
		}
		settings = p
	}
	for key, dest := range map[string]*float64{
		"threshold": &settings.Threshold, "reduction": &settings.Reduction,
		"attack": &settings.Attack, "release": &settings.Release, "holdTime": &settings.HoldTime,
	} {
		raw, exists := op[key]
		if !exists {
			if key == "holdTime" {
				raw, exists = op["hold-time"]
			}
		}
		if !exists {
			continue
		}
		f, ok := toNumber(raw)
		if !ok {
			return fmt.Errorf("apply_ducking.%s must be a number", key)
		}
		*dest = f
	}
	if opts.AudioLevels == nil {
		return errors.New("apply_ducking needs the audio decoder (Chromium WebAudio) — run it from a host with a browser")
	}
	target := doc.Tracks[ti].Clips[ci]
	const bucketSeconds = 0.02
	count := int(math.Ceil(target.For / bucketSeconds))
	if count < 1 {
		count = 1
	}
	peaks := make([]float64, count)
	heard := false
	for _, clip := range doc.Tracks[sti].Clips {
		overlapStart := math.Max(clip.At, target.At)
		overlapEnd := math.Min(clip.At+clip.For, target.At+target.For)
		if overlapEnd <= overlapStart {
			continue
		}
		decoded, derr := opts.AudioLevels(resolveOpPath(opts, clip.Src), 0.01)
		if derr != nil || decoded == nil || len(decoded.RMS) == 0 {
			continue
		}
		heard = true
		span := math.Max(1e-6, decoded.Duration)
		gain := clipVolumeOf(&clip)
		for i := 0; i < count; i++ {
			t := target.At + float64(i)*bucketSeconds
			if t < overlapStart || t >= overlapEnd {
				continue
			}
			at := clip.In + (t - clip.At)
			bucket := int(math.Floor((at / span) * float64(len(decoded.RMS))))
			if bucket < 0 {
				bucket = 0
			}
			if bucket >= len(decoded.RMS) {
				bucket = len(decoded.RMS) - 1
			}
			level := decoded.RMS[bucket] * gain
			if level > peaks[i] {
				peaks[i] = level
			}
		}
	}
	if !heard {
		return errors.New("the trigger track has no readable sound to analyse")
	}
	points := DuckingEnvelope(peaks, bucketSeconds, target.For, settings)
	if len(points) == 0 {
		return errors.New("no speech crossed the ducking threshold — lower threshold, or try another preset")
	}
	settings.SourceTrackID = sourceTrackID
	doc.Tracks[ti].Clips[ci].Ducking = &settings
	norm := make([]VolumePoint, 0, len(points))
	for _, p := range points {
		norm = append(norm, VolumePoint{Time: math.Max(0, p.Time), Value: clampF(p.Value, 0, 1)})
	}
	sort.SliceStable(norm, func(i, j int) bool { return norm[i].Time < norm[j].Time })
	doc.Tracks[ti].Clips[ci].Automation = norm
	return nil
}

func opAutoEdit(doc *Document, op Op, notes *[]string, opts ApplyOptions) error {
	trackID, _ := opString(op, "trackId")
	if trackID == "" {
		trackID, _ = opString(op, "id")
	}
	ti, err := trackIndexByID(doc, trackID)
	if err != nil {
		return fmt.Errorf("no track %s in this timeline (state lists them)", trackID)
	}
	track := &doc.Tracks[ti]
	if track.Kind != "video" {
		return fmt.Errorf("auto_edit fills a video track; %s is a %s track", trackID, track.Kind)
	}
	if track.Locked {
		return fmt.Errorf("track %s is locked (unlock it with set_track)", trackID)
	}
	mode := "beats"
	if m, ok := opString(op, "mode"); ok {
		mode = m
	}
	if mode != "beats" && mode != "downbeats" && mode != "segments" {
		mode = "beats"
	}
	start, _ := opFloat(op, "start")
	if start < 0 {
		return errors.New("auto_edit.start must be >= 0")
	}
	beatPoints := make([]BeatPoint, 0)
	if raw, ok := op["beats"].([]any); ok {
		for i, entry := range raw {
			switch v := entry.(type) {
			case float64, int:
				if f, ok := toNumber(v); ok {
					beatPoints = append(beatPoints, BeatPoint{Time: f, Strength: 1, Index: i})
				}
			case map[string]any:
				if t, ok := toNumber(v["time"]); ok {
					strength := 1.0
					if s, ok := toNumber(v["strength"]); ok {
						strength = s
					}
					beatPoints = append(beatPoints, BeatPoint{Time: t, Strength: strength, Index: i})
				}
			}
		}
	}
	downbeats := make([]float64, 0)
	if raw, ok := op["downbeats"].([]any); ok {
		for _, entry := range raw {
			if f, ok := toNumber(entry); ok {
				downbeats = append(downbeats, f)
			}
		}
	}
	if mode == "downbeats" {
		if len(downbeats) < 2 {
			return errors.New("auto_edit mode \"downbeats\" needs downbeats[...] — `beats --clip <id> --json` has them")
		}
	} else if len(beatPoints) < 2 {
		return errors.New("auto_edit needs beats[...] (numbers or {time,strength}) — `beats --clip <id> --json` has them")
	}
	sensitivity := 0.5
	if v, ok := opFloat(op, "sensitivity"); ok {
		sensitivity = v
	}
	beatsPerCut := 4
	if v, ok := opFloat(op, "beatsPerCut"); ok {
		beatsPerCut = int(math.Round(v))
	}
	analysis := BeatAnalysis{Beats: beatPoints, Downbeats: downbeats}
	cutPoints := CutPointsFromBeats(analysis, mode, sensitivity, beatsPerCut, start)
	var listed []any
	if arr, ok := op["sources"].([]any); ok {
		listed = arr
	} else if s, ok := opString(op, "src"); ok {
		listed = []any{s}
	}
	if len(listed) == 0 {
		return errors.New("auto_edit needs sources[...] (paths or {src,duration})")
	}
	sources := make([]ArrangeSource, 0, len(listed))
	for _, entry := range listed {
		switch v := entry.(type) {
		case string:
			src := strings.TrimSpace(v)
			if src == "" {
				continue
			}
			path := resolveOpPath(opts, src)
			duration := 0.0
			if opts.Probe != nil {
				duration = SourceDuration(opts.Probe(path))
			}
			if duration <= 0 {
				return fmt.Errorf("auto_edit could not read how long %s is — pass {\"src\":%q,\"duration\":<seconds>}", src, src)
			}
			sources = append(sources, ArrangeSource{Src: path, Duration: duration})
		case map[string]any:
			src, _ := v["src"].(string)
			src = strings.TrimSpace(src)
			duration, ok := toNumber(v["duration"])
			if src == "" || !ok || duration <= 0 {
				continue
			}
			sources = append(sources, ArrangeSource{Src: resolveOpPath(opts, src), Duration: duration})
		}
	}
	if len(sources) == 0 {
		return errors.New("auto_edit needs at least one source with a duration")
	}
	minClip := 0.3
	if v, ok := opFloat(op, "minClipDuration"); ok && v > 0 {
		minClip = v
	}
	maxClip := 10.0
	if v, ok := opFloat(op, "maxClipDuration"); ok && v > 0 {
		maxClip = v
	}
	arrangeOpts := ArrangeOptions{
		CutPoints: cutPoints, Sources: sources, MinClipDuration: minClip, MaxClipDuration: maxClip,
		Start: start, InPoint: "walk",
	}
	if v, ok := opFloat(op, "totalDuration"); ok {
		arrangeOpts.TotalDuration = v
	}
	if ip, ok := opString(op, "inPoint"); ok && ip == "hold" {
		arrangeOpts.InPoint = "hold"
	}
	plan := ArrangeOnCutPoints(arrangeOpts)
	if len(plan.Clips) == 0 {
		return errors.New("auto_edit produced no clips — the beats are closer together than minClipDuration, or the sources are too short")
	}
	if replace, ok := opBool(op, "replace"); !ok || replace {
		doc.Tracks[ti].Clips = nil
	}
	used := usedClipIDs(doc)
	span := 0.0
	for _, c := range plan.Clips {
		doc.Tracks[ti].Clips = append(doc.Tracks[ti].Clips, Clip{
			ID: nextID(used, "clip"), Src: c.Src, At: c.Start, In: c.In, For: c.Duration,
		})
		if end := c.Start + c.Duration; end > span {
			span = end
		}
	}
	msg := fmt.Sprintf("auto_edit placed %d clip(s) on %s over %.2fs", len(plan.Clips), trackID, span)
	if plan.Skipped > 0 {
		msg += fmt.Sprintf(", dropping %d cut point(s) closer than %vs", plan.Skipped, trimFloat(minClip))
	}
	if plan.Shortened > 0 {
		msg += fmt.Sprintf(", shortening %d clip(s) to fit the source", plan.Shortened)
	}
	*notes = append(*notes, msg+".")
	return nil
}

func opDetachAudio(doc *Document, op Op, notes *[]string) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	if doc.Tracks[ti].Kind == "audio" {
		return fmt.Errorf("clip %s is already a sound clip", id)
	}
	clip := doc.Tracks[ti].Clips[ci]
	for _, track := range doc.Tracks {
		if track.Kind != "audio" {
			continue
		}
		for _, c := range track.Clips {
			if c.Src == clip.Src && c.At == clip.At && c.In == clip.In && c.For == clip.For {
				return fmt.Errorf("clip %s is already detached onto sound track %s", id, track.ID)
			}
		}
	}
	ati := clipTrack(doc, "audio")
	if ati < 0 {
		ati = insertTrack(doc, Track{ID: nextTrackID(doc, "audio"), Kind: "audio"})
	}
	clip = doc.Tracks[ti].Clips[ci]
	detached := Clip{Src: clip.Src, At: clip.At, In: clip.In, For: clip.For}
	if len(clip.Takes) > 0 {
		detached.Takes = append([]string(nil), clip.Takes...)
	}
	if clip.Generation != nil {
		gen := map[string]any{}
		for k, v := range clip.Generation {
			gen[k] = v
		}
		detached.Generation = gen
	}
	if clip.Volume != nil {
		v := *clip.Volume
		detached.Volume = &v
	}
	if clip.Fade != nil {
		f := *clip.Fade
		detached.Fade = &f
	}
	if len(clip.Automation) > 0 {
		detached.Automation = append([]VolumePoint(nil), clip.Automation...)
	}
	if clip.Ducking != nil {
		d := *clip.Ducking
		detached.Ducking = &d
	}
	used := usedClipIDs(doc)
	detached.ID = nextID(used, "clip")
	doc.Tracks[ati].Clips = append(doc.Tracks[ati].Clips, detached)
	doc.Tracks[ti].Clips[ci].Muted = true
	*notes = append(*notes, fmt.Sprintf("clip %s: sound detached to %s as %s", id, doc.Tracks[ati].ID, detached.ID))
	return nil
}

// ------------------------------------------------------------ clip animation

var clipAnimationPresets = map[string]bool{
	"fade-in": true, "fade-out": true, "fade": true, "slide-up": true, "slide-down": true,
	"slide-left": true, "slide-right": true, "scale-in": true, "slow-zoom": true,
}

func clipBaseTransform(clip Clip) map[string]any {
	base := map[string]any{"x": 0.0, "y": 0.0, "scale": 1.0, "rotation": 0.0, "radius": 0.0}
	for k, v := range clip.Transform {
		base[k] = v
	}
	return base
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func animFrame(time float64, transform map[string]any, opacity *float64, easing string) map[string]any {
	frame := map[string]any{"time": math.Max(0, time), "transform": copyMap(transform)}
	if opacity != nil {
		frame["opacity"] = clampF(*opacity, 0, 1)
	}
	if easing != "" && easing != "linear" {
		frame["easing"] = easing
	}
	return frame
}

func tidyFrames(frames []map[string]any) []map[string]any {
	byTime := map[float64]map[string]any{}
	for _, f := range frames {
		key := math.Round(toFloat(f["time"])*1e6) / 1e6
		byTime[key] = f
	}
	out := make([]map[string]any, 0, len(byTime))
	for _, f := range byTime {
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return toFloat(out[i]["time"]) < toFloat(out[j]["time"]) })
	return out
}

func fptr(v float64) *float64 { return &v }

func clipAnimationKeyframes(clip Clip, preset string, inDurationOpt, outDurationOpt, distanceOpt *float64, easingOpt string) []map[string]any {
	duration := math.Max(0, clip.For)
	if !(duration > 0) {
		return nil
	}
	base := clipBaseTransform(clip)
	opacity := 1.0
	if clip.Opacity != nil {
		opacity = clampF(*clip.Opacity, 0, 1)
	}
	defaultIn := math.Min(0.5, math.Max(0.05, duration/3))
	defaultOut := math.Min(0.4, math.Max(0.05, duration/3))
	inDuration := defaultIn
	if inDurationOpt != nil {
		inDuration = clampF(*inDurationOpt, 0.01, duration)
	}
	outDuration := defaultOut
	if outDurationOpt != nil {
		outDuration = clampF(*outDurationOpt, 0.01, duration)
	}
	distance := 0.08
	if distanceOpt != nil {
		distance = clampF(*distanceOpt, 0, 1)
	}
	easeIn := "ease-out"
	easeOut := "ease-in"
	if easingOpt != "" {
		easeIn, easeOut = easingOpt, easingOpt
	}
	switch preset {
	case "fade-in":
		return tidyFrames([]map[string]any{
			animFrame(0, base, fptr(0), ""),
			animFrame(math.Min(inDuration, duration), base, fptr(opacity), easeIn),
		})
	case "fade-out":
		start := duration - outDuration
		frames := []map[string]any{animFrame(0, base, fptr(opacity), "")}
		if start > 1e-6 {
			frames = append(frames, animFrame(start, base, fptr(opacity), ""))
		}
		frames = append(frames, animFrame(duration, base, fptr(0), easeOut))
		return tidyFrames(frames)
	case "fade":
		if inDuration+outDuration > duration {
			scale := duration / (inDuration + outDuration)
			inDuration *= scale
			outDuration *= scale
		}
		leave := duration - outDuration
		frames := []map[string]any{
			animFrame(0, base, fptr(0), ""),
			animFrame(inDuration, base, fptr(opacity), easeIn),
			animFrame(duration, base, fptr(0), easeOut),
		}
		if leave > inDuration+1e-6 {
			frames = append(frames, animFrame(leave, base, fptr(opacity), ""))
		}
		return tidyFrames(frames)
	case "slide-up":
		t := copyMap(base)
		t["y"] = clampF(toFloat(base["y"])+distance, -1, 1)
		return tidyFrames([]map[string]any{
			animFrame(0, t, nil, ""),
			animFrame(math.Min(inDuration, duration), base, nil, easeIn),
		})
	case "slide-down":
		t := copyMap(base)
		t["y"] = clampF(toFloat(base["y"])-distance, -1, 1)
		return tidyFrames([]map[string]any{
			animFrame(0, t, nil, ""),
			animFrame(math.Min(inDuration, duration), base, nil, easeIn),
		})
	case "slide-left":
		t := copyMap(base)
		t["x"] = clampF(toFloat(base["x"])+distance, -1, 1)
		return tidyFrames([]map[string]any{
			animFrame(0, t, nil, ""),
			animFrame(math.Min(inDuration, duration), base, nil, easeIn),
		})
	case "slide-right":
		t := copyMap(base)
		t["x"] = clampF(toFloat(base["x"])-distance, -1, 1)
		return tidyFrames([]map[string]any{
			animFrame(0, t, nil, ""),
			animFrame(math.Min(inDuration, duration), base, nil, easeIn),
		})
	case "scale-in":
		t := copyMap(base)
		t["scale"] = clampF(toFloat(base["scale"])*0.85, 0.05, 4)
		return tidyFrames([]map[string]any{
			animFrame(0, t, fptr(0), ""),
			animFrame(math.Min(inDuration, duration), base, fptr(opacity), easeIn),
		})
	case "slow-zoom":
		t := copyMap(base)
		t["scale"] = clampF(toFloat(base["scale"])*1.08, 0.05, 4)
		return tidyFrames([]map[string]any{
			animFrame(0, base, nil, ""),
			animFrame(duration, t, nil, ""),
		})
	}
	return nil
}

func easeKeyframeFraction(easing string, progress float64) float64 {
	at := math.Min(1, math.Max(0, progress))
	switch easing {
	case "ease-in":
		return at * at
	case "ease-out":
		return 1 - (1-at)*(1-at)
	case "ease-in-out":
		if at < 0.5 {
			return 2 * at * at
		}
		return 1 - math.Pow(-2*at+2, 2)/2
	default:
		return at
	}
}

func frameTransformOf(frame map[string]any) map[string]any {
	tr := map[string]any{"x": 0.0, "y": 0.0, "scale": 1.0, "rotation": 0.0, "radius": 0.0}
	if raw, ok := frame["transform"].(map[string]any); ok {
		for _, key := range []string{"x", "y", "scale", "rotation", "radius"} {
			if v, ok := raw[key]; ok {
				tr[key] = toFloat(v)
			}
		}
		if flip, ok := raw["flipX"].(bool); ok && flip {
			tr["flipX"] = true
		}
		return tr
	}
	for _, key := range []string{"x", "y", "scale", "rotation", "radius"} {
		if v, ok := frame[key]; ok {
			tr[key] = toFloat(v)
		}
	}
	if flip, ok := frame["flipX"].(bool); ok && flip {
		tr["flipX"] = true
	}
	return tr
}

func frameOpacityOf(frame map[string]any) (float64, bool) {
	v, ok := frame["opacity"]
	if !ok || v == nil {
		return 0, false
	}
	if _, ok := toNumber(v); !ok {
		return 0, false
	}
	return clampF(toFloat(v), 0, 1), true
}

// clipVisualAtGo is the placement a clip shows at a clip-local moment: its
// static transform/opacity, or the keyframes interpolated and held at the ends.
func clipVisualAtGo(clip Clip, local float64) (map[string]any, float64, bool) {
	frames := clip.Keyframes
	if len(frames) == 0 {
		tr := clipBaseTransform(clip)
		if clip.Opacity != nil {
			return tr, clampF(*clip.Opacity, 0, 1), true
		}
		return tr, 1, false
	}
	at := math.Min(math.Max(0, local), math.Max(0, clip.For))
	first := frames[0]
	last := frames[len(frames)-1]
	if at <= toFloat(first["time"]) {
		op, has := frameOpacityOf(first)
		return frameTransformOf(first), op, has
	}
	if at >= toFloat(last["time"]) {
		op, has := frameOpacityOf(last)
		return frameTransformOf(last), op, has
	}
	before, after := first, last
	for i := 1; i < len(frames); i++ {
		if toFloat(frames[i]["time"]) >= at {
			before = frames[i-1]
			after = frames[i]
			break
		}
	}
	from := toFloat(before["time"])
	to := toFloat(after["time"])
	span := to - from
	progress := 0.0
	if span > 0 {
		progress = (at - from) / span
	}
	easing, _ := after["easing"].(string)
	progress = easeKeyframeFraction(easing, progress)
	bt, at2 := frameTransformOf(before), frameTransformOf(after)
	mix := func(key string) float64 {
		return toFloat(bt[key]) + (toFloat(at2[key])-toFloat(bt[key]))*progress
	}
	transform := map[string]any{
		"x": mix("x"), "y": mix("y"), "scale": mix("scale"), "rotation": mix("rotation"), "radius": mix("radius"),
	}
	var flipX bool
	if progress < 0.5 {
		flipX, _ = bt["flipX"].(bool)
	} else {
		flipX, _ = at2["flipX"].(bool)
	}
	if flipX {
		transform["flipX"] = true
	}
	beforeOp, beforeHas := frameOpacityOf(before)
	afterOp, afterHas := frameOpacityOf(after)
	if !beforeHas && !afterHas {
		return transform, 1, false
	}
	if !beforeHas {
		beforeOp = 1
	}
	if !afterHas {
		afterOp = 1
	}
	return transform, beforeOp + (afterOp-beforeOp)*progress, true
}

// layerAnimationFrames composes a preset onto an existing keyframed performance:
// every existing moment survives, and the preset's own channels (opacity for
// fades, position/scale for slides and zooms) add/multiply onto what is there.
func layerAnimationFrames(clip Clip, preset string, inDur, outDur, distance *float64, easing string) []map[string]any {
	existing := clip.Keyframes
	baseline := Clip{For: clip.For}
	presetFrames := clipAnimationKeyframes(baseline, preset, inDur, outDur, distance, easing)
	if len(presetFrames) == 0 {
		return existing
	}
	keyOf := func(t float64) float64 { return math.Round(t*1e6) / 1e6 }
	existingByTime := map[float64]map[string]any{}
	for _, entry := range existing {
		existingByTime[keyOf(toFloat(entry["time"]))] = entry
	}
	presetByTime := map[float64]map[string]any{}
	for _, entry := range presetFrames {
		presetByTime[keyOf(toFloat(entry["time"]))] = entry
	}
	timesSet := map[float64]bool{}
	for _, entry := range existing {
		timesSet[keyOf(toFloat(entry["time"]))] = true
	}
	for _, entry := range presetFrames {
		timesSet[keyOf(toFloat(entry["time"]))] = true
	}
	times := make([]float64, 0, len(timesSet))
	for key := range timesSet {
		times = append(times, key)
	}
	sort.Float64s(times)
	existingClip := clip
	presetClip := baseline
	presetClip.Keyframes = presetFrames
	animatesOpacity := false
	for _, entry := range presetFrames {
		if _, ok := entry["opacity"]; ok {
			animatesOpacity = true
			break
		}
	}
	merged := make([]map[string]any, 0, len(times))
	for _, time := range times {
		key := keyOf(time)
		baseTr, baseOp, baseHasOp := clipVisualAtGo(existingClip, time)
		envTr, envOp, envHasOp := clipVisualAtGo(presetClip, time)
		factor := 1.0
		if envHasOp {
			factor = envOp
		}
		transform := map[string]any{
			"x":        toFloat(baseTr["x"]) + toFloat(envTr["x"]),
			"y":        toFloat(baseTr["y"]) + toFloat(envTr["y"]),
			"scale":    toFloat(baseTr["scale"]) * toFloat(envTr["scale"]),
			"rotation": toFloat(baseTr["rotation"]) + toFloat(envTr["rotation"]),
			"radius":   toFloat(baseTr["radius"]) + toFloat(envTr["radius"]),
		}
		if flip, _ := baseTr["flipX"].(bool); flip {
			transform["flipX"] = true
		}
		var opacity *float64
		if animatesOpacity || baseHasOp || factor != 1 {
			baseValue := 1.0
			if baseHasOp {
				baseValue = baseOp
			}
			opacity = fptr(baseValue * factor)
		}
		easingName := ""
		if frame, ok := existingByTime[key]; ok {
			if e, ok := frame["easing"].(string); ok {
				easingName = e
			}
		}
		if easingName == "" {
			if frame, ok := presetByTime[key]; ok {
				if e, ok := frame["easing"].(string); ok {
					easingName = e
				}
			}
		}
		merged = append(merged, animFrame(time, transform, opacity, easingName))
	}
	return tidyFrames(merged)
}

func opSetClipAnimation(doc *Document, op Op) error {
	id := opID(op)
	ti, ci, err := findClip(doc, id)
	if err != nil {
		return err
	}
	preset := ""
	if s, ok := opString(op, "preset"); ok {
		preset = s
	}
	if v, present := op["preset"]; present && v == nil {
		preset = ""
	}
	if clear, ok := opBool(op, "clear"); ok && clear {
		preset = ""
	}
	if preset == "" || preset == "none" {
		doc.Tracks[ti].Clips[ci].Keyframes = nil
		return nil
	}
	if !clipAnimationPresets[preset] {
		return fmt.Errorf("set_clip_animation.preset must be one of: none, fade-in, fade-out, fade, slide-up, slide-down, slide-left, slide-right, scale-in, slow-zoom")
	}
	var inDur, outDur, distance *float64
	for key, dest := range map[string]**float64{"inDuration": &inDur, "outDuration": &outDur, "distance": &distance} {
		if v, ok := opFloat(op, key); ok {
			if v < 0 {
				return fmt.Errorf("set_clip_animation.%s must be a number >= 0", key)
			}
			f := v
			*dest = &f
		}
	}
	easing := ""
	if e, ok := opString(op, "easing"); ok {
		if !easingNames[e] {
			return errors.New("set_clip_animation.easing must be linear, ease-in, ease-out or ease-in-out")
		}
		easing = e
	}
	replaceExisting, _ := opBool(op, "replaceExisting")
	clip := doc.Tracks[ti].Clips[ci]
	var frames []map[string]any
	if len(clip.Keyframes) > 0 && !replaceExisting {
		frames = layerAnimationFrames(clip, preset, inDur, outDur, distance, easing)
	} else {
		frames = clipAnimationKeyframes(clip, preset, inDur, outDur, distance, easing)
	}
	if len(frames) == 0 {
		return nil
	}
	doc.Tracks[ti].Clips[ci].Keyframes = frames
	return nil
}

func opSetOverlayFrame(doc *Document, op Op) error {
	id := opID(op)
	ti, oi, err := findOverlay(doc, id)
	if err != nil {
		return err
	}
	ov := &doc.Tracks[ti].Overlays[oi]
	if clear, ok := opBool(op, "clear"); ok && clear {
		ov.Frame = nil
		return nil
	}
	width := 6.0
	if v, ok := opFloat(op, "width"); ok {
		if v < 0 {
			return errors.New("set_overlay_frame.width must be a number of pixels >= 0")
		}
		width = v
	}
	radius := 0.0
	if v, ok := opFloat(op, "radius"); ok {
		if v < 0 {
			return errors.New("set_overlay_frame.radius must be a number >= 0")
		}
		radius = v
	}
	color := "#ffffff"
	if c, ok := opString(op, "color"); ok {
		color = c
	}
	if ov.Kind != "media" || width <= 0 {
		ov.Frame = nil
		return nil
	}
	ov.Frame = map[string]any{"width": width, "color": color, "radius": radius}
	return nil
}
