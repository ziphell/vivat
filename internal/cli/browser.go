package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
)

func cmdBrowser(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat browser status|path|smoke|shot|install [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "status":
		_, asJSON := splitJSON(args[1:])
		info := browser.Resolve()
		if asJSON {
			payload := map[string]any{"path": info.Path, "source": info.Source, "version": info.Version, "found": info.Found}
			if !info.Found {
				payload["hint"] = "no Chromium found — set VIVAT_BROWSER_BIN / config browser.path, or run `vivat browser install`"
			}
			_ = writeJSON(e.out, "vivat.cli-browser@1", payload)
			return ExitOK
		}
		if !info.Found {
			fmt.Fprintln(e.out, "browser: not found (install a system Chromium/Edge, or run `vivat browser install`)")
			return ExitOK
		}
		fmt.Fprintf(e.out, "browser: %s\nsource:  %s\nversion: %s\n", info.Path, info.Source, info.Version)
		return ExitOK
	case "path":
		info := browser.Resolve()
		if !info.Found {
			fmt.Fprintln(e.err, "no Chromium found — set VIVAT_BROWSER_BIN / config browser.path, or run `vivat browser install`")
			return ExitError
		}
		fmt.Fprintln(e.out, info.Path)
		return ExitOK
	case "smoke":
		_, asJSON := splitJSON(args[1:])
		info := browser.Resolve()
		if !info.Found {
			fmt.Fprintln(e.err, "no Chromium found — set VIVAT_BROWSER_BIN / config browser.path, or run `vivat browser install`")
			return ExitError
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		caps, err := browser.Smoke(ctx, info.Path, 45*time.Second)
		if err != nil {
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-browser-smoke@1", map[string]any{"ok": false, "path": info.Path, "error": err.Error()})
			} else {
				fmt.Fprintln(e.err, "smoke failed:", err)
			}
			return ExitError
		}
		okAll := caps.VideoEncoder && caps.H264
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-browser-smoke@1", map[string]any{"ok": okAll, "path": info.Path, "capabilities": caps})
			return ExitOK
		}
		fmt.Fprintf(e.out, "browser: %s\nua: %s\nWebCodecs: VideoEncoder=%v AudioEncoder=%v H.264=%v AAC=%v OffscreenCanvas=%v\n",
			info.Path, caps.UA, caps.VideoEncoder, caps.AudioEncoder, caps.H264, caps.AAC, caps.OffscreenCanvas)
		return ExitOK
	case "shot":
		fs := newFlagSet("browser shot")
		out := fs.String("out", "", "output image path (default shot.png)")
		width := fs.Int("width", 1280, "viewport width")
		height := fs.Int("height", 720, "viewport height")
		format := fs.String("format", "png", "output format: png|jpeg")
		waitJS := fs.String("wait-js", "", "JS boolean expression to wait for before capture")
		timeoutFlag := fs.Duration("timeout", 45*time.Second, "render timeout")
		asJSON := fs.Bool("json", false, "JSON output")
		rest, err := parseWithLeadingPositional(fs, args[1:])
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if len(rest) != 1 {
			fmt.Fprintln(e.err, "usage: vivat browser shot <file.html> [--out out.png] [--width N --height N] [--format png|jpeg] [--wait-js EXPR]")
			return ExitUsage
		}
		shotOpts := render.ShotOptions{
			HTMLPath: rest[0], Width: *width, Height: *height, Format: *format, WaitJS: *waitJS, Timeout: *timeoutFlag,
		}
		// The warm render daemon first; any daemon problem falls back to an
		// in-process browser below.
		data, handled, err := renderhost.TryShot(context.Background(), shotOpts)
		if !handled {
			host, herr := render.New()
			if herr != nil {
				fmt.Fprintln(e.err, herr)
				return ExitError
			}
			defer host.Close()
			data, err = host.RenderHTML(context.Background(), shotOpts)
		}
		if err != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-browser-shot@1", map[string]any{"ok": false, "error": err.Error()})
			} else {
				fmt.Fprintln(e.err, "shot failed:", err)
			}
			return ExitError
		}
		target := strings.TrimSpace(*out)
		if target == "" {
			ext := ".png"
			if strings.EqualFold(*format, "jpeg") || strings.EqualFold(*format, "jpg") {
				ext = ".jpg"
			}
			target = "shot" + ext
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-browser-shot@1", map[string]any{"ok": true, "out": target, "bytes": len(data), "width": *width, "height": *height})
			return ExitOK
		}
		fmt.Fprintf(e.out, "wrote %s (%d bytes, %dx%d)\n", target, len(data), *width, *height)
		return ExitOK
	case "install":
		fs := newFlagSet("browser install")
		indexURL := fs.String("index-url", "", "Chrome for Testing index URL (mirror)")
		channel := fs.String("channel", "Stable", "release channel: Stable|Beta|Dev|Canary")
		force := fs.Bool("force", false, "re-download even if already installed")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		res, err := browser.Install(ctx, browser.InstallOptions{
			IndexURL: *indexURL,
			Channel:  *channel,
			Force:    *force,
			Progress: func(msg string) {
				if !*asJSON {
					fmt.Fprintln(e.out, "…", msg)
				}
			},
		})
		if err != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-browser-install@1", map[string]any{"ok": false, "error": err.Error()})
			} else {
				fmt.Fprintln(e.err, "install failed:", err)
			}
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-browser-install@1", map[string]any{"ok": true, "version": res.Version, "path": res.Path, "dir": res.Dir, "reused": res.Reused})
			return ExitOK
		}
		if res.Reused {
			fmt.Fprintf(e.out, "Chrome for Testing %s already installed: %s\n", res.Version, res.Path)
		} else {
			fmt.Fprintf(e.out, "installed Chrome for Testing %s: %s\n", res.Version, res.Path)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown browser subcommand %q\n", args[0])
		return ExitUsage
	}
}
