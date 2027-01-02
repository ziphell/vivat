package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const timelineUsage = `target: <dir|index.tlml.html>, project/timeline, a unique timeline id/name, or a project name (its default timeline); timelines live inside projects in $VIVAT_HOME/projects (see "vivat project list")
   or: --project <name> --timeline <id|name>
usage: vivat timeline create <name> [--name N] [--width 1920] [--height 1080] [--fps 30] [--json]
         (creates a single-timeline project named <name> whose timeline is also named <name>; --name overrides the timeline name)
       vivat timeline create --project <name> [--name N] [--width 1920] [--height 1080] [--fps 30] [--json]
       vivat timeline state <dir|index.tlml.html> [--track <id|index>] [--kind <track-kind>] [--from S] [--to S] [--limit N] [--no-text] [--json]
       vivat timeline read <dir|index.tlml.html> <id> [--json]
       vivat timeline grep <dir|index.tlml.html> <pattern> [--what clip|overlay|marker|track] [--case-sensitive] [--limit N] [--json]
       vivat timeline at <dir|index.tlml.html> <seconds> [--json]
       vivat timeline refs <dir|index.tlml.html> <id|asset|src> [--json]
       vivat timeline apply <dir|index.tlml.html> --ops <json|@file> [--expected-revision N] [--label L] [--dry-run] [--json]
       vivat timeline snapshot <dir|index.tlml.html> [--at <seconds> | --clip <id> [--edge first|last]] [--out frame.jpg] [--max-edge N] [--transparent] [--format jpeg|png|webp] [--save] [--no-save] [--json]
       vivat timeline storyboard <dir|index.tlml.html> [--at t1,t2,...] [--every 1] [--from 0] [--to D] [--offset 0] [--columns 4] [--tile-width 320] [--format png|jpeg] [--out sheet.png|sheet.jpg] [--save] [--no-save] [--json]
       vivat timeline analyze <dir|index.tlml.html> [--from S] [--to S] [--fps N] [--max-samples N] [--max-edge N] [--threshold R] [--json]
       vivat timeline export <dir|index.tlml.html> [--container mp4|webm|mp3|gif|webp] [--preset project|vertical|vertical-lite|square|landscape|sticker|sticker-small] [--width W --height H --fps N --bitrate KBPS] [--from S --to S] [--quality high] [--loudness LUFS] [--audio-only] [--transparent] [--out film.mp4] [--save] [--no-save] [--timeout 30m] [--json]
       vivat timeline bake <dir|index.tlml.html> [--out baked.mp4] [--name <new timeline dir>] [--from S --to S] [--timeout 30m] [--json]
       vivat timeline srt import <dir|index.tlml.html> <file.srt|asset:<id>|-> [--offset 0] [--replace] [--preset subtitle] [--expected-revision N] [--dry-run] [--json]
       vivat timeline srt export <dir|index.tlml.html> [--out subs.srt] [--json]
       vivat timeline check <dir|index.tlml.html> [--render [--from S] [--to S] [--every S] [--at t1,t2,...] [--samples N]] [--json]
       vivat timeline vocabulary [--json]
       vivat timeline preview <dir|index.tlml.html> [--port N] [--background] [--ttl 1h] [--json]
       vivat timeline probe <file> [--json]
       vivat timeline beats --src <file> | <dir|index.tlml.html> --clip <id> [--json]
       vivat timeline loudness --src <file> [--target <LUFS>] [--json]
       vivat timeline templates [--category <c>] [--json]
       vivat timeline fonts [dir] [--json]
       vivat timeline fcpxml <dir|index.tlml.html> [--out cut.fcpxml] [--json]
       vivat timeline jianying <dir> [--flavor jianying|capcut] [--name <draft>] [--out <draft dir> | --install] [--json]
       vivat timeline jianying-otio <dir> [--out cut.otioz] [--name <name>] [--cover <image>] [--json]
       vivat timeline components [dir] [--json]
       vivat timeline subtitles <dir|index.tlml.html> [--track <caption track id>] [--out subs.srt] [--json]

Run "vivat timeline <command> --help" for the flags of a single command.
Sampling: storyboard supports up to 100 frames; --at 0.5,3,5.5 sets exact times, --every/--from/--to/--offset controls the grid; check --render samples 6 frames across the whole timeline by default (plus motion probes). --out extension (.png/.jpg/.jpeg) selects storyboard encoding (--format overrides).`

var timelineSimpleHelp = map[string]string{
	"state": `usage: vivat timeline state <dir|index.tlml.html> [--track <id|index>] [--kind <track-kind>] [--from S] [--to S] [--limit N] [--no-text] [--json]

prints the timeline summary: size/fps/revision/duration, one row per track, then every clip
(id/src/at/in/for/track/volume/fade/audioTransition) and overlay (id/kind/text/at/for/track).
Filters narrow the clip/overlay rows for long timelines; the tracks index stays complete:
  --track <id|index>   only rows of that track
  --kind <k>           only rows of tracks of that kind (video|audio|image|caption|text|graphics)
  --from S --to S      only rows overlapping the [from, to) window in seconds
  --limit N            cap clip rows and overlay rows (counts and truncated flags report the rest)
  --no-text            omit overlay text bodies (read captions with subtitles / srt export / grep)
Details state leaves out (transform, effect, keyframes, style, box, animation, …) live in
«vivat timeline read <id>»; use «timeline at <t>» for what plays at a time and «timeline refs»
for where an asset / source is used.`,
	"vocabulary": `usage: vivat timeline vocabulary [--json]

List TLML vocabulary (track kinds, transitions, ops, command catalog).
`,
	"probe": `usage: vivat timeline probe <file> [--json]

Read media container metadata (duration, size, fps, codec, sound).
`,
	"templates": `usage: vivat timeline templates [--category <c>] [--json]

List text overlay templates.
`,
	"fonts": `usage: vivat timeline fonts [dir] [--json]

Show the safe font catalog and project font files.
`,
	"components": `usage: vivat timeline components [dir] [--json]

List motion components (built-in + project + installed plugins) with manifests and default boxes.
`,
	"subtitles": `usage: vivat timeline subtitles <dir|index.tlml.html> [--track <caption track id>] [--out subs.srt] [--json]

Export caption cues as SRT.
`,
}

