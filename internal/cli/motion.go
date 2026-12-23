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

const motionUsage = `usage: vivat motion list|show|scaffold|validate|test|install|remove|pack|dir

  vivat motion list [--json]                                  built-in + globally installed motion plugins ($VIVAT_HOME/motion)
  vivat motion show <id> [--json]                             inspect one component manifest/source
  vivat motion scaffold <namespace/name> [--three] [--out dir] [--force]
                                                             create component.json + component.js starter (default: install dir)
  vivat motion validate <dir|id> [--json]                    manifest/schema + forbidden-API checks
  vivat motion test <dir|id> [--out preview.png] [--width W] [--height H] [--duration S] [--json]
                                                             render a storyboard of default params (needs Chromium)
  vivat motion install <dir|zip> [--force] [--json]          validate and install into $VIVAT_HOME/motion/<id>
  vivat motion remove <id> [--json]                          remove an installed motion plugin
  vivat motion pack <dir> [--out pack.zip] [--json]          package a validated motion component as a zip
  vivat motion dir                                            print $VIVAT_HOME/motion

Global motion plugins use ids like "acme/price-tag". Put component.json + component.js in
$VIVAT_HOME/motion/<namespace>/<name>/ (or install with "vivat motion install"). They are then
available from every timeline via add_overlay kind=motion component="<id>", "vivat timeline
components", preview, snapshot, storyboard and export. The builtin/ namespace is reserved.

component.json fields: id, version, three (bool), fontFamily (safe catalog id, default
noto-sans-sc), defaultDuration (seconds), defaultBox {x,y,w,h}, contentParams [{key,label,type,
default,min,max,step,options}], params [...]. component.js registers the renderer with
window.CraftMotion.define({ mount(host, params), renderFrame(time), dispose() }) and must be
deterministic (no Date/performance/random/timers/fetch/eval).

Rendering constraints: the component gets host.canvas (OffscreenCanvas), host.width/height,
host.fontFamily, optional host.THREE (when three=true). mount/renderFrame may not use eval,
new Function, fetch, XMLHttpRequest, WebSocket, importScripts, timers or Math.random.`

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
		ID       string         `json:"id"`
		Source   string         `json:"source"` // builtin | global
		Dir      string         `json:"dir,omitempty"`
		Valid    bool           `json:"valid,omitempty"`
		Manifest map[string]any `json:"manifest,omitempty"`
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
	if strings.HasPrefix(id, "builtin/") {
		for _, m := range timeline.BuiltinMotions() {
			if m.ID == id {
				payload := map[string]any{"ok": true, "id": m.ID, "source": "builtin", "manifest": m.Manifest}
				if *asJSON {
					_ = writeJSON(e.out, "vivat.cli-motion-show@1", payload)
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
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-motion-show@1", payload)
		if !check.OK {
			return ExitError
		}
		return ExitOK
	}
	data, _ := json.MarshalIndent(check.Manifest, "", "  ")
	fmt.Fprintf(e.out, "%s (global: %s)\n%s\n", id, dir, data)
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
			"next":  []string{"edit component.js", "vivat motion validate " + dir, "vivat motion test " + dir + " --out preview.png"},
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created %s motion component %s\n", map[bool]string{true: "Three.js", false: "Canvas2D"}[*three], id)
	fmt.Fprintf(e.out, "  %s\n  %s\n", filepath.Join(dir, "component.json"), filepath.Join(dir, "component.js"))
	fmt.Fprintln(e.out, "next: edit component.js → vivat motion validate "+dir+" → vivat motion test "+dir+" --out preview.png")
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
	out := fs.String("out", "", "write the storyboard PNG to this path")
	width := fs.Int("width", 1280, "test composition width")
	height := fs.Int("height", 720, "test composition height")
	duration := fs.Float64("duration", 0, "test overlay duration in seconds (0 = manifest defaultDuration)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat motion test <dir|id> [--out preview.png] [--width 1280] [--height 720] [--duration S] [--json]")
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
	opts := timeline.StoryboardOptions{
		DocumentPath: tmp, Every: every, Start: start, End: end,
		Columns: 2, TileWidth: 480, Timeout: 60 * time.Second, AllowFontFallback: true,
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
	if *out != "" {
		if werr := os.WriteFile(*out, res.Image, 0o644); werr != nil {
			fmt.Fprintln(e.err, werr)
			return ExitError
		}
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render"})
	if aerr != nil {
		fmt.Fprintln(e.err, aerr)
		return ExitError
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "id": check.ID, "width": *width, "height": *height, "duration": dur,
			"frames": len(res.Times), "times": res.Times, "columns": res.Columns,
			"mime": res.Mime, "bytes": len(res.Image), "asset": asset, "out": *out,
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
	if *out != "" {
		fmt.Fprintf(e.out, "preview: %s\n", *out)
	}
	fmt.Fprintf(e.out, "asset: %s\n", asset.ID)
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
