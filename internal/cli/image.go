package cli

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/imageops"
)

func cmdImage(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat image info|resize|thumbnail|crop|rotate|convert|cutout <ref> [flags]")
		return ExitUsage
	}
	op := strings.ToLower(strings.TrimSpace(args[0]))
	if op == "cutout" {
		return cutoutRun(e, args[1:])
	}
	fs := newFlagSet("image " + op)
	width := fs.Int("width", 0, "target width (resize)")
	height := fs.Int("height", 0, "target height (resize)")
	maxEdge := fs.Int("max-edge", 0, "longest edge (thumbnail / resize)")
	x := fs.Int("x", 0, "crop x")
	y := fs.Int("y", 0, "crop y")
	w := fs.Int("w", 0, "crop width (0 = to right edge)")
	h := fs.Int("h", 0, "crop height (0 = to bottom edge)")
	degrees := fs.Int("degrees", 90, "rotation clockwise: 90 | 180 | 270")
	format := fs.String("format", "", "output format: png | jpeg | gif (default keeps source)")
	quality := fs.Int("quality", 85, "jpeg quality (1-100)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args[1:])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat image info|resize|thumbnail|crop|rotate|convert|cutout <ref> [flags]")
		return ExitUsage
	}
	ref := rest[0]
	if op == "inspect" {
		op = "info"
	}
	if op == "info" {
		info, ierr := imageops.Inspect(ref)
		if ierr != nil {
			fmt.Fprintln(e.err, ierr)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-image-info@1", map[string]any{"ok": true, "info": info})
			return ExitOK
		}
		fmt.Fprintf(e.out, "%s  %dx%d  %s  %s  %d bytes\n", info.Path, info.Width, info.Height, info.Format, info.Mime, info.Bytes)
		if info.AssetID != "" {
			fmt.Fprintf(e.out, "asset: %s\n", info.AssetID)
		}
		return ExitOK
	}
	res, aerr := imageops.Apply(ref, imageops.Options{
		Op: op, Width: *width, Height: *height, MaxEdge: *maxEdge,
		X: *x, Y: *y, W: *w, H: *h, Degrees: *degrees, Format: *format, Quality: *quality,
	})
	if aerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-image@1", map[string]any{"ok": false, "error": aerr.Error()})
		} else {
			fmt.Fprintln(e.err, aerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-image@1", map[string]any{
			"ok": true, "action": res.Op, "info": res.Info, "asset": res.Asset, "path": res.Path,
			"width": res.Width, "height": res.Height,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s  %s  %dx%d  %s  %d bytes\n", res.Asset.ID, res.Op, res.Width, res.Height, res.Asset.Mime, res.Asset.Size)
	fmt.Fprintf(e.out, "path: %s\n", res.Path)
	return ExitOK
}
