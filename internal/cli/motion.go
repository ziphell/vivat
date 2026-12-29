package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const motionUsage = `usage: vivat motion list|show|scaffold|validate|test|install|remove|pack|guide|dir

  vivat motion list [--json]                                  built-in + globally installed motion plugins ($VIVAT_HOME/motion)
  vivat motion show <id> [--source] [--json]                  inspect one component manifest (--source prints component.js)
  vivat motion scaffold <namespace/name> [--three] [--out dir] [--force]
                                                             create component.json + component.js starter (default: install dir)
  vivat motion validate <dir|id> [--json]                    manifest/schema + forbidden-API checks
  vivat motion test <dir|id> [--out preview.png] [--width W] [--height H] [--duration S] [--save] [--json]
                                                             render a storyboard of default params (needs Chromium)
  vivat motion install <dir|zip> [--force] [--json]          validate and install into $VIVAT_HOME/motion/<id>
  vivat motion remove <id> [--json]                          remove an installed motion plugin
  vivat motion pack <dir> [--out pack.zip] [--json]          package a validated motion component as a zip
  vivat motion guide                                          full component authoring guide (host API, manifest, constraints, examples)
  vivat motion dir                                            print $VIVAT_HOME/motion

Global motion plugins use ids like "acme/price-tag". Put component.json + component.js in
$VIVAT_HOME/motion/<namespace>/<name>/ (or install with "vivat motion install"). They are then
available from every timeline via add_overlay kind=motion component="<id>", "vivat timeline
components", preview, snapshot, storyboard and export. The builtin/ namespace is reserved.

component.json fields: id, version, three (bool), fontFamily (safe catalog id, default
noto-sans-sc), defaultDuration (seconds), defaultBox {x,y,w,h}, contentParams [{key,label,type,
default,min,max,step,options}], params [...]. component.js registers the renderer with
window.TimelineMotion.define({ mount(host, params), renderFrame(time), dispose() }) and must be
deterministic (no Date/performance/random/timers/fetch/eval).

Rendering constraints: the component gets host.canvas (OffscreenCanvas), host.width/height,
host.fontFamily, host.loadImage(ref) (async: asset:/plugin-relative file/URL -> ImageBitmap|null),
host.videoFrame(ref, time) (async: ImageBitmap|null of the video frame at local seconds),
host.resolveAsset(ref) (resolved URL string) and optional host.THREE (when three=true).
mount/renderFrame may not use eval, new Function, fetch, XMLHttpRequest, WebSocket,
importScripts, timers or Math.random.`

