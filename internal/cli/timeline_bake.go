package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func timelineBake(e *env, args []string) int {
	fs := newFlagSet("timeline bake")
	out := fs.String("out", "", "write the rendered baked media to this path (default: <timeline dir>/baked.mp4)")
	name := fs.String("name", "", "directory for the new one-clip timeline (default: <source timeline dir>-baked)")
	from := fs.Float64("from", 0, "bake only this range: start time in seconds")
	to := fs.Float64("to", 0, "bake only this range: end time in seconds (default: timeline end)")
	timeout := fs.Duration("timeout", 30*time.Minute, "whole render timeout")
	allowFontFallback := fs.Bool("allow-font-fallback", false, "draw with the fallback font stack instead of refusing when project fonts are missing or lack glyphs")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	usage := "usage: vivat timeline bake <dir|index.tlml.html> [--out baked.mp4] [--name <new timeline dir>] [--from S --to S] [--timeout 30m] [--json]"
	if len(rest) != 1 {
		fmt.Fprintln(e.err, usage)
		return ExitUsage
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-bake@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, "bake failed:", msg)
		}
		return ExitError
	}
	file, dir, err := timeline.ResolveSource(rest[0])
	if err != nil {
		return fail(err.Error())
	}
	doc, warnings, err := timeline.Load(rest[0])
	if err != nil {
		return fail(err.Error())
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	total := doc.Duration()
	if !(total > 0) {
		return fail("timeline has no duration to bake")
	}
	flagSet := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { flagSet[f.Name] = true })
	hasRange := false
	rangeFrom, rangeTo := 0.0, total
	if flagSet["from"] || flagSet["to"] {
		hasRange = true
		if flagSet["from"] {
			rangeFrom = *from
		}
		if flagSet["to"] {
			rangeTo = *to
		}
		if rangeFrom < 0 || !(rangeTo > rangeFrom) {
			return fail("a bake range needs 0 <= --from < --to (seconds)")
		}
		if rangeFrom >= total {
			return fail(fmt.Sprintf("--from %ss is past the end of this timeline (%ss)", trimFloatCLI(rangeFrom), trimFloatCLI(total)))
		}
		if rangeTo > total {
			rangeTo = total
		}
	}

	targetDir := strings.TrimSpace(*name)
	if targetDir == "" {
		base := filepath.Base(dir)
		if base == "." || base == string(filepath.Separator) || base == "" {
			base = "timeline"
		}
		targetDir = filepath.Join(filepath.Dir(dir), base+"-baked")
	}
	if _, statErr := os.Stat(targetDir); statErr == nil {
		return fail(targetDir + " already exists — pick another --name")
	}
	outPath := strings.TrimSpace(*out)
	createdTarget := false
	if outPath == "" {
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return fail(err.Error())
		}
		createdTarget = true
		outPath = filepath.Join(targetDir, "baked.mp4")
	} else if abs, absErr := filepath.Abs(outPath); absErr == nil {
		outPath = abs
	}
	cleanup := func() {
		if createdTarget {
			_ = os.RemoveAll(targetDir)
		}
	}

	exportOpts := timeline.ExportOptions{
		DocumentPath:      file,
		Container:         "mp4",
		Settings:          timeline.ExportSettings{Quality: "high"},
		Timeout:           *timeout,
		AllowFontFallback: *allowFontFallback,
	}
	if hasRange {
		exportOpts.Range = &timeline.ExportRange{From: rangeFrom, To: rangeTo}
	}
	res, handled, xerr := renderhost.TryExport(context.Background(), exportOpts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			cleanup()
			return fail(herr.Error())
		}
		defer host.Close()
		res, xerr = timeline.Export(context.Background(), host, exportOpts)
	}
	if xerr != nil {
		cleanup()
		return fail(xerr.Error())
	}
	if werr := os.MkdirAll(filepath.Dir(outPath), 0o755); werr != nil {
		cleanup()
		return fail(werr.Error())
	}
	if werr := os.WriteFile(outPath, res.Data, 0o644); werr != nil {
		cleanup()
		return fail(werr.Error())
	}

	srcForDoc := outPath
	if absTarget, aerr := filepath.Abs(targetDir); aerr == nil {
		if absOut, oerr := filepath.Abs(outPath); oerr == nil {
			if rel, rerr := filepath.Rel(absTarget, absOut); rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				srcForDoc = filepath.ToSlash(rel)
			}
		}
	}
	baked, berr := timeline.BakeToClip(doc, timeline.BakeOptions{
		Src:      srcForDoc,
		Start:    rangeFrom,
		End:      rangeTo,
		HasRange: hasRange,
		Name:     filepath.Base(targetDir),
	})
	if berr != nil {
		cleanup()
		return fail(berr.Error())
	}
	if werr := os.MkdirAll(targetDir, 0o755); werr != nil {
		cleanup()
		return fail(werr.Error())
	}
	sourcePath := filepath.Join(targetDir, timeline.DefaultSourceFile)
	if werr := os.WriteFile(sourcePath, []byte(timeline.PrintTLML(baked)), 0o644); werr != nil {
		cleanup()
		return fail(werr.Error())
	}
	payload := map[string]any{
		"ok":       true,
		"path":     sourcePath,
		"timeline": targetDir,
		"out":      outPath,
		"src":      srcForDoc,
		"duration": res.Duration,
		"width":    res.Width,
		"height":   res.Height,
		"fps":      res.FPS,
		"bytes":    res.Bytes,
	}
	if hasRange {
		payload["range"] = map[string]float64{"from": rangeFrom, "to": rangeTo}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-bake@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "baked timeline %s (revision %d, one clip %s)\n", sourcePath, baked.Revision, srcForDoc)
	fmt.Fprintf(e.out, "  media: %s (%d bytes, %.2fs, %dx%d @ %s fps)\n", outPath, res.Bytes, res.Duration, res.Width, res.Height, trimFloatCLI(res.FPS))
	return ExitOK
}
