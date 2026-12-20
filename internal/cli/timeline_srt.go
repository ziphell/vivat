package cli

import (
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const timelineSRTUsage = `usage: vivat timeline srt import <dir|index.tlml.html> <file.srt|asset:<id>|-> [--offset 0] [--replace] [--preset subtitle] [--expected-revision N] [--dry-run] [--json]
       vivat timeline srt export <dir|index.tlml.html> [--out subs.srt] [--json]`

func timelineSRT(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, timelineSRTUsage)
		return ExitUsage
	}
	switch args[0] {
	case "import", "add", "in":
		return timelineSRTImport(e, args[1:])
	case "export", "out", "dump":
		return timelineSRTExport(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, timelineSRTUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown timeline srt subcommand %q\n%s\n", args[0], timelineSRTUsage)
		return ExitUsage
	}
}

func timelineSRTImport(e *env, args []string) int {
	fs := newFlagSet("timeline srt import")
	offset := fs.Float64("offset", 0, "shift every cue by this many seconds (may be negative)")
	replace := fs.Bool("replace", false, "remove existing caption overlays before importing")
	preset := fs.String("preset", timeline.DefaultCaptionPreset, "caption overlay preset")
	expected := fs.Int("expected-revision", -1, "abort unless the timeline is at this revision")
	dryRun := fs.Bool("dry-run", false, "compute the diff without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	pos, rest := splitLeadingPositionals(args, 2)
	if err := fs.Parse(rest); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	pos = append(pos, fs.Args()...)
	if len(pos) != 2 {
		fmt.Fprintln(e.err, timelineSRTUsage)
		return ExitUsage
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-srt@1", map[string]any{"ok": false, "action": "import", "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	file, _, err := timeline.ResolveSource(pos[0])
	if err != nil {
		return fail(err.Error())
	}
	info, err := os.Stat(file)
	if err != nil {
		return fail(err.Error())
	}
	beforeBytes, err := os.ReadFile(file)
	if err != nil {
		return fail(err.Error())
	}
	doc, warnings, err := timeline.ParseTLML(string(beforeBytes))
	if err != nil {
		return fail(err.Error())
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	if *expected >= 0 && doc.Revision != *expected {
		return fail(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *expected))
	}
	srtText, err := readSRTSource(pos[1])
	if err != nil {
		return fail(err.Error())
	}
	cues, err := subtitles.ParseSRT(srtText)
	if err != nil {
		return fail(err.Error())
	}
	if len(cues) == 0 {
		return fail(fmt.Sprintf("no subtitle cues found in %s", pos[1]))
	}
	next, notes, err := timeline.ImportCues(doc, cues, timeline.ImportCuesOptions{
		OffsetMs: int64(math.Round(*offset * 1000)),
		Replace:  *replace,
		Preset:   strings.TrimSpace(*preset),
	})
	if err != nil {
		return fail(err.Error())
	}
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(beforeBytes), after)
	written := false
	if !*dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			return fail(err.Error())
		}
		written = true
	}
	if *asJSON {
		payload := map[string]any{
			"ok":               true,
			"action":           "import",
			"path":             file,
			"source":           pos[1],
			"cues":             len(cues),
			"notes":            notes,
			"previousRevision": doc.Revision,
			"revision":         next.Revision,
			"dryRun":           *dryRun,
			"written":          written,
			"changed":          diff != "",
		}
		if diff != "" {
			payload["diff"] = diff
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-srt@1", payload)
		return ExitOK
	}
	mode := "imported"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s %s: revision %d → %d\n", mode, pos[1], doc.Revision, next.Revision)
	for _, n := range notes {
		fmt.Fprintf(e.out, "  %s\n", n)
	}
	if diff != "" && *dryRun {
		fmt.Fprintln(e.out, diff)
	}
	return ExitOK
}

func timelineSRTExport(e *env, args []string) int {
	fs := newFlagSet("timeline srt export")
	out := fs.String("out", "", "write the SRT to this path (default: print to stdout)")
	trackID := fs.String("track", "", "export only this caption track (default: every caption track)")
	auto := fs.Bool("auto", false, "transcribe a media file / clip source with the configured transcription model and add the cues")
	autoSrc := fs.String("src", "", "with --auto: media file to transcribe")
	autoClip := fs.String("clip", "", "with --auto: transcribe this clip's source and map cues onto the timeline")
	autoModel := fs.String("model", "", "with --auto: transcription model id or <provider>/<model>")
	autoProvider := fs.String("provider", "", "with --auto: provider instance id")
	autoLanguage := fs.String("language", "", "with --auto: language hint (zh, en, yue…)")
	autoPreset := fs.String("preset", "", "with --auto: caption preset for the new cues")
	autoReplace := fs.Bool("replace", false, "with --auto: clear the caption track before adding the new cues")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, timelineSRTUsage)
		return ExitUsage
	}
	result, warnings, err := timeline.Load(rest[0])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	if *auto {
		return timelineSubtitlesAuto(e, rest[0], subtitlesAutoOptions{
			src: *autoSrc, clip: *autoClip, model: *autoModel, provider: *autoProvider,
			language: *autoLanguage, preset: *autoPreset, track: *trackID,
			replace: *autoReplace, asJSON: *asJSON,
		})
	}
	doc := result
	if *trackID != "" {
		filtered := *doc
		filtered.Tracks = nil
		found := false
		for _, tr := range doc.Tracks {
			if tr.ID == *trackID {
				if tr.Kind != "caption" {
					fmt.Fprintf(e.err, "track %s is a %s track; subtitles need a caption track\n", *trackID, tr.Kind)
					return ExitError
				}
				filtered.Tracks = append(filtered.Tracks, tr)
				found = true
			}
		}
		if !found {
			fmt.Fprintf(e.err, "no track %s in this timeline\n", *trackID)
			return ExitError
		}
		doc = &filtered
	}
	cues := timeline.ExportCues(doc)
	srt := subtitles.FormatSRT(cues)
	written := false
	if strings.TrimSpace(*out) != "" {
		if err := os.WriteFile(*out, []byte(srt), 0o644); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "action": "export", "cues": cues, "count": len(cues), "written": written,
		}
		if written {
			payload["out"] = *out
		} else {
			payload["srt"] = srt
		}
		_ = writeJSON(e.out, "vivat.cli-timeline-srt@1", payload)
		return ExitOK
	}
	if !written {
		fmt.Fprint(e.out, srt)
		return ExitOK
	}
	fmt.Fprintf(e.out, "exported %d cue(s) to %s\n", len(cues), *out)
	return ExitOK
}

// readSRTSource reads SRT text from a file path, "-" (stdin), or an asset
// library reference ("asset:<id>", "asset_<id>").
func readSRTSource(src string) (string, error) {
	src = strings.TrimSpace(src)
	switch {
	case src == "-":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", err
		}
		return string(data), nil
	case strings.HasPrefix(src, "asset:") || strings.HasPrefix(src, "asset_"):
		id := strings.TrimPrefix(src, "asset:")
		data, err := assets.NewStore(config.Home()).Read(id)
		if err != nil {
			return "", err
		}
		return string(data), nil
	default:
		data, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
}

// splitLeadingPositionals takes up to n leading non-flag arguments so that
// flags may follow several positionals (the flag package stops at the first
// non-flag token, and parseWithLeadingPositional only handles one).
func splitLeadingPositionals(args []string, n int) (pos []string, rest []string) {
	i := 0
	for i < len(args) && len(pos) < n && !strings.HasPrefix(args[i], "-") {
		pos = append(pos, args[i])
		i++
	}
	return pos, args[i:]
}