const motionGuide = motionUsage + `

# Motion component authoring guide

## Workflow (agent-friendly)
1. vivat motion scaffold acme/my-card [--three] --out ./acme-my-card
2. edit component.json and component.js
3. vivat motion validate ./acme-my-card        # manifest + forbidden-API lint
4. vivat motion test ./acme-my-card --out preview.png   # 3-frame storyboard with default params
5. vivat motion install ./acme-my-card         # or install a .zip from vivat motion pack
6. use it: vivat timeline apply cut --ops '[{"op":"add_overlay","kind":"motion","component":"acme/my-card","at":0,"for":4,"params":{"title":"Hi"}}]'
7. vivat motion show builtin/bar-chart --source   # read built-in component code as a reference

## component.json
{
  "id": "acme/my-card",              // required for plugins: <namespace>/<name>, lowercase; builtin/ is reserved
  "version": 1,                      // optional positive integer
  "three": false,                    // true -> renderer gets host.THREE (WebGL / Three.js)
  "fontFamily": "noto-sans-sc",      // safe catalog font id; text draws with host.fontFamily
  "defaultDuration": 4,              // seconds; used by motion test when --duration is not given
  "defaultBox": { "x": 0, "y": 0, "w": 1, "h": 1 },   // overlay box in frame fractions; 1x1 = whole frame
  "contentParams": [                 // required array (may be empty for pure decoration)
    { "key": "title", "label": "Title", "type": "string", "default": "Hello" },
    { "key": "accent", "label": "Accent", "type": "color", "default": "#38bdf8" }
  ],
  "params": [                        // optional tuning controls
    { "key": "speed", "label": "Speed", "type": "number", "min": 0.2, "max": 4, "step": 0.1, "default": 1 },
    { "key": "mode", "label": "Mode", "type": "enum", "options": ["a", "b"], "default": "a" }
  ]
}
Param types: string | multiline | number | boolean | enum | color | asset | list.
number accepts min/max/step; enum requires options. contentParams and params keys must be unique.
Unknown/out-of-range params are rejected by timeline check/apply; omitted params get manifest defaults.

## component.js contract
window.TimelineMotion.define({
  async mount(host, params) {
    // called once per worker; host = { canvas (OffscreenCanvas), width, height, fontFamily, loadImage, videoFrame, resolveAsset, THREE? }
    // host.width/height are the DOCUMENT pixel size (not the overlay box).
    // host.THREE exists only when manifest "three": true.
    // Worker context: no DOM/window/document; only canvas APIs and built-in Math/JSON etc.
    this.ctx = host.canvas.getContext('2d')
  },
  renderFrame(time) {
    // called per frame; time = seconds since the overlay started (plus overlay in offset)
    // The canvas starts transparent: clearRect(0,0,W,H) and draw only what you need.
  },
  dispose() {}
})
- Text: ctx.font = '700 ' + size + 'px ' + host.fontFamily  (never hardcode restricted system fonts).
- Images: declare a param with "type": "asset" and pass "asset:asset_<id>" (library asset), a file
  relative to the plugin folder (e.g. "assets/logo.png"), or an http(s)/data URL. In mount, load it
  once with «const bitmap = await host.loadImage(ref)» (returns ImageBitmap or null); draw with
  ctx.drawImage or upload as a Three.js texture, and call bitmap.close() in dispose.
- Videos: pass a video asset the same way. In an async renderFrame(time), call
  «const frame = await host.videoFrame(ref, time)» to get an ImageBitmap of the frame at the
  overlay's local time (or null if it cannot be decoded). Draw it (or upload it to a texture)
  and close() it after use. The host seeks an HTML video element to time; snapshot / export /
  preview work, H.264/VP9/WebM codecs depend on the browser, and per-frame seeking is slower
  for long videos, so keep video overlays short.
  host.resolveAsset(ref) returns the resolved URL string when you need it directly.
- Complete runnable example plugin: examples/motion-plugins/acme/video-card (image + video params).
- Full-frame defaultBox {0,0,1,1} gives document pixels 1:1. A smaller source box contain-fits the
  whole canvas picture into the overlay box; keep main content centered for portable placement.
- Overlay animation/keyframes (delay, easing, loop, slide/scale/fade, rotate/opacity keyframes) are
  applied by the timeline around the component, OUTSIDE renderFrame; use manifest defaultDuration
  or explicit duration params for content reveals because a component cannot read overlay duration.
- Timing is local: vivat timeline snapshot --at 1.5 draws the component at time 1.5 when the overlay
  starts at 0; overlays are rendered in separate workers, so no shared state across overlays.

## Determinism and security (validated by vivat motion validate)
Allowed: pure Canvas2D / WebGL drawing, Math (sin/cos/exp/...), JSON, fixed-seed PRNG (integer hash
or Math.sin-based hash), drawImage of canvases you created, performance-free loops.
Forbidden (lint error): eval(, new Function, fetch(, XMLHttpRequest, WebSocket, EventSource,
importScripts(, Date.now, new Date, performance.now, requestAnimationFrame, setInterval(,
setTimeout(, Math.random, localStorage, sessionStorage.
Limits: component.js <= 512 KB; package <= 50 MB and 500 files; mount/render have timeouts.
No network, no filesystem: assets must be shipped inside the plugin folder (served under
templates/<id>/ for preview) or passed as params (keep params small; images are not resolved yet).
Same params + time must always paint the same frame (vivat timeline check --render double-draws).

## Rendering and placement tips
- Use host.width/height for relative layout so landscape and portrait timelines both fit.
- Clear the canvas every frame and reset ctx.save/restore; keep globalAlpha per element.
- Cache expensive work in mount (off-screen canvases, textures, geometries) and free it in dispose.
- Draw text with ctx.measureText and shrink/wrap to the available width instead of clipping.
- For Three.js set renderer alpha: true, preserveDrawingBuffer: true, setClearColor(0x000000, 0),
  camera distance adapted to host.width/height aspect, and dispose geometry/material/renderer.
- Use overlay-level params like box or the timeline animation/keyframes for entry/exit instead of
  duplicating them inside the component when you want them editable in the timeline.

## Validation and preview
- vivat motion validate <dir|id|zip> [--json]  -> issues with code/path/message.
- vivat motion test <dir|id> [--out preview.png] [--width 1280 --height 720 --duration 4]
  renders default params at intro/middle/late times into a storyboard PNG (needs Chromium; warnings
  report font fallback or component errors).
- vivat timeline check <dir> validates overlay params against component.json; --render also draws
  sample frames twice and checks determinism.
- Install/remove: vivat motion install <dir|zip> [--force], vivat motion remove <id>.
- Global library: $VIVAT_HOME/motion/<namespace>/<name>/ ; lookup order is builtin > timeline
  templates/ > project templates/ > global. A timeline-local template with the same id overrides
  a global plugin. A component must be installed (or copied to templates/) for snapshot/export/preview.
`