func cmdTimeline(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, timelineUsage)
		return ExitUsage
	}
	// create adds a new timeline (auto-creating a single-timeline project when no --project is
	// given), so --project/--timeline are the new timeline's coordinates rather than a lookup.
	switch args[0] {
	case "create", "new", "init":
		return timelineCreate(e, args[1:])
	}
	rest, resolvedPath, rerr := extractProjectTimelineFlags(args)
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		if errors.Is(rerr, project.ErrInvalid) {
			return ExitUsage
		}
		return ExitError
	}
	args = rest
	if len(args) == 0 {
		fmt.Fprintln(e.err, timelineUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help":
		fmt.Fprintln(e.out, timelineUsage)
		return ExitOK
	case "help":
		if len(args) == 1 {
			fmt.Fprintln(e.out, timelineUsage)
			return ExitOK
		}
		if text, ok := timelineSimpleHelp[args[1]]; ok {
			fmt.Fprint(e.out, text)
			return ExitOK
		}
		return cmdTimeline(e, append([]string{args[1]}, append(args[2:], "--help")...))
	}
	if resolvedPath != "" {
		switch args[0] {
		case "vocabulary", "vocab", "probe", "templates", "template":
			fmt.Fprintln(e.err, "timeline", args[0], "does not accept --project/--timeline")
			return ExitUsage
		}
	}
	sub := args[0]
	subArgs := args[1:]
	if len(subArgs) > 0 && subArgs[0] == "help" {
		subArgs[0] = "--help"
	}
	if len(subArgs) == 1 && subArgs[0] == "--help" {
		if text, ok := timelineSimpleHelp[sub]; ok {
			fmt.Fprint(e.out, text)
			return ExitOK
		}
	}
	if resolvedPath != "" {
		subArgs = injectTimelinePath(sub, subArgs, resolvedPath)
	} else if idx := timelinePositionalTargetIndex(sub, subArgs); idx >= 0 {
		target := strings.TrimSpace(subArgs[idx])
		if target != "" && !strings.HasPrefix(target, "-") {
			if _, _, serr := timeline.ResolveSource(target); serr != nil && !looksLikeTimelinePath(target) {
				resolved, rerr := project.ResolveTimelineSpec(target)
				if rerr != nil {
					if errors.Is(rerr, project.ErrInvalid) {
						fmt.Fprintln(e.err, rerr)
						return projectExitFor(rerr)
					}
					// Not a project-store name: leave it to the subcommand (it may validate flags first or
					// report the missing path itself).
				} else {
					subArgs[idx] = resolved.SourcePath()
				}
			}
		}
	}
	switch sub {
	case "create", "new", "init":
		return timelineCreate(e, subArgs)
	case "state":
		return timelineState(e, subArgs)
	case "read", "cat":
		return timelineRead(e, subArgs)
	case "grep", "find":
		return timelineGrep(e, subArgs)
	case "at":
		return timelineAt(e, subArgs)
	case "refs", "ref":
		return timelineRefs(e, subArgs)
	case "apply":
		return timelineApply(e, subArgs)
	case "storyboard", "sheet":
		return timelineStoryboard(e, subArgs)
	case "analyze":
		return timelineAnalyze(e, subArgs)
	case "export", "render":
		return timelineExport(e, subArgs)
	case "bake":
		return timelineBake(e, subArgs)
	case "snapshot", "shot", "poster":
		return timelineSnapshot(e, subArgs)
	case "srt", "subtitle":
		return timelineSRT(e, subArgs)
	case "subtitles":
		return timelineSRTExport(e, subArgs)
	case "check", "validate":
		return timelineCheck(e, subArgs)
	case "vocabulary", "vocab":
		return timelineVocabulary(e, subArgs)
	case "preview":
		return timelinePreview(e, subArgs)
	case "probe":
		return timelineProbe(e, subArgs)
	case "beats":
		return timelineBeats(e, subArgs)
	case "loudness":
		return timelineLoudness(e, subArgs)
	case "templates", "template":
		return timelineTemplates(e, subArgs)
	case "fonts", "font":
		return timelineFonts(e, subArgs)
	case "fcpxml":
		return timelineFcpxml(e, subArgs)
	case "jianying":
		return timelineJianying(e, subArgs)
	case "jianying-otio", "jianying_otio":
		return timelineJianyingOtio(e, subArgs)
	case "components", "component":
		return timelineComponents(e, subArgs)
	default:
		fmt.Fprintf(e.err, "unknown timeline subcommand %q", sub)
		fmt.Fprintln(e.err)
		fmt.Fprintln(e.err, timelineUsage)
		return ExitUsage
	}
}

func timelineCreate(e *env, args []string) int {
	fs := newFlagSet("timeline create")
	projectFlag := fs.String("project", "", "add the timeline to this existing project name/id")
	timelineName := fs.String("name", "", "timeline name (with --project: default next unused 时间线 NN; without --project: default = <name>, the auto-created project's initial timeline)")
	width := fs.Int("width", 1920, "frame width in pixels")
	height := fs.Int("height", 1080, "frame height in pixels")
	fps := fs.Float64("fps", 30, "frames per second")
	asJSON := fs.Bool("json", false, "JSON output")
	usage := "usage: vivat timeline create <name> [--name N] [--width 1920] [--height 1080] [--fps 30] [--json]\n         (project and its initial timeline are both named <name>; --name overrides the timeline name)\n       vivat timeline create --project <name> [--name N] [--width 1920] [--height 1080] [--fps 30] [--json]"
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	projectRef := strings.TrimSpace(*projectFlag)
	name := ""
	if len(rest) == 1 {
		name = strings.TrimSpace(rest[0])
	}
	if len(rest) > 1 || (projectRef != "" && name != "") {
		fmt.Fprintln(e.err, usage)
		return ExitUsage
	}
	opts := project.CreateOptions{Width: *width, Height: *height, FPS: *fps}
	if projectRef != "" {
		p, perr := project.ResolveStoredProject(projectRef)
		if perr != nil {
			fmt.Fprintln(e.err, perr)
			return projectExitFor(perr)
		}
		info, cerr := project.CreateTimeline(p.Root, *timelineName, opts)
		if cerr != nil {
			fmt.Fprintln(e.err, cerr)
			return projectExitFor(cerr)
		}
		if _, rerr := timeline.WriteRuntimeFile(info.Dir); rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		return writeTimelineCreate(e, p, info, false, *asJSON)
	}
	if name == "" {
		fmt.Fprintln(e.err, usage)
		return ExitUsage
	}
	// A timeline created on its own becomes a single-timeline project: both the project
	// and its initial timeline take the given name (--name overrides the timeline name).
	if existing, rerr := project.ResolveTimelineSpec(name); rerr == nil {
		fmt.Fprintf(e.err, "a timeline or project named %q already exists (%s at %s); pick another name, or add a timeline with: vivat timeline create --project <name> --name \"<name>\"\n",
			name, existing.Qualified(), existing.SourcePath())
		return ExitError
	} else if !errors.Is(rerr, project.ErrNotFound) {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	p, perr := project.CreateNamed(name, opts)
	if perr != nil {
		fmt.Fprintln(e.err, perr)
		return projectExitFor(perr)
	}
	info, ok := p.TimelineInfo(p.DefaultTimelineID())
	if !ok {
		fmt.Fprintln(e.err, "created project has no default timeline")
		return ExitError
	}
	if t := strings.TrimSpace(*timelineName); t != "" {
		renamed, rerr := project.RenameTimeline(p.Root, info.ID, t)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return projectExitFor(rerr)
		}
		info = renamed
	} else if strings.TrimSpace(info.Name) != name {
		// The auto-created project's initial timeline is named after the timeline name given
		// on the command line (timeline create 色卡变装 → project 色卡变装 with timeline 色卡变装).
		if renamed, rerr := project.RenameTimeline(p.Root, info.ID, name); rerr == nil {
			info = renamed
		}
	}
	if _, rerr := timeline.WriteRuntimeFile(info.Dir); rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	return writeTimelineCreate(e, p, info, true, *asJSON)
}

func writeTimelineCreate(e *env, p *project.Project, info project.TimelineInfo, createdProject bool, asJSON bool) int {
	if asJSON {
		payload := timelineInfoPayload(info)
		payload["project"] = p.Manifest.Name
		payload["projectId"] = filepath.Base(p.Root)
		payload["projectRoot"] = p.Root
		payload["createdProject"] = createdProject
		_ = writeJSON(e.out, "vivat.cli-timeline-create@1", payload)
		return ExitOK
	}
	if createdProject {
		fmt.Fprintf(e.out, "created project %s with timeline %s/%s (%q) at %s (rev %d)\n",
			p.Manifest.Name, p.Manifest.Name, info.ID, info.Name, info.Path, info.Revision)
	} else {
		fmt.Fprintf(e.out, "created timeline %s/%s (%q) at %s (rev %d)\n",
			p.Manifest.Name, info.ID, info.Name, info.Path, info.Revision)
	}
	return ExitOK
}

// timelinePositionalTargetIndex returns where a subcommand expects its timeline target.
func timelinePositionalTargetIndex(sub string, subArgs []string) int {
	switch sub {
	case "state", "apply", "storyboard", "sheet", "analyze", "export", "render", "bake",
		"snapshot", "shot", "poster", "subtitles", "check", "validate", "preview", "fcpxml",
		"jianying", "jianying-otio", "jianying_otio", "read", "grep", "at", "refs", "components", "component":
		if len(subArgs) > 0 {
			return 0
		}
	case "srt", "subtitle":
		if len(subArgs) >= 2 {
			return 1
		}
	case "beats":
		if len(subArgs) >= 1 && !strings.HasPrefix(subArgs[0], "-") {
			return 0
		}
	}
	return -1
}

