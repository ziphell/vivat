package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
)

func timelineBakeMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	fail := func(msg string) ([]map[string]any, bool) {
		return timelineText(map[string]any{"ok": false, "error": msg}, true)
	}
	file, dir, err := timeline.ResolveSource(path)
	if err != nil {
		return fail(err.Error())
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return fail(err.Error())
	}
	total := doc.Duration()
	if !(total > 0) {
		return fail("timeline has no duration to bake")
	}
	hasRange := false
	rangeFrom, rangeTo := 0.0, total
	_, hasFrom := args["from"]
	_, hasTo := args["to"]
	if hasFrom || hasTo {
		hasRange = true
		rangeFrom = argFloat(args, "from", 0)
		if hasTo {
			rangeTo = argFloat(args, "to", 0)
		}
		if rangeFrom < 0 || !(rangeTo > rangeFrom) {
			return fail("a bake range needs 0 <= from < to (seconds)")
		}
		if rangeFrom >= total {
			return fail(fmt.Sprintf("from %ss is past the end of this timeline (%ss)", trimFloatMCP(rangeFrom), trimFloatMCP(total)))
		}
		if rangeTo > total {
			rangeTo = total
		}
	}
	targetDir := strings.TrimSpace(argString(args, "name"))
	if targetDir == "" {
		base := filepath.Base(dir)
		if base == "." || base == string(filepath.Separator) || base == "" {
			base = "timeline"
		}
		targetDir = filepath.Join(filepath.Dir(dir), base+"-baked")
	}
	if _, statErr := os.Stat(targetDir); statErr == nil {
		return fail(targetDir + " already exists — pick another name")
	}
	outPath := strings.TrimSpace(argString(args, "out"))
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
	host, err := newRenderHost()
	if err != nil {
		cleanup()
		return fail(err.Error())
	}
	defer host.Close()
	opts := timeline.ExportOptions{
		DocumentPath:      file,
		Container:         "mp4",
		Settings:          timeline.ExportSettings{Quality: "high"},
		Timeout:           30 * time.Minute,
		AllowFontFallback: argBool(args, "allow_font_fallback"),
	}
	if hasRange {
		opts.Range = &timeline.ExportRange{From: rangeFrom, To: rangeTo}
	}
	res, err := timeline.Export(ctx, host, opts)
	if err != nil {
		cleanup()
		return fail(err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		cleanup()
		return fail(err.Error())
	}
	if err := os.WriteFile(outPath, res.Data, 0o644); err != nil {
		cleanup()
		return fail(err.Error())
	}
	srcForDoc := outPath
	if absTarget, aerr := filepath.Abs(targetDir); aerr == nil {
		if absOut, oerr := filepath.Abs(outPath); oerr == nil {
			if rel, rerr := filepath.Rel(absTarget, absOut); rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				srcForDoc = filepath.ToSlash(rel)
			}
		}
	}
	baked, err := timeline.BakeToClip(doc, timeline.BakeOptions{
		Src:      srcForDoc,
		Start:    rangeFrom,
		End:      rangeTo,
		HasRange: hasRange,
		Name:     filepath.Base(targetDir),
	})
	if err != nil {
		cleanup()
		return fail(err.Error())
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		cleanup()
		return fail(err.Error())
	}
	sourcePath := filepath.Join(targetDir, timeline.DefaultSourceFile)
	if err := os.WriteFile(sourcePath, []byte(timeline.PrintTLML(baked)), 0o644); err != nil {
		cleanup()
		return fail(err.Error())
	}
	fields := map[string]any{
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
		fields["range"] = map[string]float64{"from": rangeFrom, "to": rangeTo}
	}
	return timelineText(fields, false)
}

func trimFloatMCP(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%s", strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", v), "0"), "."))
}