func cmdMotion(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, motionUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, motionUsage)
		return ExitOK
	case "list", "ls":
		return motionList(e, args[1:])
	case "show", "info":
		return motionShow(e, args[1:])
	case "scaffold", "init", "new":
		return motionScaffold(e, args[1:])
	case "validate", "check", "lint":
		return motionValidate(e, args[1:])
	case "test", "try", "preview":
		return motionTest(e, args[1:])
	case "install", "add", "import":
		return motionInstall(e, args[1:])
	case "remove", "rm", "uninstall":
		return motionRemove(e, args[1:])
	case "pack", "build", "package":
		return motionPack(e, args[1:])
	case "guide", "docs":
		fmt.Fprint(e.out, motionGuide)
		return ExitOK
	case "dir", "path":
		fmt.Fprintln(e.out, timeline.GlobalMotionRoot())
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown motion command %q\n%s\n", args[0], motionUsage)
		return ExitUsage
	}
}

func resolveMotionArg(arg string) (dir string, cleanup func(), err error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", nil, errors.New("a motion component directory, zip or installed id is required")
	}
	if st, serr := os.Stat(arg); serr == nil {
		if st.IsDir() {
			return arg, nil, nil
		}
		if strings.HasSuffix(strings.ToLower(arg), ".zip") {
			return timeline.ExtractMotionZip(arg)
		}
		return "", nil, fmt.Errorf("%s is not a directory or .zip motion package", arg)
	}
	dir, err = timeline.ResolveInstalledMotionDir(arg)
	if err != nil {
		return "", nil, err
	}
	return dir, nil, nil
}