// looksLikeTimelinePath reports whether an argument should be treated as a filesystem path rather
// than a project-store reference.
func looksLikeTimelinePath(arg string) bool {
	return strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, `\`) ||
		(len(arg) >= 2 && arg[1] == ':') || strings.Contains(arg, `\`)
}

func timelineState(e *env, args []string) int {
	fs := newFlagSet("timeline state")
	track := fs.String("track", "", "only rows of this track (track id or index)")
	kind := fs.String("kind", "", "only rows of tracks of this kind (video|audio|image|caption|text|graphics)")
	from := fs.Float64("from", 0, "only rows overlapping [from, to): window start in seconds")
	to := fs.Float64("to", 0, "only rows starting before this time in seconds (0 = timeline end)")
	limit := fs.Int("limit", 0, "max clip rows and max overlay rows (0 = all)")
	noText := fs.Bool("no-text", false, "omit overlay text bodies (captions/titles)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline state <dir|index.tlml.html> [--track <id|index>] [--kind <track-kind>] [--from S] [--to S] [--limit N] [--no-text] [--json]")
		return ExitUsage
	}
	doc, warnings, err := timeline.Load(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	sum, serr := doc.SummaryWithOptions(timeline.SummaryOptions{
		Track: *track, Kind: *kind, From: *from, To: *to, Limit: *limit, NoText: *noText,
	})
	if serr != nil {
		fmt.Fprintln(e.err, serr)
		return ExitUsage
	}
	if *asJSON {
		payload := map[string]any{}
		raw, _ := json.Marshal(sum)
		_ = json.Unmarshal(raw, &payload)
		payload["capabilities"] = timelineCapabilities()
		payload["warnings"] = warnings
		_ = writeJSON(e.out, "vivat.cli-timeline-state@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "%dx%d @%vfps  duration %.2fs  revision %d\n", sum.Width, sum.Height, sum.FPS, sum.Duration, sum.Revision)
	if sum.Filter != nil {
		var parts []string
		if sum.Filter.Track != "" {
			parts = append(parts, "track="+sum.Filter.Track)
		}
		if sum.Filter.Kind != "" {
			parts = append(parts, "kind="+sum.Filter.Kind)
		}
		if sum.Filter.From > 0 {
			parts = append(parts, fmt.Sprintf("from=%gs", sum.Filter.From))
		}
		if sum.Filter.To > 0 {
			parts = append(parts, fmt.Sprintf("to=%gs", sum.Filter.To))
		}
		if sum.Filter.Limit > 0 {
			parts = append(parts, fmt.Sprintf("limit=%d", sum.Filter.Limit))
		}
		if sum.Filter.NoText {
			parts = append(parts, "no-text")
		}
		fmt.Fprintf(e.out, "  filter: %s · showing %d/%d clips, %d/%d overlays\n",
			strings.Join(parts, " "), len(sum.Clips), sum.ClipsTotal, len(sum.Overlays), sum.OverlaysTotal)
	}
	for ti, t := range sum.Tracks {
		fmt.Fprintf(e.out, "  track %d %-9s clips=%d overlays=%d hidden=%v\n", ti, t.Kind, t.Clips, t.Overlays, t.Hidden)
	}
	for _, c := range sum.Clips {
		line := fmt.Sprintf("    clip %-10s at=%gs for=%gs src=%s", c.ID, c.At, c.For, c.Src)
		if len(c.Transition) > 0 {
			line += "  transition=" + describeTransition(c.Transition)
		}
		if len(c.Effect) > 0 {
			parts := make([]string, 0, len(c.Effect))
			for _, k := range []string{"preset", "key", "outline", "brightness", "contrast", "saturation", "blur", "regions"} {
				if v, ok := c.Effect[k]; ok && v != nil {
					parts = append(parts, k+"="+shortJSONValue(v))
				}
			}
			if len(parts) == 0 {
				parts = append(parts, shortJSONValue(c.Effect))
			}
			line += "  effect=" + strings.Join(parts, ",")
		}
		if len(c.Masks) > 0 {
			line += fmt.Sprintf("  masks=%d", len(c.Masks))
		}
		if len(c.Keyframes) > 0 {
			line += fmt.Sprintf("  keyframes=%d", len(c.Keyframes))
		}
		if c.Speed > 0 && c.Speed != 1 {
			line += fmt.Sprintf("  speed=%g", c.Speed)
		}
		if c.Freeze {
			line += "  frozen"
		}
		if c.Muted {
			line += "  muted"
		}
		fmt.Fprintln(e.out, line)
	}
	for _, o := range sum.Overlays {
		line := fmt.Sprintf("    %s %-10s at=%gs for=%gs", o.Kind, o.ID, o.At, o.For)
		if o.Text != "" {
			line += fmt.Sprintf(" %q", o.Text)
		}
		if o.Box != nil {
			line += fmt.Sprintf(" box=%.3f,%.3f,%.3f,%.3f", o.Box.X, o.Box.Y, o.Box.W, o.Box.H)
		}
		if len(o.Animation) > 0 {
			line += "  animated"
		}
		if len(o.Keyframes) > 0 {
			line += fmt.Sprintf("  keyframes=%d", len(o.Keyframes))
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

// describeTransition renders a clip transition map compactly ("wipe-left 0.3s").
func describeTransition(m map[string]any) string {
	kind, _ := m["kind"].(string)
	if kind == "" {
		return shortJSONValue(m)
	}
	if d, ok := m["duration"]; ok {
		if f, ok := toFloatAny(d); ok {
			return fmt.Sprintf("%s %gs", kind, f)
		}
	}
	return kind
}

// shortJSONValue renders a compact one-line JSON value for state text output.
func shortJSONValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	s := string(b)
	if len(s) > 64 {
		s = s[:61] + "…"
	}
	return s
}

func toFloatAny(v any) (float64, bool) {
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

func timelineCapabilities() []string {
	return []string{
		"create", "state", "apply", "snapshot", "storyboard", "analyze", "export",
		"ops:add_track,remove_track,move_track,set_track,set_track_audio,add_clip,move_clip,trim_clip,split_clip,remove_clip,duplicate_clip,cut_at,ripple_delete,close_gap,remove_gaps,freeze_frame,set_transform,set_opacity,set_crop,set_blend_mode,set_effect,set_keyframes,clear_keyframes,set_mask,clear_mask,set_speed,set_transition,clear_transition,set_audio_transition,clear_audio_transition,set_master_fade,add_overlay,update_overlay,remove_overlay,move_overlay,set_overlay_frame,set_overlay_animation,set_clip_animation,set_audio,set_fade,set_automation,clear_ducking,set_audio_effect,add_subtitles,clear_subtitles,shift_subtitles,replace_subtitle_text,dedupe_subtitles,style_subtitles,add_clip_take,set_clip_take,remove_clip_take,set_generation,add_clip_marker,update_clip_marker,remove_clip_marker,add_marker,rename_marker,remove_marker,rename,set_settings,cut_on_beats,apply_ducking,auto_edit,detach_audio",
	}
}

func timelineApply(e *env, args []string) int {
	fs := newFlagSet("timeline apply")
	opsFlag := fs.String("ops", "", "operations as JSON: an array, {\\\"ops\\\":[...]}, a single op object, or @file")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	label := fs.String("label", "", "a short label for this batch (echoed in the reply)")
	dryRun := fs.Bool("dry-run", false, "print the diff without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*opsFlag) == "" {
		fmt.Fprintln(e.err, "usage: vivat timeline apply <dir|index.tlml.html> --ops <json|@file> [--expected-revision N] [--dry-run] [--json]")
		return ExitUsage
	}
	file, _, err := timeline.ResolveSource(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	info, err := os.Stat(file)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	beforeBytes, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	doc, warnings, err := timeline.ParseTLML(string(beforeBytes))
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	if *expected >= 0 && doc.Revision != *expected {
		fail := func(msg string) int {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", map[string]any{
					"ok": false, "error": msg, "revision": doc.Revision, "expectedRevision": *expected, "path": file,
				})
			} else {
				fmt.Fprintln(e.err, msg)
			}
			return ExitError
		}
		return fail(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *expected))
	}
	raw := strings.TrimSpace(*opsFlag)
	if strings.HasPrefix(raw, "@") {
		path := strings.TrimSpace(strings.TrimPrefix(raw, "@"))
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			fmt.Fprintln(e.err, "read ops file:", rerr)
			return ExitError
		}
		raw = strings.TrimSpace(string(data))
	}
	var ops []timeline.Op
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &ops); err != nil {
			fmt.Fprintln(e.err, "parse ops:", err)
			return ExitUsage
		}
	} else {
		var obj map[string]any
		if err := json.Unmarshal([]byte(raw), &obj); err != nil {
			fmt.Fprintln(e.err, "parse ops:", err)
			return ExitUsage
		}
		if inner, ok := obj["ops"].([]any); ok {
			for _, item := range inner {
				m, ok := item.(map[string]any)
				if !ok {
					fmt.Fprintln(e.err, "parse ops: every element of ops must be an object")
					return ExitUsage
				}
				ops = append(ops, timeline.Op(m))
			}
		} else if _, ok := obj["op"].(string); ok {
			ops = []timeline.Op{timeline.Op(obj)}
		} else {
			fmt.Fprintln(e.err, "parse ops: expected an array of operations, {\"ops\":[...]}, or a single {\"op\":...} object")
			return ExitUsage
		}
	}
	applyOpts, closeHost := timeline.ApplyServices(filepath.Dir(file))
	defer closeHost()
	next, notes, err := timeline.ApplyWithOptions(doc, ops, applyOpts)
	if err == nil {
		next = timeline.QuantizeDocument(next)
	}
	if err != nil {
		msg := err.Error()
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", map[string]any{"ok": false, "error": msg, "revision": doc.Revision, "path": file})
		} else {
			fmt.Fprintln(e.err, "apply failed:", msg)
		}
		return ExitError
	}
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(beforeBytes), after)
	written := false
	if !*dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	created := timeline.CreatedIDsBetween(doc, next)
	if *asJSON {
		payload := map[string]any{
			"ok":               true,
			"path":             file,
			"applied":          len(ops),
			"notes":            notes,
			"previousRevision": doc.Revision,
			"revision":         next.Revision,
			"dryRun":           *dryRun,
			"written":          written,
			"changed":          diff != "",
			"createdIds":       created,
		}
		if diff != "" {
			payload["diff"] = diff
		}
		if strings.TrimSpace(*label) != "" {
			payload["label"] = strings.TrimSpace(*label)
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-apply@1", payload)
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %d op(s): revision %d → %d\n", mode, len(ops), doc.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if created.HasAny() {
		parts := make([]string, 0, 6)
		for _, item := range []struct {
			label string
			ids   []string
		}{
			{"tracks", created.Tracks},
			{"clips", created.Clips},
			{"overlays", created.Overlays},
			{"markers", created.Markers},
			{"masks", created.Masks},
			{"clipMarkers", created.ClipMarkers},
		} {
			if len(item.ids) > 0 {
				parts = append(parts, item.label+"="+strings.Join(item.ids, ","))
			}
		}
		fmt.Fprintf(e.out, "%s create: %s\n", mode, strings.Join(parts, " "))
	}
	if diff != "" {
		fmt.Fprint(e.out, diff)
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}

func timelineStoryboard(e *env, args []string) int {
	fs := newFlagSet("timeline storyboard")
	var start, end float64
	every := fs.Float64("every", 1, "seconds between frames on the grid")
	fs.Float64Var(&start, "start", 0, "first grid time in seconds")
	fs.Float64Var(&start, "from", 0, "alias of --start")
	fs.Float64Var(&end, "end", 0, "exclusive grid end in seconds (0 = document duration)")
	fs.Float64Var(&end, "to", 0, "alias of --end")
	offset := fs.Float64("offset", 0, "seconds added to --start (phase shift for the --every grid)")
	atCSV := fs.String("at", "", "comma-separated exact frame times in seconds (overrides --every/--start/--end/--offset)")
	columns := fs.Int("columns", 4, "grid columns")
	tileWidth := fs.Int("tile-width", 320, "longest edge of each tile in pixels")
	formatFlag := fs.String("format", "", "output image format: png | jpeg (default: from --out extension, else png)")
	allowFontFallback := fs.Bool("allow-font-fallback", false, "draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs")
	out := fs.String("out", "", "write the sheet to this path (.png, .jpg or .jpeg)")
	save := fs.Bool("save", false, "store the rendered sheet in the asset library (default: scratch file only, not added to the library)")
	noSave := fs.Bool("no-save", false, "do not add the rendered sheet to the asset library (default; kept for compatibility)")
	timeout := fs.Duration("timeout", 60*time.Second, "per-frame render timeout")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline storyboard <dir|index.tlml.html> [--at t1,t2,...] [--every 1] [--from 0] [--to D] [--offset 0] [--columns 4] [--tile-width 320] [--format png|jpeg] [--out sheet.png|sheet.jpg] [--save] [--no-save] [--json]")
		return ExitUsage
	}
	usageFail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-storyboard@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	flagSet := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { flagSet[f.Name] = true })
	atTimes, atErr := parseTimeList(*atCSV)
	if atErr != nil {
		return usageFail(atErr.Error())
	}
	if len(atTimes) > 0 {
		for _, k := range []string{"every", "start", "from", "end", "to", "offset"} {
			if flagSet[k] {
				return usageFail("--at cannot be combined with --" + k)
			}
		}
	}
	if len(atTimes) == 0 && *every <= 0 {
		return usageFail("--every must be > 0 seconds (or use --at)")
	}
	if *offset < 0 {
		return usageFail("--offset must be >= 0 seconds")
	}
	format := strings.ToLower(strings.TrimSpace(*formatFlag))
	if format == "jpg" {
		format = "jpeg"
	}
	if format == "" && strings.TrimSpace(*out) != "" {
		switch strings.ToLower(filepath.Ext(*out)) {
		case ".png":
			format = "png"
		case ".jpg", ".jpeg":
			format = "jpeg"
		default:
			return usageFail("--out must end in .png, .jpg or .jpeg (or pass --format png|jpeg)")
		}
	}
	if format == "" {
		format = "png"
	}
	if format != "png" && format != "jpeg" {
		return usageFail("--format must be png or jpeg")
	}
	sbOpts := timeline.StoryboardOptions{
		DocumentPath: rest[0], Every: *every, Start: start, End: end, Offset: *offset, At: atTimes,
		Columns: *columns, TileWidth: *tileWidth, Timeout: *timeout, Format: format,
		AllowFontFallback: *allowFontFallback,
	}
	// Prefer the warm render daemon; any daemon problem falls back to an
	// in-process browser below.
	res, handled, err := renderhost.TryStoryboard(context.Background(), sbOpts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			fmt.Fprintln(e.err, herr)
			return ExitError
		}
		defer host.Close()
		res, err = timeline.Storyboard(context.Background(), host, sbOpts)
	}
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-storyboard@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, "storyboard failed:", err)
		}
		return ExitError
	}
	var asset *assets.Asset
	if *save && !*noSave {
		a, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render", JobID: ""})
		if aerr != nil {
			fmt.Fprintln(e.err, aerr)
			return ExitError
		}
		asset = &a
	}
	outPath := strings.TrimSpace(*out)
	if outPath != "" {
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if asset == nil && outPath == "" {
		dir, derr := config.NewScratchDir("storyboard")
		if derr != nil {
			fmt.Fprintln(e.err, derr)
			return ExitError
		}
		ext := assets.ExtForMime(res.Mime)
		if ext == "" {
			ext = ".png"
		}
		outPath = filepath.Join(dir, "storyboard"+ext)
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok":      true,
			"frames":  len(res.Times),
			"times":   res.Times,
			"columns": res.Columns,
			"width":   res.Width,
			"height":  res.Height,
			"mime":    res.Mime,
			"bytes":   len(res.Image),
			"saved":   asset != nil,
			"asset":   asset,
			"out":     *out,
			"path":    outPath,
			"scratch": asset == nil && strings.TrimSpace(*out) == "",
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-storyboard@1", payload)
		return ExitOK
	}
	var saved string
	switch {
	case asset != nil:
		saved = "asset " + asset.ID
	case strings.TrimSpace(*out) != "":
		saved = "file " + outPath
	default:
		saved = "scratch file " + outPath + " (not in the asset library; --save stores it, --out picks a path)"
	}
	fmt.Fprintf(e.out, "storyboard: %d frames %dx%d %s (%d bytes) → %s\n", len(res.Times), res.Width, res.Height, res.Mime, len(res.Image), saved)
	if *out != "" {
		fmt.Fprintf(e.out, "  out: %s\n", *out)
	}
	for i, t := range res.Times {
		if i%res.Columns == 0 {
			fmt.Fprintf(e.out, "  t=%.2fs", t)
		} else {
			fmt.Fprintf(e.out, " %.2fs", t)
		}
		if i%res.Columns == res.Columns-1 || i == len(res.Times)-1 {
			fmt.Fprintln(e.out)
		}
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	return ExitOK
}

func timelineExport(e *env, args []string) int {
	fs := newFlagSet("timeline export")
	containerFlag := fs.String("container", "", "output container: mp4 | webm | mp3 | gif | webp (default: from --out extension, else mp4)")
	quality := fs.String("quality", "", "encoding quality: low | medium | high | very-high")
	videoBitrate := fs.Int("video-bitrate", 0, "video bitrate in bits per second (overrides quality)")
	presetFlag := fs.String("preset", "project", "delivery preset id, or a comma list for several files: project | vertical | vertical-lite | square | landscape")
	width := fs.Int("width", 0, "output width in pixels (overrides the preset)")
	height := fs.Int("height", 0, "output height in pixels (overrides the preset)")
	fps := fs.Float64("fps", 0, "output frame rate (overrides the preset)")
	bitrate := fs.Float64("bitrate", 0, "video bitrate in kbps (overrides the preset)")
	from := fs.Float64("from", 0, "range export: start time in seconds")
	to := fs.Float64("to", 0, "range export: end time in seconds (default: timeline end)")
	audioOnly := fs.Bool("audio-only", false, "render audio only")
	transparent := fs.Bool("transparent", false, "keep the alpha channel as WebM VP9/VP8 alpha side data (keyed video overlays; WebM only)")
	loudness := fs.Float64("loudness", 0, "integrated loudness target in LUFS for the exported sound (e.g. -14 short video, -16 podcast, -23 broadcast; omitted = as mixed; peak-limited at -1 dBFS)")
	out := fs.String("out", "", "write the exported file to this path only (not added to the asset library unless --save)")
	save := fs.Bool("save", false, "with --out: also store the export in the asset library (without --out the export is stored as an asset by default)")
	noSave := fs.Bool("no-save", false, "do not add the exported file to the asset library (requires --out; kept for compatibility)")
	timeout := fs.Duration("timeout", 30*time.Minute, "whole export timeout")
	allowFontFallback := fs.Bool("allow-font-fallback", false, "draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs")
	background := fs.Bool("background", false, "start the export in the background; use --status / --cancel")
	statusFlag := fs.String("status", "", "show background export job(s): a job id, or all")
	cancelFlag := fs.String("cancel", "", "cancel a background export job by id")
	jobFile := fs.String("job-file", "", "")
	asJSON := fs.Bool("json", false, "JSON output")
	exportArgs := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--status" && (i+1 >= len(args) || strings.HasPrefix(args[i+1], "-")) {
			exportArgs = append(exportArgs, "--status=all")
			continue
		}
		exportArgs = append(exportArgs, args[i])
	}
	rest, err := parseWithLeadingPositional(fs, exportArgs)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if strings.TrimSpace(*cancelFlag) != "" {
		return timelineExportCancel(e, *cancelFlag, *asJSON)
	}
	if strings.TrimSpace(*statusFlag) != "" {
		return timelineExportStatus(e, *statusFlag, *asJSON)
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline export <dir|index.tlml.html> [--container mp4|webm|mp3|gif|webp] [--preset project|vertical|vertical-lite|square|landscape|sticker|sticker-small] [--width W --height H --fps N --bitrate KBPS] [--from S --to S] [--loudness LUFS] [--transparent] [--out film.mp4] [--save] [--no-save] [--background] [--json]\n       vivat timeline export --status [<job id>] [--json] | --cancel <job id>")
		return ExitUsage
	}
	usageErr := func(msg string) int {
		if *jobFile != "" {
			_ = updateExportJobFile(*jobFile, map[string]any{"status": "failed", "error": msg})
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	fail := func(msg string) int {
		if *jobFile != "" {
			_ = updateExportJobFile(*jobFile, map[string]any{"status": "failed", "error": msg})
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, "export failed:", msg)
		}
		return ExitError
	}
	flagSet := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { flagSet[f.Name] = true })
	if *noSave && strings.TrimSpace(*out) == "" {
		return usageErr("--no-save needs --out (there would be nowhere to put the export)")
	}
	container := strings.ToLower(strings.TrimSpace(*containerFlag))
	if container == "" {
		ext := strings.ToLower(filepath.Ext(strings.TrimSpace(*out)))
		switch ext {
		case ".webm":
			container = "webm"
		case ".mp3":
			container = "mp3"
		case ".gif":
			container = "gif"
		case ".webp":
			container = "webp"
		default:
			container = "mp4"
		}
	}
	if container != "mp4" && container != "webm" && container != "mp3" && container != "gif" && container != "webp" {
		return usageErr("--container must be mp4, webm, mp3, gif or webp")
	}
	audioOnlyEffective := *audioOnly || container == "mp3"
	if (container == "gif" || container == "webp") && audioOnlyEffective {
		return usageErr("--container " + container + " renders a picture; drop --audio-only")
	}
	if *transparent && container != "webm" {
		if container == "gif" || container == "webp" {
			return usageErr("--container " + container + " is already transparent — drop --transparent")
		}
		return usageErr("--transparent keeps alpha — export with --container webm (VP9/VP8 alpha); MP4 has no alpha channel")
	}
	if audioOnlyEffective && container == "webm" {
		container = "mp4"
	}
	presetIDs := []string{}
	for _, raw := range strings.Split(*presetFlag, ",") {
		if id := strings.ToLower(strings.TrimSpace(raw)); id != "" {
			presetIDs = append(presetIDs, id)
		}
	}
	if len(presetIDs) == 0 {
		presetIDs = []string{"project"}
	}
	presets := make([]timeline.ExportPreset, 0, len(presetIDs))
	for _, id := range presetIDs {
		preset, ok := timeline.FindExportPreset(id)
		if !ok {
			ids := make([]string, 0)
			for _, p := range timeline.ExportPresets() {
				ids = append(ids, p.ID)
			}
			return usageErr(fmt.Sprintf("unknown --preset %s. Choose one of: %s.", id, strings.Join(ids, ", ")))
		}
		presets = append(presets, preset)
	}
	if audioOnlyEffective && len(presets) > 1 {
		return usageErr("an audio-only render is one file — pass one --preset")
	}
	if len(presets) > 1 && strings.TrimSpace(*out) != "" {
		return usageErr("--out names one file; pass one --preset, or drop --out to get one file per preset")
	}
	if flagSet["width"] && *width < 2 {
		return usageErr("--width must be at least 2 pixels")
	}
	if flagSet["height"] && *height < 2 {
		return usageErr("--height must be at least 2 pixels")
	}
	if flagSet["fps"] && (*fps < 1 || *fps > 240) {
		return usageErr("--fps must be between 1 and 240")
	}
	if flagSet["bitrate"] && *bitrate <= 0 {
		return usageErr("--bitrate is in kbps and must be positive")
	}
	q := strings.ToLower(strings.TrimSpace(*quality))
	if q != "" && q != "low" && q != "medium" && q != "high" && q != "very-high" {
		return usageErr("--quality must be low, medium, high or very-high")
	}
	if flagSet["loudness"] && (math.IsNaN(*loudness) || *loudness < -40 || *loudness > -5) {
		return usageErr("--loudness is an integrated loudness target in LUFS, between -40 and -5 (e.g. -14)")
	}
	var exportRange *timeline.ExportRange
	if flagSet["from"] || flagSet["to"] {
		rangeFrom := *from
		rangeTo := *to
		if !flagSet["to"] {
			if doc, _, lerr := timeline.Load(rest[0]); lerr == nil {
				rangeTo = doc.Duration()
			}
		}
		if rangeFrom < 0 || !(rangeTo > rangeFrom) {
			return usageErr("an export range needs 0 <= --from < --to (seconds)")
		}
		exportRange = &timeline.ExportRange{From: rangeFrom, To: rangeTo}
	}
	if *background {
		forwarded := make([]string, 0, 12)
		if flagSet["width"] {
			forwarded = append(forwarded, "--width", strconv.Itoa(*width))
		}
		if flagSet["height"] {
			forwarded = append(forwarded, "--height", strconv.Itoa(*height))
		}
		if flagSet["fps"] {
			forwarded = append(forwarded, "--fps", strconv.FormatFloat(*fps, 'f', -1, 64))
		}
		if flagSet["bitrate"] {
			forwarded = append(forwarded, "--bitrate", strconv.FormatFloat(*bitrate, 'f', -1, 64))
		}
		if *videoBitrate > 0 {
			forwarded = append(forwarded, "--video-bitrate", strconv.Itoa(*videoBitrate))
		}
		if q != "" {
			forwarded = append(forwarded, "--quality", q)
		}
		if flagSet["loudness"] {
			forwarded = append(forwarded, "--loudness", strconv.FormatFloat(*loudness, 'f', -1, 64))
		}
		if audioOnlyEffective {
			forwarded = append(forwarded, "--audio-only")
		}
		if *transparent {
			forwarded = append(forwarded, "--transparent")
		}
		if exportRange != nil {
			forwarded = append(forwarded, "--from", strconv.FormatFloat(exportRange.From, 'f', -1, 64), "--to", strconv.FormatFloat(exportRange.To, 'f', -1, 64))
		}
		if *timeout > 0 {
			forwarded = append(forwarded, "--timeout", timeout.String())
		}
		if *allowFontFallback {
			forwarded = append(forwarded, "--allow-font-fallback")
		}
		if strings.TrimSpace(*out) != "" {
			forwarded = append(forwarded, "--out", *out)
		}
		if *save {
			forwarded = append(forwarded, "--save")
		}
		if *noSave {
			forwarded = append(forwarded, "--no-save")
		}
		jobs := make([]map[string]any, 0, len(presets))
		for _, preset := range presets {
			job, jerr := launchBackgroundExport(rest[0], preset.ID, container, forwarded, strings.TrimSpace(*out))
			if jerr != nil {
				return fail(jerr.Error())
			}
			jobs = append(jobs, job)
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-export-jobs@1", map[string]any{"ok": true, "count": len(jobs), "jobs": jobs})
			return ExitOK
		}
		for _, job := range jobs {
			fmt.Fprintf(e.out, "export started: job %v (%v → %v, log %v)\n", job["id"], job["preset"], job["container"], job["log"])
		}
		fmt.Fprintln(e.out, "ask `vivat timeline export --status <job id>` for the result")
		return ExitOK
	}
	// The warm render daemon is tried first; a local browser is only started
	// when the daemon is unavailable.
	var localHost *render.Host
	defer func() {
		if localHost != nil {
			localHost.Close()
		}
	}()
	localExport := func(opts timeline.ExportOptions) (*timeline.ExportResult, error) {
		if localHost == nil {
			h, herr := render.New()
			if herr != nil {
				return nil, herr
			}
			localHost = h
		}
		return timeline.Export(context.Background(), localHost, opts)
	}
	type exportOutput struct {
		Preset string                 `json:"preset"`
		Result *timeline.ExportResult `json:"result,omitempty"`
		Asset  *assets.Asset          `json:"asset,omitempty"`
		Out    string                 `json:"out,omitempty"`
	}
	// Background export jobs get progress in their record: the export writes
	// the encode ratio to a progress file (in this process or in the warm
	// daemon) and a poller mirrors it into the job record.
	progressFile := ""
	if jf := strings.TrimSpace(*jobFile); jf != "" {
		progressFile = jf + ".progress"
		if abs, aerr := pathx.Abs(progressFile); aerr == nil {
			progressFile = abs
		}
		defer startExportProgressPoller(jf, progressFile)()
		_ = updateExportJobFile(jf, map[string]any{"stage": "rendering", "progress": 0.0})
	}
	outputs := make([]exportOutput, 0, len(presets))
	for _, preset := range presets {
		settings := preset.Settings
		if flagSet["width"] {
			settings.Width = *width
		}
		if flagSet["height"] {
			settings.Height = *height
		}
		if flagSet["fps"] {
			settings.FPS = *fps
		}
		if flagSet["bitrate"] {
			settings.Bitrate = int(math.Round(*bitrate * 1000))
		}
		if *videoBitrate > 0 {
			settings.Bitrate = *videoBitrate
		}
		if q != "" {
			settings.Quality = q
		}
		if flagSet["loudness"] {
			settings.LoudnessTarget = *loudness
		}
		tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
		if terr != nil {
			return fail(terr.Error())
		}
		exportOpts := timeline.ExportOptions{
			DocumentPath: rest[0], Container: container, Settings: settings,
			Range: exportRange, AudioOnly: audioOnlyEffective, Transparent: *transparent, Timeout: *timeout,
			AllowFontFallback: *allowFontFallback,
			OutFile:           tmpPath, ProgressFile: progressFile,
		}
		res, handled, xerr := renderhost.TryExport(context.Background(), exportOpts)
		if !handled {
			res, xerr = localExport(exportOpts)
		}
		if xerr != nil {
			_ = os.Remove(tmpPath)
			return fail(xerr.Error())
		}
		if strings.TrimSpace(res.Path) == "" {
			res.Path = tmpPath
		}
		outPath := strings.TrimSpace(*out)
		// --out names a destination: write that file only unless --save also asks
		// for a library asset. Without --out the export itself is the library asset.
		fileOnly := *noSave || (outPath != "" && !*save)
		var asset *assets.Asset
		if fileOnly {
			if perr := timeline.PlaceExport(res, outPath); perr != nil {
				_ = os.Remove(tmpPath)
				return fail(perr.Error())
			}
			_ = os.Remove(tmpPath)
		} else {
			// Stream the finished file straight into the asset store (no whole-file
			// read into memory) and copy it to --out when requested.
			a, aerr := timeline.SaveExport(res, outPath, assets.Source{Kind: "render", JobID: ""})
			_ = os.Remove(tmpPath)
			if aerr != nil {
				return fail(aerr.Error())
			}
			asset = &a
		}
		actualOut := ""
		if outPath != "" {
			actualOut = outPath
		}
		outputs = append(outputs, exportOutput{Preset: preset.ID, Result: res, Asset: asset, Out: actualOut})
	}
	if *asJSON {
		if len(outputs) == 1 {
			o := outputs[0]
			payload := map[string]any{
				"ok":        true,
				"preset":    o.Preset,
				"container": o.Result.Container,
				"mime":      o.Result.Mime,
				"bytes":     o.Result.Bytes,
				"chunks":    o.Result.Chunks,
				"duration":  o.Result.Duration,
				"width":     o.Result.Width,
				"height":    o.Result.Height,
				"fps":       o.Result.FPS,
				"saved":     o.Asset != nil,
				"asset":     o.Asset,
				"out":       o.Out,
			}
			if o.Result.Bitrate > 0 {
				payload["bitrate"] = o.Result.Bitrate
			}
			if o.Result.Quality != "" {
				payload["quality"] = o.Result.Quality
			}
			if o.Result.Loudness != nil {
				payload["loudness"] = o.Result.Loudness
			}
			if len(o.Result.Warnings) > 0 {
				payload["warnings"] = o.Result.Warnings
			}
			if exportRange != nil {
				payload["range"] = exportRange
			}
			if *jobFile != "" {
				assetID := ""
				if o.Asset != nil {
					assetID = o.Asset.ID
				}
				resultMap := map[string]any{
					"preset": o.Preset, "assetId": assetID, "out": o.Out, "bytes": o.Result.Bytes,
					"duration": o.Result.Duration, "width": o.Result.Width, "height": o.Result.Height, "fps": o.Result.FPS,
				}
				if o.Result.Loudness != nil {
					resultMap["loudness"] = o.Result.Loudness
				}
				_ = updateExportJobFile(*jobFile, map[string]any{
					"status": "succeeded", "progress": 1.0,
					"result": resultMap,
				})
			}
			_ = writeJSON(e.out, "vivat.cli-timeline-export@1", payload)
			return ExitOK
		}
		list := make([]any, 0, len(outputs))
		for _, o := range outputs {
			entry := map[string]any{
				"preset": o.Preset, "container": o.Result.Container, "mime": o.Result.Mime,
				"bytes": o.Result.Bytes, "chunks": o.Result.Chunks, "duration": o.Result.Duration,
				"width": o.Result.Width, "height": o.Result.Height, "fps": o.Result.FPS,
				"saved": o.Asset != nil, "asset": o.Asset, "out": o.Out,
			}
			if o.Result.Bitrate > 0 {
				entry["bitrate"] = o.Result.Bitrate
			}
			if o.Result.Loudness != nil {
				entry["loudness"] = o.Result.Loudness
			}
			if len(o.Result.Warnings) > 0 {
				entry["warnings"] = o.Result.Warnings
			}
			list = append(list, entry)
		}
		if *jobFile != "" {
			_ = updateExportJobFile(*jobFile, map[string]any{"status": "succeeded", "progress": 1.0, "result": map[string]any{"outputs": list}})
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-export@1", map[string]any{"ok": true, "outputs": list})
		return ExitOK
	}
	if *jobFile != "" {
		results := make([]any, 0, len(outputs))
		for _, o := range outputs {
			assetID := ""
			if o.Asset != nil {
				assetID = o.Asset.ID
			}
			results = append(results, map[string]any{"preset": o.Preset, "assetId": assetID, "out": o.Out, "bytes": o.Result.Bytes})
		}
		_ = updateExportJobFile(*jobFile, map[string]any{"status": "succeeded", "progress": 1.0, "result": map[string]any{"outputs": results}})
	}
	for _, o := range outputs {
		saved := "not saved (--no-save)"
		if o.Asset != nil {
			saved = "asset " + o.Asset.ID
		}
		fmt.Fprintf(e.out, "export %s: %s %s (%d bytes, %d chunks, %dx%d @ %s fps) → %s\n",
			o.Preset, o.Result.Container, o.Result.Mime, o.Result.Bytes, o.Result.Chunks, o.Result.Width, o.Result.Height, trimFloatCLI(o.Result.FPS), saved)
		if l := o.Result.Loudness; l != nil {
			actual := "—"
			if l.IntegratedLufs != nil {
				actual = fmt.Sprintf("%.1f LUFS", *l.IntegratedLufs)
			}
			peak := ""
			if l.SamplePeakDbfs != nil {
				peak = fmt.Sprintf(", peak %.1f dBFS", *l.SamplePeakDbfs)
			}
			if l.TruePeakDbtp != nil {
				peak += fmt.Sprintf(", true peak %+.1f dBTP", *l.TruePeakDbtp)
			}
			if l.Target != 0 {
				fmt.Fprintf(e.out, "  loudness: target %v LUFS, actual %s%s\n", trimFloatCLI(l.Target), actual, peak)
			} else {
				fmt.Fprintf(e.out, "  loudness: measured %s%s\n", actual, peak)
			}
		}
		for _, w := range o.Result.Warnings {
			fmt.Fprintln(e.out, "  warning:", w)
		}
		if o.Out != "" {
			fmt.Fprintf(e.out, "  out: %s\n", o.Out)
		}
	}
	return ExitOK
}

func parseTimeList(raw string) ([]float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]float64, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return nil, fmt.Errorf("empty value in time list %q", raw)
		}
		token = strings.TrimSuffix(token, "s")
		v, err := strconv.ParseFloat(token, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("invalid time %q (use seconds like 0.5 or a comma-separated list)", strings.TrimSpace(part))
		}
		out = append(out, v)
	}
	return out, nil
}

func trimFloatCLI(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// timelineAnalyzeMediaHint points a media file at `recording analyze`: timeline
// analyze reads a timeline source (index.tlml.html), and a video passed by
// mistake would otherwise only say "no <script type="text/tlml"> block found".
func timelineAnalyzeMediaHint(arg string) string {
	path := pathx.Normalize(strings.TrimSpace(arg))
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi", ".mpg", ".mpeg", ".gif", ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg":
		return fmt.Sprintf("timeline analyze reads a timeline source (index.tlml.html), not a media file: %s is a %s file — use `vivat recording analyze %s` (or `vivat recording frames`) instead", path, strings.TrimPrefix(ext, "."), arg)
	case ".html", ".htm":
		return ""
	}
	if data, rerr := os.ReadFile(path); rerr == nil && !strings.Contains(string(data), "text/tlml") {
		return fmt.Sprintf("timeline analyze reads a timeline source (index.tlml.html): %s has no <script type=\"text/tlml\"> block — for a media file use `vivat recording analyze %s`", path, arg)
	}
	return ""
}

func timelineAnalyze(e *env, args []string) int {
	fs := newFlagSet("timeline analyze")
	var from, to float64
	fs.Float64Var(&from, "from", 0, "window start in seconds")
	fs.Float64Var(&to, "to", 0, "window end in seconds (0 = timeline end)")
	fps := fs.Float64("fps", recording.MotionDefaultFPS, "samples per second (0.1..10)")
	maxSamples := fs.Int("max-samples", recording.MotionDefaultMaxSamples, "ceiling on analysed samples (10..1000)")
	maxAlias := fs.Int("max", 0, "alias of --max-samples")
	maxEdge := fs.Int("max-edge", recording.MotionDefaultMaxEdge, "longest edge of each analysed frame (64..1024)")
	threshold := fs.Float64("threshold", recording.MotionDefaultThreshold, "minimum event score to report (0.01..1)")
	timeout := fs.Duration("timeout", 120*time.Second, "overall analysis timeout")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline analyze <dir|index.tlml.html> [--from S] [--to S] [--fps N] [--max-samples N] [--max-edge N] [--threshold R] [--json]")
		return ExitUsage
	}
	samples := *maxSamples
	if *maxAlias > 0 {
		samples = *maxAlias
	}
	if msg := timelineAnalyzeMediaHint(rest[0]); msg != "" {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-analyze@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	opts := recording.MotionOptions{
		FPS: *fps, Start: from, End: to, MaxEdge: *maxEdge, Threshold: *threshold, MaxSamples: samples, Timeout: *timeout,
	}
	// The warm render daemon first (multiple CLI calls share one browser);
	// any daemon problem falls back to an in-process browser below.
	res, handled, err := renderhost.TryTimelineAnalyze(context.Background(), rest[0], opts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			fmt.Fprintln(e.err, herr)
			return ExitError
		}
		defer host.Close()
		res, err = recording.AnalyzeTimeline(context.Background(), host, rest[0], opts)
	}
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-analyze@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, "analyze failed:", err)
		}
		return ExitError
	}
	payload := map[string]any{}
	if data, merr := json.Marshal(res); merr == nil {
		_ = json.Unmarshal(data, &payload)
	}
	payload["ok"] = true
	payload["source"] = rest[0]
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-analyze@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "analyze: %s %.2fs (%dx%d) — %d samples @ %.2f fps, %d cut hint(s), %d peak(s); hints only, verify with frames\n",
		res.Name, float64(res.DurationMs)/1000, res.Picture.Width, res.Picture.Height, res.Samples, res.SampleFPS, len(res.HintCuts), len(res.Peaks))
	for _, ev := range res.Peaks {
		fmt.Fprintf(e.out, "  %.2fs %s score %.2f confidence %.2f%s\n",
			float64(ev.PeakMs)/1000, ev.HeuristicType, ev.Score, ev.Confidence, map[bool]string{true: " (cut hint)", false: ""}[recording.IsCutHint(ev)])
	}
	if res.Note != "" {
		fmt.Fprintln(e.out, "  note:", res.Note)
	}
	if res.SamplingNote != "" {
		fmt.Fprintln(e.out, "  sampling:", res.SamplingNote)
	}
	return ExitOK
}

func timelineSnapshot(e *env, args []string) int {
	fs := newFlagSet("timeline snapshot")
	at := fs.Float64("at", 0, "timeline time in seconds")
	clipFlag := fs.String("clip", "", "sample this clip's first or last frame")
	edge := fs.String("edge", "", "with --clip: first (default) or last")
	out := fs.String("out", "", "write the picture to this path (JPEG; PNG with --transparent)")
	save := fs.Bool("save", false, "store the rendered frame in the asset library (default: scratch file only, not added to the library)")
	maxEdge := fs.Int("max-edge", 0, "cap the longest edge of the picture")
	transparent := fs.Bool("transparent", false, "clear the background to alpha 0 and keep alpha in the output image")
	formatFlag := fs.String("format", "", "output encoding: jpeg, png or webp (default follows --transparent: png, else jpeg)")
	allowFontFallback := fs.Bool("allow-font-fallback", false, "draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs")
	timeout := fs.Duration("timeout", 60*time.Second, "render timeout")
	noSave := fs.Bool("no-save", false, "do not add the rendered frame to the asset library (default; kept for compatibility)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline snapshot <dir|index.tlml.html> [--at <seconds> | --clip <id> [--edge first|last]] [--out frame.jpg] [--max-edge N] [--transparent] [--format jpeg|png|webp] [--save] [--no-save] [--json]")
		return ExitUsage
	}
	failUsage := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitUsage
	}
	edgeChoice := strings.ToLower(strings.TrimSpace(*edge))
	if edgeChoice != "" && strings.TrimSpace(*clipFlag) == "" {
		return failUsage("--edge needs --clip <id>")
	}
	formatFlagValue := strings.ToLower(strings.TrimSpace(*formatFlag))
	if formatFlagValue == "jpg" {
		formatFlagValue = "jpeg"
	}
	switch formatFlagValue {
	case "", "jpeg", "png", "webp":
	default:
		return failUsage("--format must be jpeg, png or webp")
	}
	outExt := strings.ToLower(filepath.Ext(strings.TrimSpace(*out)))
	extFormat := ""
	switch outExt {
	case ".png":
		extFormat = "png"
	case ".webp":
		extFormat = "webp"
	case ".jpg", ".jpeg":
		extFormat = "jpeg"
	}
	format := formatFlagValue
	if format == "" && extFormat != "" {
		format = extFormat
	}
	effectiveFormat := format
	if effectiveFormat == "" && *transparent {
		effectiveFormat = "png"
	}
	if *transparent && effectiveFormat == "jpeg" {
		return failUsage("--transparent keeps alpha — write a PNG or WebP (--format png or webp), not JPEG")
	}
	if formatFlagValue != "" && extFormat != "" && formatFlagValue != extFormat {
		label := "JPEG"
		expected := ".jpg"
		if formatFlagValue == "png" {
			label, expected = "PNG", ".png"
		} else if formatFlagValue == "webp" {
			label, expected = "WebP", ".webp"
		}
		return failUsage("--format " + formatFlagValue + " writes a " + label + " — name the file " + expected + " or omit --out")
	}
	if edgeChoice != "" && edgeChoice != "first" && edgeChoice != "last" {
		return failUsage("--edge must be first or last")
	}
	atSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "at" {
			atSet = true
		}
	})
	if strings.TrimSpace(*clipFlag) != "" && atSet {
		return failUsage("use --at (timeline seconds) or --clip, not both")
	}
	sampleAt := *at
	if clipID := strings.TrimSpace(*clipFlag); clipID != "" {
		doc, _, lerr := timeline.Load(rest[0])
		if lerr != nil {
			fmt.Fprintln(e.err, lerr)
			return ExitError
		}
		var target *timeline.Clip
		for ti := range doc.Tracks {
			for ci := range doc.Tracks[ti].Clips {
				if doc.Tracks[ti].Clips[ci].ID == clipID {
					c := doc.Tracks[ti].Clips[ci]
					target = &c
				}
			}
		}
		if target == nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", map[string]any{"ok": false, "error": "no clip " + clipID + " in this timeline"})
			} else {
				fmt.Fprintf(e.err, "no clip %s in this timeline\n", clipID)
			}
			return ExitError
		}
		fps := doc.FPS
		if fps <= 0 {
			fps = 30
		}
		if edgeChoice == "last" {
			sampleAt = target.At + math.Max(0, target.For-1/fps)
		} else {
			sampleAt = target.At
		}
	}
	snapOpts := timeline.SnapshotOptions{
		DocumentPath: rest[0], At: sampleAt, MaxEdge: *maxEdge, Transparent: *transparent, Format: format, Timeout: *timeout,
		AllowFontFallback: *allowFontFallback,
	}
	// Prefer the warm render daemon; fall back to an in-process browser.
	res, handled, err := renderhost.TrySnapshot(context.Background(), snapOpts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			fmt.Fprintln(e.err, herr)
			return ExitError
		}
		defer host.Close()
		res, err = timeline.Snapshot(context.Background(), host, snapOpts)
	}
	if err != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": err.Error()}
			if res != nil && len(res.Warnings) > 0 {
				payload["warnings"] = res.Warnings
			}
			_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", payload)
		} else {
			fmt.Fprintln(e.err, "snapshot failed:", err)
		}
		return ExitError
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	var asset *assets.Asset
	if *save && !*noSave {
		a, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, mime, assets.Source{Kind: "render", JobID: ""})
		if aerr != nil {
			fmt.Fprintln(e.err, aerr)
			return ExitError
		}
		asset = &a
	}
	outPath := strings.TrimSpace(*out)
	if outPath != "" {
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if asset == nil && outPath == "" {
		dir, derr := config.NewScratchDir("snapshot")
		if derr != nil {
			fmt.Fprintln(e.err, derr)
			return ExitError
		}
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".jpg"
		}
		outPath = filepath.Join(dir, fmt.Sprintf("snapshot-%.2fs%s", res.At, ext))
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok":      true,
			"at":      res.At,
			"width":   res.Width,
			"height":  res.Height,
			"mime":    mime,
			"bytes":   len(res.Image),
			"saved":   asset != nil,
			"asset":   asset,
			"out":     *out,
			"path":    outPath,
			"scratch": asset == nil && strings.TrimSpace(*out) == "",
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-snapshot@1", payload)
		return ExitOK
	}
	var saved string
	switch {
	case asset != nil:
		saved = "asset " + asset.ID
	case strings.TrimSpace(*out) != "":
		saved = "file " + outPath
	default:
		saved = "scratch file " + outPath + " (not in the asset library; --save stores it, --out picks a path)"
	}
	fmt.Fprintf(e.out, "snapshot at %.2fs: %dx%d %s (%d bytes) → %s\n", res.At, res.Width, res.Height, mime, len(res.Image), saved)
	for _, w := range res.Warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	return ExitOK
}

var _ = errors.New