func motionList(e *env, args []string) int {
	fs := newFlagSet("motion list")
	asJSON := fs.Bool("json", false, "JSON output")
	if _, err := parseWithLeadingPositional(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	type motionView struct {
		ID       string                         `json:"id"`
		Source   string                         `json:"source"` // builtin | global
		Dir      string                         `json:"dir,omitempty"`
		Valid    bool                           `json:"valid,omitempty"`
		Manifest map[string]any                 `json:"manifest,omitempty"`
		Issues   []timeline.MotionManifestIssue `json:"issues,omitempty"`
	}
	views := make([]motionView, 0)
	for _, m := range timeline.BuiltinMotions() {
		views = append(views, motionView{ID: m.ID, Source: "builtin", Valid: true, Manifest: m.Manifest})
	}
	root := timeline.GlobalMotionRoot()
	for _, info := range timeline.ListGlobalMotions() {
		check := timeline.ValidateMotionPackage(info.Dir)
		views = append(views, motionView{ID: info.ID, Source: "global", Dir: info.Dir, Valid: info.Valid, Manifest: check.Manifest, Issues: info.Issues})
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-list@1", map[string]any{
			"ok": true, "dir": root, "count": len(views), "motions": views,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%d motion components (%d built-in, %d installed in %s)\n", len(views), len(timeline.BuiltinMotions()), len(timeline.ListGlobalMotions()), root)
	for _, v := range views {
		if v.Source == "builtin" {
			fmt.Fprintf(e.out, "  %-34s builtin\n", v.ID)
		} else {
			status := "ok"
			if !v.Valid {
				status = fmt.Sprintf("INVALID (%d issue(s))", len(v.Issues))
			}
			fmt.Fprintf(e.out, "  %-34s global  %s  %s\n", v.ID, status, v.Dir)
		}
	}
	return ExitOK
}

func motionShow(e *env, args []string) int {
	fs := newFlagSet("motion show")
	asJSON := fs.Bool("json", false, "JSON output")
	sourceFlag := fs.Bool("source", false, "include component.js source")
	codeFlag := fs.Bool("code", false, "alias for --source")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion show <id> [--json]")
		return ExitUsage
	}
	id := strings.TrimSpace(rest[0])
	wantSource := *sourceFlag || *codeFlag
	if strings.HasPrefix(id, "builtin/") {
		for _, m := range timeline.BuiltinMotions() {
			if m.ID == id {
				payload := map[string]any{"ok": true, "id": m.ID, "source": "builtin", "manifest": m.Manifest}
				code, _ := m.Source["code"].(string)
				if wantSource {
					payload["code"] = code
				}
				if *asJSON {
					_ = writeJSON(e.out, "vivat.cli-motion-show@1", payload)
					return ExitOK
				}
				if wantSource {
					fmt.Fprintf(e.out, "// %s (builtin component.js)\n%s", m.ID, code)
					return ExitOK
				}
				data, _ := json.MarshalIndent(m.Manifest, "", "  ")
				fmt.Fprintf(e.out, "%s (builtin)\n%s\n", m.ID, data)
				return ExitOK
			}
		}
	}
	dir, err := timeline.ResolveInstalledMotionDir(id)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	check := timeline.ValidateMotionPackage(dir)
	payload := map[string]any{
		"ok": true, "id": check.ID, "source": "global", "dir": dir,
		"valid": check.OK, "manifest": check.Manifest, "issues": check.Issues,
	}
	if wantSource {
		if raw, rerr := os.ReadFile(filepath.Join(dir, "component.js")); rerr == nil {
			payload["code"] = string(raw)
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-show@1", payload)
		if !check.OK {
			return ExitError
		}
		return ExitOK
	}
	if wantSource {
		if code, ok := payload["code"].(string); ok {
			fmt.Fprintf(e.out, "// %s (global component.js at %s)\n%s", id, dir, code)
		} else {
			fmt.Fprintln(e.err, "component.js not readable")
			return ExitError
		}
	} else {
		data, _ := json.MarshalIndent(check.Manifest, "", "  ")
		fmt.Fprintf(e.out, "%s (global: %s)\n%s\n", id, dir, data)
	}
	if !check.OK {
		for _, issue := range check.Issues {
			fmt.Fprintf(e.err, "  [%s] %s: %s\n", issue.Code, issue.Path, issue.Message)
		}
		return ExitError
	}
	return ExitOK
}

func motionScaffold(e *env, args []string) int {
	fs := newFlagSet("motion scaffold")
	three := fs.Bool("three", false, "generate a Three.js (WebGL) starter instead of Canvas2D")
	outDir := fs.String("out", "", "directory to create the component in (default: $VIVAT_HOME/motion/<id>)")
	force := fs.Bool("force", false, "overwrite component.json/component.js in an existing directory")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion scaffold <namespace/name> [--three] [--out dir] [--force] [--json]")
		return ExitUsage
	}
	id, nerr := timeline.NormalizeMotionID(rest[0])
	if nerr != nil {
		fmt.Fprintln(e.err, nerr)
		return ExitUsage
	}
	dir, err := timeline.ScaffoldMotionComponent(id, *outDir, *three, *force)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-scaffold@1", map[string]any{
			"ok": true, "id": id, "dir": dir, "three": *three,
			"files": []string{filepath.Join(dir, "component.json"), filepath.Join(dir, "component.js")},
			"next":  []string{"vivat motion guide", "edit component.js", "vivat motion validate " + dir, "vivat motion test " + dir + " --out preview.png"},
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created %s motion component %s\n", map[bool]string{true: "Three.js", false: "Canvas2D"}[*three], id)
	fmt.Fprintf(e.out, "  %s\n  %s\n", filepath.Join(dir, "component.json"), filepath.Join(dir, "component.js"))
	fmt.Fprintln(e.out, "next: vivat motion guide → edit component.js → vivat motion validate "+dir+" → vivat motion test "+dir+" --out preview.png")
	return ExitOK
}

func motionValidate(e *env, args []string) int {
	fs := newFlagSet("motion validate")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion validate <dir|id> [--json]")
		return ExitUsage
	}
	dir, cleanup, rerr := resolveMotionArg(rest[0])
	if cleanup != nil {
		defer cleanup()
	}
	if rerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-motion-validate@1", map[string]any{"ok": false, "error": rerr.Error()})
		} else {
			fmt.Fprintln(e.err, rerr)
		}
		return ExitError
	}
	check := timeline.ValidateMotionPackage(dir)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-validate@1", map[string]any{
			"ok": check.OK, "id": check.ID, "dir": check.Dir, "codeBytes": check.CodeBytes,
			"files": check.Files, "issues": check.Issues, "manifest": check.Manifest,
		})
	} else if check.OK {
		fmt.Fprintf(e.out, "ok: motion component %s (%d bytes, %d file(s))\n", check.ID, check.CodeBytes, len(check.Files))
	} else {
		fmt.Fprintf(e.err, "motion component %s: %d issue(s)\n", check.ID, len(check.Issues))
		for _, issue := range check.Issues {
			fmt.Fprintf(e.err, "  [%s] %s: %s\n", issue.Code, issue.Path, issue.Message)
		}
	}
	if !check.OK {
		return ExitError
	}
	return ExitOK
}

func motionInstall(e *env, args []string) int {
	fs := newFlagSet("motion install")
	force := fs.Bool("force", false, "replace an existing installed component with the same id")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion install <dir|zip> [--force] [--json]")
		return ExitUsage
	}
	dir, cleanup, rerr := resolveMotionArg(rest[0])
	if cleanup != nil {
		defer cleanup()
	}
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	id, dst, check, ierr := timeline.InstallMotionPackage(dir, *force)
	if ierr != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": ierr.Error(), "id": id, "issues": check.Issues}
			_ = writeJSON(e.out, "vivat.cli-motion-install@1", payload)
		} else {
			fmt.Fprintln(e.err, ierr)
			for _, issue := range check.Issues {
				fmt.Fprintf(e.err, "  [%s] %s: %s\n", issue.Code, issue.Path, issue.Message)
			}
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-install@1", map[string]any{
			"ok": true, "id": id, "dir": dst, "files": check.Files, "codeBytes": check.CodeBytes,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed motion component %s → %s\n", id, dst)
	fmt.Fprintln(e.out, `use in a timeline: {"op":"add_overlay","kind":"motion","component":"`+id+`","at":0,"for":4}`)
	return ExitOK
}

func motionRemove(e *env, args []string) int {
	fs := newFlagSet("motion remove")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion remove <id> [--json]")
		return ExitUsage
	}
	if rerr := timeline.RemoveGlobalMotion(rest[0]); rerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-motion-remove@1", map[string]any{"ok": false, "error": rerr.Error()})
		} else {
			fmt.Fprintln(e.err, rerr)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-remove@1", map[string]any{"ok": true, "id": rest[0]})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed motion component %s\n", rest[0])
	return ExitOK
}

func motionPack(e *env, args []string) int {
	fs := newFlagSet("motion pack")
	out := fs.String("out", "", "output .zip path (default <id>.vivat-motion.zip)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion pack <dir> [--out pack.zip] [--json]")
		return ExitUsage
	}
	path, perr := timeline.PackMotionPackage(rest[0], *out)
	if perr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-motion-pack@1", map[string]any{"ok": false, "error": perr.Error()})
		} else {
			fmt.Fprintln(e.err, perr)
		}
		return ExitError
	}
	var size int64
	if st, serr := os.Stat(path); serr == nil {
		size = st.Size()
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-pack@1", map[string]any{"ok": true, "out": path, "bytes": size})
	} else {
		fmt.Fprintf(e.out, "packed %s (%d bytes)\n", path, size)
	}
	return ExitOK
}

func motionTest(e *env, args []string) int {
	fs := newFlagSet("motion test")
	out := fs.String("out", "", "write the storyboard to this path (format follows .png/.jpg/.jpeg)")
	width := fs.Int("width", 1280, "test composition width")
	height := fs.Int("height", 720, "test composition height")
	duration := fs.Float64("duration", 0, "test overlay duration in seconds (0 = manifest defaultDuration)")
	save := fs.Bool("save", false, "store the storyboard in the asset library (default: scratch file only, not added to the library)")
	noSave := fs.Bool("no-save", false, "do not add the storyboard to the asset library (default; kept for compatibility)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion test <dir|id> [--out preview.png|preview.jpg] [--width 1280] [--height 720] [--duration S] [--save] [--no-save] [--json]")
		return ExitUsage
	}
	dir, cleanup, rerr := resolveMotionArg(rest[0])
	if cleanup != nil {
		defer cleanup()
	}
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	check := timeline.ValidateMotionPackage(dir)
	if !check.OK || check.ID == "" {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-motion-test@1", map[string]any{"ok": false, "error": "motion package validation failed", "issues": check.Issues})
		} else {
			fmt.Fprintf(e.err, "motion component %s failed validation:\n", dir)
			for _, issue := range check.Issues {
				fmt.Fprintf(e.err, "  [%s] %s: %s\n", issue.Code, issue.Path, issue.Message)
			}
		}
		return ExitError
	}
	if *width < 2 || *height < 2 {
		fmt.Fprintln(e.err, "width and height must be >= 2")
		return ExitUsage
	}
	dur := *duration
	if dur <= 0 {
		if n, ok := timeline.MotionDefaultDuration(check.Manifest); ok {
			dur = n
		}
	}
	if dur <= 0 {
		dur = 4
	}
	tmp, terr := os.MkdirTemp("", "vivat-motion-test-")
	if terr != nil {
		fmt.Fprintln(e.err, terr)
		return ExitError
	}
	defer os.RemoveAll(tmp)
	if cerr := copyDirInto(dir, filepath.Join(tmp, "templates", filepath.FromSlash(check.ID))); cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	doc := &timeline.Document{
		Width: *width, Height: *height, FPS: 30, Name: "motion-test",
		Tracks: []timeline.Track{{
			Kind: "graphics",
			Overlays: []timeline.Overlay{{
				ID: "m1", Kind: "motion", ComponentID: check.ID, At: 0, For: dur,
			}},
		}},
	}
	if werr := os.WriteFile(filepath.Join(tmp, timeline.DefaultSourceFile), []byte(timeline.PrintTLML(doc)), 0o644); werr != nil {
		fmt.Fprintln(e.err, werr)
		return ExitError
	}
	start := dur * 0.08
	end := dur * 0.98
	every := math.Max(0.25, (end-start)/3)
	if every > dur*0.35 {
		every = dur * 0.3
	}
	format := ""
	switch strings.ToLower(filepath.Ext(*out)) {
	case ".jpg", ".jpeg":
		format = "jpeg"
	case ".png":
		format = "png"
	}
	opts := timeline.StoryboardOptions{
		DocumentPath: tmp, Every: every, Start: start, End: end,
		Columns: 2, TileWidth: 480, Timeout: 60 * time.Second, Format: format, AllowFontFallback: true,
	}
	res, handled, berr := renderhost.TryStoryboard(context.Background(), opts)
	if !handled {
		host, herr := render.New()
		if herr != nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-motion-test@1", map[string]any{"ok": false, "error": herr.Error()})
			} else {
				fmt.Fprintln(e.err, herr)
			}
			return ExitError
		}
		defer host.Close()
		res, berr = timeline.Storyboard(context.Background(), host, opts)
	}
	if berr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-motion-test@1", map[string]any{"ok": false, "error": berr.Error(), "id": check.ID})
		} else {
			fmt.Fprintln(e.err, "motion test render failed:", berr)
		}
		return ExitError
	}
	outPath := strings.TrimSpace(*out)
	if outPath != "" {
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	var asset *assets.Asset
	if *save && !*noSave {
		a, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render"})
		if aerr != nil {
			fmt.Fprintln(e.err, aerr)
			return ExitError
		}
		asset = &a
	}
	if asset == nil && outPath == "" {
		dir, derr := config.NewScratchDir("motion-test")
		if derr != nil {
			fmt.Fprintln(e.err, derr)
			return ExitError
		}
		ext := assets.ExtForMime(res.Mime)
		if ext == "" {
			ext = ".png"
		}
		outPath = filepath.Join(dir, "motion-test"+ext)
		if werr := os.WriteFile(outPath, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "id": check.ID, "width": *width, "height": *height, "duration": dur,
			"frames": len(res.Times), "times": res.Times, "columns": res.Columns,
			"mime": res.Mime, "bytes": len(res.Image), "saved": asset != nil, "asset": asset, "out": *out,
			"path": outPath, "scratch": asset == nil && strings.TrimSpace(*out) == "",
		}
		if len(res.Warnings) > 0 {
			payload["warnings"] = res.Warnings
		}
		_ = writeJSON(e.out, "vivat.cli-motion-test@1", payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "tested %s: %d frame(s) across %.2fs (%dx%d)\n", check.ID, len(res.Times), dur, *width, *height)
	for _, tm := range res.Times {
		fmt.Fprintf(e.out, "  t=%.2fs\n", tm)
	}
	if asset != nil {
		fmt.Fprintf(e.out, "asset: %s\n", asset.ID)
	}
	if outPath != "" && outPath != strings.TrimSpace(*out) {
		fmt.Fprintf(e.out, "preview: %s (scratch file, not in the asset library; --save stores it)\n", outPath)
	} else if outPath != "" {
		fmt.Fprintf(e.out, "preview: %s\n", outPath)
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	return ExitOK
}

func copyDirInto(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			if rel == "." {
				return os.MkdirAll(dst, 0o755)
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		out := filepath.Join(dst, rel)
		if werr := os.MkdirAll(filepath.Dir(out), 0o755); werr != nil {
			return werr
		}
		return os.WriteFile(out, data, 0o644)
	})
}
