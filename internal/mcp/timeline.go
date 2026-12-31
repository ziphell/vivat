package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/subtitles"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

// BuildContentHandlers returns the tools that answer with rich MCP content
// blocks (text + image) instead of a single text block.
func BuildContentHandlers() map[string]ContentHandler {
	m := map[string]ContentHandler{
		"vivat_timeline": handleTimeline,
	}
	for _, pt := range toolbox.PluginTools() {
		def := pt
		base := m[def.BaseTool]
		if base == nil {
			continue
		}
		name := def.Name
		m[name] = func(ctx context.Context, args map[string]any) ([]map[string]any, bool) {
			return base(ctx, toolbox.ResolvePluginToolArgs(def, args))
		}
	}
	return m
}

func timelineText(fields map[string]any, isError bool) ([]map[string]any, bool) {
	return []map[string]any{{"type": "text", "text": jsonPayload("vivat.mcp-timeline@1", fields)}}, isError
}

// timelineRemotePathGuard answers upload_required when a remote caller passes
// a path that does not exist on the server; ok=false for local callers or
// server-side paths.
func timelineRemotePathGuard(ctx context.Context, p string) ([]map[string]any, bool) {
	if !RemotePathMissing(ctx, p) {
		return nil, false
	}
	if fields, ok := UploadRequiredFields(ctx, "attachment", "", remoteBaseName(p), ""); ok {
		return timelineText(fields, true)
	}
	return timelineText(map[string]any{"ok": false, "error": "local file path does not exist on the server: " + p}, true)
}

func argFloat(args map[string]any, key string, def float64) float64 {
	switch v := args[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return def
}

// timelineBrowserAvailable is the browser capability check for rendering
// actions (overridable in tests).
var timelineBrowserAvailable = func() bool { return browser.Resolve().Found }

// resolveTimelineTargetArg resolves the path or project+timeline arguments to
// a timeline directory/source path, returning a user-facing error message.
func resolveTimelineTargetArg(args map[string]any) (string, string) {
	path := argString(args, "path")
	projectRoot := argString(args, "project")
	timelineID := argString(args, "timeline")
	if path != "" && (projectRoot != "" || timelineID != "") {
		return "", "give either path, or project + timeline (not both)"
	}
	if path == "" && (projectRoot != "" || timelineID != "") {
		if projectRoot == "" || timelineID == "" {
			return "", "project and timeline must be given together (project name/id + timeline id)"
		}
		p, perr := project.ResolveStoredProject(projectRoot)
		if perr != nil {
			return "", perr.Error()
		}
		ref, rerr := p.TimelineByName(timelineID)
		if rerr != nil {
			return "", rerr.Error()
		}
		path = ref.SourcePath
	}
	if path == "" {
		return "", "path is required (a timeline path, project/timeline, a unique timeline id/name or project name, or project + timeline)"
	}
	if _, _, serr := timeline.ResolveSource(path); serr == nil {
		return path, ""
	}
	if looksLikeTimelinePath(path) {
		return path, ""
	}
	target, terr := project.ResolveTimelineSpec(path)
	if terr != nil {
		if errors.Is(terr, project.ErrNotFound) {
			// Let the handler report the path/flag problem itself when it isn't a store reference.
			return path, ""
		}
		return "", terr.Error()
	}
	return target.SourcePath(), ""
}

// looksLikeTimelinePath reports whether an argument should be treated as a filesystem path rather
// than a project-store reference.
func looksLikeTimelinePath(arg string) bool {
	return strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, `\`) ||
		(len(arg) >= 2 && arg[1] == ':') || strings.Contains(arg, `\`)
}

func handleTimeline(ctx context.Context, args map[string]any) ([]map[string]any, bool) {
	action := strings.ToLower(strings.TrimSpace(argString(args, "action")))
	// timeline_tool verb aliases.
	switch action {
	case "component":
		action = "components"
	case "poster":
		action = "snapshot"
	case "subtitles":
		action = "srt_export"
	case "help":
		action = "vocabulary"
	}
	if action == "vocabulary" || action == "vocab" {
		fields := map[string]any{}
		if data, err := json.Marshal(timeline.Vocabulary()); err == nil {
			_ = json.Unmarshal(data, &fields)
		}
		fields["ok"] = true
		return timelineText(fields, false)
	}
	if action == "templates" {
		category := argString(args, "category")
		list := make([]timeline.TextTemplate, 0)
		for _, tpl := range timeline.Templates() {
			if category != "" && tpl.Category != category {
				continue
			}
			list = append(list, tpl)
		}
		return timelineText(map[string]any{"ok": true, "categories": timeline.TemplateCategories(), "count": len(list), "templates": list}, false)
	}
	if action == "fonts" || action == "components" {
		baseDir := ""
		path := strings.TrimSpace(argString(args, "path"))
		if path != "" || argString(args, "project") != "" || argString(args, "timeline") != "" {
			resolved, perr := resolveTimelineTargetArg(args)
			if perr != "" {
				return timelineText(map[string]any{"ok": false, "error": perr}, true)
			}
			if _, dir, derr := timeline.ResolveSource(resolved); derr == nil {
				baseDir = dir
			}
		}
		if action == "fonts" {
			fonts := timeline.FontCatalogStatus(baseDir)
			return timelineText(map[string]any{"ok": true, "default": timeline.DefaultFontID(), "count": len(fonts), "fonts": fonts}, false)
		}
		sources := timeline.MotionSourcesFor(baseDir)
		builtin := map[string]bool{}
		for _, m := range timeline.BuiltinMotions() {
			builtin[m.ID] = true
		}
		ids := make([]string, 0, len(sources))
		for id := range sources {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		list := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			src, _ := sources[id].(map[string]any)
			manifest, _ := src["manifest"].(map[string]any)
			list = append(list, map[string]any{"id": id, "builtin": builtin[id], "manifest": manifest})
		}
		return timelineText(map[string]any{"ok": true, "count": len(list), "components": list}, false)
	}
	if action == "create" || action == "new" || action == "init" {
		return timelineCreateMCP(args)
	}
	path, perr := resolveTimelineTargetArg(args)
	if perr != "" {
		return timelineText(map[string]any{"ok": false, "error": perr}, true)
	}
	needsBrowser := action == "snapshot" || action == "storyboard" || action == "analyze" || action == "beats" || action == "loudness" || action == "bake" || (action == "check" && argBool(args, "render"))
	if action == "export" {
		_, hasStatus := args["status"]
		needsBrowser = !hasStatus && strings.TrimSpace(argString(args, "cancel")) == ""
	}
	if needsBrowser && !timelineBrowserAvailable() {
		return timelineText(map[string]any{"ok": false, "error": "action " + action + " needs the system Chromium for rendering (none found — see `vivat browser status`); pure timeline actions (state, apply, check, templates, fonts, fcpxml, jianying, …) work without it"}, true)
	}
	switch action {
	case "state":
		return timelineStateMCP(path, args)
	case "read":
		return timelineReadMCP(path, args)
	case "grep":
		return timelineGrepMCP(path, args)
	case "at":
		return timelineAtMCP(path, args)
	case "refs":
		return timelineRefsMCP(path, args)
	case "apply":
		return timelineApplyMCP(ctx, path, args)
	case "snapshot":
		return timelineSnapshotMCP(ctx, path, args)
	case "storyboard":
		return timelineStoryboardMCP(ctx, path, args)
	case "analyze":
		return timelineAnalyzeMCP(ctx, path, args)
	case "export":
		return timelineExportMCP(ctx, path, args)
	case "bake":
		return timelineBakeMCP(ctx, path, args)
	case "probe":
		src := strings.TrimSpace(argString(args, "src"))
		if src == "" {
			return timelineText(map[string]any{"ok": false, "error": "probe needs src (a media file)"}, true)
		}
		if out, handled := timelineRemotePathGuard(ctx, src); handled {
			return out, true
		}
		info := timeline.ProbeResolved(filepath.Dir(path), src)
		fields := map[string]any{}
		if data, merr := json.Marshal(info); merr == nil {
			_ = json.Unmarshal(data, &fields)
		}
		fields["ok"] = info.Duration != nil
		return timelineText(fields, info.Duration == nil)
	case "beats":
		if src := strings.TrimSpace(argString(args, "src")); src != "" {
			if out, handled := timelineRemotePathGuard(ctx, src); handled {
				return out, true
			}
		}
		return timelineBeatsMCP(path, args)
	case "loudness":
		if src := strings.TrimSpace(argString(args, "src")); src != "" {
			if out, handled := timelineRemotePathGuard(ctx, src); handled {
				return out, true
			}
		}
		return timelineLoudnessMCP(path, args)
	case "check", "validate":
		report := timeline.CheckFile(path)
		if argBool(args, "render") {
			host, herr := newRenderHost()
			if herr != nil {
				report.Issues = append(report.Issues, timeline.CheckIssue{Severity: "error", Code: "no-renderer", Message: herr.Error()})
				report.OK = false
			} else {
				opts := timeline.RenderCheckOptions{
					Start: argFloat(args, "from", 0), End: argFloat(args, "to", 0), Every: argFloat(args, "every", 0),
				}
				opts.Samples = argInt(args, "samples")
				if ats := argFloatSlice(args, "at"); len(ats) > 0 {
					opts.At = ats
				} else if v, ok := args["at"].(float64); ok {
					opts.At = []float64{v}
				}
				issues, info, rerr := timeline.RunRenderCheckWithOptions(ctx, host, path, opts)
				host.Close()
				if rerr != nil {
					report.Issues = append(report.Issues, timeline.CheckIssue{Severity: "error", Code: "render-failed", Message: rerr.Error()})
					report.OK = false
				} else {
					report.Issues = append(report.Issues, issues...)
					report.Render = info
					for _, issue := range issues {
						if issue.Severity == "error" {
							report.OK = false
						}
					}
					if info != nil && !info.Deterministic {
						report.OK = false
					}
				}
			}
		}
		fields := map[string]any{}
		if data, merr := json.Marshal(report); merr == nil {
			_ = json.Unmarshal(data, &fields)
		}
		return timelineText(fields, !report.OK)
	case "preview":
		// The link is served by the `vivat serve` daemon (auto-started when none
		// is running): one port, one auth surface, valid for the token TTL and
		// reachable wherever serve is. No in-process fallback: a loopback server
		// tied to this MCP process dies with the agent session, and over remote
		// HTTP a loopback link is unreachable anyway. CLI `--ephemeral` stays
		// for explicit one-off use.
		link, lerr := timeline.EnsureDaemonPreview(config.Home(), path, time.Hour)
		if lerr != nil {
			return timelineText(map[string]any{
				"ok": false,
				"error": "timeline preview needs the vivat serve daemon: " + lerr.Error() +
					" (start `vivat serve`, or use `vivat timeline preview <dir> --ephemeral` on that machine for a one-off loopback server)",
			}, true)
		}
		return timelineText(map[string]any{
			"ok": true, "mode": "daemon", "source": link.Source, "dir": link.Dir,
			"url": RewriteRemoteURL(ctx, link.URL), "port": link.Port, "expiresAt": link.ExpiresAt,
		}, false)
	case "srt_import", "srt_add":
		if p := strings.TrimSpace(argString(args, "srt_path")); p != "" {
			if out, handled := timelineRemotePathGuard(ctx, p); handled {
				return out, true
			}
		}
		return timelineSRTImportMCP(path, args)
	case "srt_export":
		return timelineSRTExportMCP(path, argString(args, "track"))
	case "jianying":
		return timelineJianyingMCP(path, args)
	case "jianying_otio", "jianying-otio":
		if cover := strings.TrimSpace(argString(args, "cover")); cover != "" {
			if out, handled := timelineRemotePathGuard(ctx, cover); handled {
				return out, true
			}
		}
		return timelineJianyingOtioMCP(ctx, path, args)
	case "fcpxml":
		file, _, ferr := timeline.ResolveSource(path)
		if ferr != nil {
			return timelineText(map[string]any{"ok": false, "error": ferr.Error()}, true)
		}
		doc, _, lerr := timeline.Load(path)
		if lerr != nil {
			return timelineText(map[string]any{"ok": false, "error": lerr.Error()}, true)
		}
		dir := filepath.Dir(file)
		asset, aerr := assets.NewStore(config.Home()).PutBytes([]byte(timeline.ToFcpxml(doc, timeline.FcpxmlOptions{
			FileFor: func(src string) string { return timeline.ResolveSrc(dir, src) },
		})), "application/xml", assets.Source{Kind: "export"})
		if aerr != nil {
			return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
		}
		text := jsonPayload("vivat.mcp-timeline@1", map[string]any{"ok": true, "asset": asset, "path": assetFilePath(asset.ID), "bytes": asset.Size, "fidelity": timeline.TimelineFidelity(doc)})
		return []map[string]any{{"type": "text", "text": text}, assetLinkBlock(asset, ".fcpxml", "vivat fcpxml export", int(asset.Size))}, false
	default:
		return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("unknown action %q (state|apply|snapshot|storyboard|analyze|export|bake|srt_import|srt_export|check|vocabulary|preview|probe|beats|loudness|templates|fonts|fcpxml|components|jianying|jianying_otio)", action)}, true)
	}
}

func timelineSummary(doc *timeline.Document) map[string]any {
	s := doc.Summary()
	return map[string]any{
		"width": s.Width, "height": s.Height, "fps": s.FPS, "revision": s.Revision, "duration": s.Duration,
		"tracks": s.Tracks, "clips": s.Clips, "overlays": s.Overlays,
	}
}

func timelineStateMCP(path string, args map[string]any) ([]map[string]any, bool) {
	doc, warnings, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	sum, serr := doc.SummaryWithOptions(timeline.SummaryOptions{
		Track:  argString(args, "track"),
		Kind:   argString(args, "kind"),
		From:   argFloat(args, "from", 0),
		To:     argFloat(args, "to", 0),
		Limit:  argInt(args, "limit"),
		NoText: argBool(args, "no_text"),
	})
	if serr != nil {
		return timelineText(map[string]any{"ok": false, "error": serr.Error()}, true)
	}
	fields := map[string]any{}
	if raw, merr := json.Marshal(sum); merr == nil {
		_ = json.Unmarshal(raw, &fields)
	}
	fields["ok"] = true
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	return timelineText(fields, false)
}

func timelineReadMCP(path string, args map[string]any) ([]map[string]any, bool) {
	id := strings.TrimSpace(argString(args, "id"))
	if id == "" {
		return timelineText(map[string]any{"ok": false, "error": "action=read needs id (a clip, overlay, track or marker id from state)"}, true)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	view, rerr := timeline.ReadEntity(doc, id)
	if rerr != nil {
		return timelineText(map[string]any{"ok": false, "error": rerr.Error()}, true)
	}
	return timelineText(map[string]any{"ok": true, "result": view}, false)
}

func timelineGrepMCP(path string, args map[string]any) ([]map[string]any, bool) {
	pattern := strings.TrimSpace(argString(args, "pattern"))
	if pattern == "" {
		return timelineText(map[string]any{"ok": false, "error": "action=grep needs pattern (literal text: overlay text, src, generation, marker names)"}, true)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	res, gerr := timeline.GrepTimeline(doc, timeline.TimelineGrepOptions{
		Pattern: pattern, Kind: argString(args, "what"), CaseSensitive: argBool(args, "case_sensitive"), Limit: argInt(args, "limit"),
	})
	if gerr != nil {
		return timelineText(map[string]any{"ok": false, "error": gerr.Error()}, true)
	}
	return timelineText(map[string]any{"ok": true, "result": res}, false)
}

func timelineAtMCP(path string, args map[string]any) ([]map[string]any, bool) {
	t := argFloat(args, "at", -1)
	if t < 0 {
		return timelineText(map[string]any{"ok": false, "error": "action=at needs at (timeline time in seconds)"}, true)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	res, aerr := timeline.ItemsAt(doc, t)
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	return timelineText(map[string]any{"ok": true, "result": res}, false)
}

func timelineRefsMCP(path string, args map[string]any) ([]map[string]any, bool) {
	target := strings.TrimSpace(argString(args, "id"))
	if target == "" {
		return timelineText(map[string]any{"ok": false, "error": "action=refs needs id (an entity id, asset:<id>, or a source path fragment)"}, true)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	res, rerr := timeline.BuildTimelineRefs(doc, target)
	if rerr != nil {
		return timelineText(map[string]any{"ok": false, "error": rerr.Error()}, true)
	}
	return timelineText(map[string]any{"ok": true, "result": res}, false)
}

func timelineApplyMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	file, _, err := timeline.ResolveSource(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	info, err := os.Stat(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	doc, warnings, err := timeline.ParseTLML(string(before))
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	rawOps, ok := args["ops"].([]any)
	if !ok || len(rawOps) == 0 {
		return timelineText(map[string]any{"ok": false, "error": "ops is required for action apply (array of operation objects)"}, true)
	}
	ops := make([]timeline.Op, 0, len(rawOps))
	var opPaths []string
	for i, item := range rawOps {
		m, ok := item.(map[string]any)
		if !ok {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("ops[%d] is not an object", i)}, true)
		}
		// File-bearing op fields: clip/overlay sources (src), subtitle files
		// (path), and replace_source's from/to with their old/new aliases.
		for _, key := range []string{"src", "path", "from", "to", "old", "new"} {
			if v, _ := m[key].(string); strings.TrimSpace(v) != "" {
				opPaths = append(opPaths, v)
			}
		}
		ops = append(ops, timeline.Op(m))
	}
	for _, p := range opPaths {
		if out, handled := timelineRemotePathGuard(ctx, p); handled {
			return out, true
		}
	}
	if _, has := args["expected_revision"]; has {
		expected := argInt(args, "expected_revision")
		if doc.Revision != expected {
			return timelineText(map[string]any{
				"ok": false, "error": fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, expected),
				"revision": doc.Revision, "expectedRevision": expected,
			}, true)
		}
	}
	applyOpts, closeHost := timeline.ApplyServices(filepath.Dir(file))
	defer closeHost()
	next, notes, err := timeline.ApplyWithOptions(doc, ops, applyOpts)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error(), "revision": doc.Revision}, true)
	}
	next = timeline.QuantizeDocument(next)
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(before), after)
	dryRun := argBool(args, "dry_run")
	written := false
	if !dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
		}
		written = true
	}
	fields := map[string]any{
		"ok":               true,
		"path":             file,
		"applied":          len(ops),
		"notes":            notes,
		"previousRevision": doc.Revision,
		"revision":         next.Revision,
		"dryRun":           dryRun,
		"written":          written,
		"changed":          diff != "",
		"createdIds":       timeline.CreatedIDsBetween(doc, next),
	}
	if diff != "" {
		fields["diff"] = diff
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	if label := strings.TrimSpace(argString(args, "label")); label != "" {
		fields["label"] = label
	}
	return timelineText(fields, false)
}

func newRenderHost() (*render.Host, error) {
	// Shared per-process host: the MCP server keeps one headless browser
	// warm across tool calls.
	return render.Shared()
}

// assetFilePath returns the absolute blob path of a stored asset ("" if unknown).
func assetFilePath(id string) string {
	p, err := assets.NewStore(config.Home()).BlobPath(id)
	if err != nil {
		return ""
	}
	if abs, aerr := pathx.Abs(p); aerr == nil {
		p = abs
	}
	return p
}

// fileURI renders an absolute path as a file:// URI (spaces and non-ASCII escaped).
func fileURI(abs string) string {
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

// assetLinkBlock is the pointer an agent can actually use: a file:// URI to the
// stored blob (plus its asset id in the description). Tools never hand the
// agent raw file bytes — an agent works with references (path or asset:<id>).
// scratchLinkBlock links to a scratch preview file (not in the asset library).
func scratchLinkBlock(path, mime, title string, size int) map[string]any {
	uri := ""
	if strings.TrimSpace(path) != "" {
		uri = fileURI(path)
	}
	return map[string]any{
		"type":        "resource_link",
		"uri":         uri,
		"name":        filepath.Base(path),
		"title":       title,
		"description": fmt.Sprintf("%s — %s, %d bytes, scratch file (not in the asset library). File: %s — pass save=true to store it as an asset.", title, mime, size, path),
		"mimeType":    mime,
		"size":        size,
	}
}

func assetLinkBlock(asset assets.Asset, ext, title string, size int) map[string]any {
	local := assetFilePath(asset.ID)
	uri := ""
	if local != "" {
		uri = fileURI(local)
	}
	description := fmt.Sprintf("%s — %s, %d bytes, asset id %s (use asset:%s in vivat commands or `vivat asset get %s --out file`).", title, asset.Mime, size, asset.ID, asset.ID, asset.ID)
	if local != "" {
		description += " File: " + local
	}
	return map[string]any{
		"type":        "resource_link",
		"uri":         uri,
		"name":        asset.ID + ext,
		"title":       title,
		"description": description,
		"mimeType":    asset.Mime,
		"size":        size,
	}
}

func timelineSnapshotMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	at := argFloat(args, "at", 0)
	clipID := strings.TrimSpace(argString(args, "clip"))
	edge := strings.ToLower(strings.TrimSpace(argString(args, "edge")))
	if edge != "" && clipID == "" {
		return timelineText(map[string]any{"ok": false, "error": "edge needs clip <id>"}, true)
	}
	if edge != "" && edge != "first" && edge != "last" {
		return timelineText(map[string]any{"ok": false, "error": "edge must be first or last"}, true)
	}
	if clipID != "" {
		if _, hasAt := args["at"]; hasAt {
			return timelineText(map[string]any{"ok": false, "error": "use at (timeline seconds) or clip, not both"}, true)
		}
		doc, _, lerr := timeline.Load(path)
		if lerr != nil {
			return timelineText(map[string]any{"ok": false, "error": lerr.Error()}, true)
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
			return timelineText(map[string]any{"ok": false, "error": "no clip " + clipID + " in this timeline"}, true)
		}
		fps := doc.FPS
		if fps <= 0 {
			fps = 30
		}
		if edge == "last" {
			at = target.At + math.Max(0, target.For-1/fps)
		} else {
			at = target.At
		}
	}
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	res, err := timeline.Snapshot(ctx, host, timeline.SnapshotOptions{
		DocumentPath: path, At: at, MaxEdge: argInt(args, "max_edge"), Transparent: argBool(args, "transparent"),
		Format:  argString(args, "format"),
		Timeout: 90 * time.Second,
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	mime := res.Mime
	if mime == "" {
		mime = "image/jpeg"
	}
	save := argBool(args, "save")
	fields := map[string]any{
		"ok": true, "at": res.At, "width": res.Width, "height": res.Height, "mime": mime,
		"bytes": len(res.Image), "saved": save,
	}
	var link map[string]any
	if save {
		asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, mime, assets.Source{Kind: "render"})
		if aerr != nil {
			return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
		}
		fields["asset"] = asset
		fields["path"] = assetFilePath(asset.ID)
		linkExt := assets.ExtForMime(mime)
		if linkExt == "" {
			linkExt = ".jpg"
		}
		link = assetLinkBlock(asset, linkExt, fmt.Sprintf("vivat snapshot at %.2fs", res.At), len(res.Image))
	} else {
		dir, derr := config.NewScratchDir("mcp-snapshot")
		if derr != nil {
			return timelineText(map[string]any{"ok": false, "error": derr.Error()}, true)
		}
		ext := assets.ExtForMime(mime)
		if ext == "" {
			ext = ".jpg"
		}
		path := filepath.Join(dir, fmt.Sprintf("snapshot-%.2fs%s", res.At, ext))
		if werr := os.WriteFile(path, res.Image, 0o644); werr != nil {
			return timelineText(map[string]any{"ok": false, "error": werr.Error()}, true)
		}
		fields["path"] = path
		fields["scratch"] = true
		link = scratchLinkBlock(path, mime, fmt.Sprintf("vivat snapshot at %.2fs", res.At), len(res.Image))
	}
	if len(res.Warnings) > 0 {
		fields["warnings"] = res.Warnings
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	return []map[string]any{
		{"type": "text", "text": text},
		link,
	}, false
}

func timelineExportMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	// background job queries / control under the same action
	if raw, has := args["status"]; has {
		target := "all"
		if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
			target = strings.TrimSpace(s)
		}
		if target == "all" || target == "*" {
			jobs, jerr := exportjob.List()
			if jerr != nil {
				return timelineText(map[string]any{"ok": false, "error": jerr.Error()}, true)
			}
			return timelineText(map[string]any{"ok": true, "count": len(jobs), "jobs": jobs}, false)
		}
		job, jerr := exportjob.Get(target)
		if jerr != nil {
			return timelineText(map[string]any{"ok": false, "error": jerr.Error()}, true)
		}
		return timelineText(map[string]any{"ok": true, "job": job}, false)
	}
	if cancel := strings.TrimSpace(argString(args, "cancel")); cancel != "" {
		job, cerr := exportjob.Cancel(cancel)
		if cerr != nil {
			return timelineText(map[string]any{"ok": false, "error": cerr.Error()}, true)
		}
		return timelineText(map[string]any{"ok": true, "job": job}, false)
	}
	if argBool(args, "background") {
		presetID := strings.ToLower(strings.TrimSpace(argString(args, "preset")))
		if strings.Contains(presetID, ",") {
			return timelineText(map[string]any{"ok": false, "error": "background export takes one preset per call"}, true)
		}
		if presetID == "" {
			presetID = "project"
		}
		if _, ok := timeline.FindExportPreset(presetID); !ok {
			ids := make([]string, 0)
			for _, p := range timeline.ExportPresets() {
				ids = append(ids, p.ID)
			}
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("unknown preset %q (choose: %s)", presetID, strings.Join(ids, ", "))}, true)
		}
		container := strings.ToLower(strings.TrimSpace(argString(args, "container")))
		if container == "" {
			container = "mp4"
		}
		if container != "mp4" && container != "webm" && container != "mp3" && container != "gif" && container != "webp" {
			return timelineText(map[string]any{"ok": false, "error": "--container must be mp4, webm, mp3, gif or webp"}, true)
		}
		if (container == "gif" || container == "webp") && argBool(args, "audio_only") {
			return timelineText(map[string]any{"ok": false, "error": "--container " + container + " renders a picture; drop --audio-only"}, true)
		}
		if argBool(args, "transparent") && container != "webm" {
			if container == "gif" || container == "webp" {
				return timelineText(map[string]any{"ok": false, "error": "container " + container + " is already transparent; drop transparent"}, true)
			}
			return timelineText(map[string]any{"ok": false, "error": "--transparent keeps alpha — export with container webm (VP9/VP8 alpha); MP4 has no alpha channel"}, true)
		}
		forwarded := make([]string, 0, 14)
		if v := argInt(args, "width"); v > 0 {
			forwarded = append(forwarded, "--width", fmt.Sprint(v))
		}
		if v := argInt(args, "height"); v > 0 {
			forwarded = append(forwarded, "--height", fmt.Sprint(v))
		}
		if v := argFloat(args, "fps", 0); v > 0 {
			forwarded = append(forwarded, "--fps", strconv.FormatFloat(v, 'f', -1, 64))
		}
		if v := argFloat(args, "bitrate", 0); v > 0 {
			forwarded = append(forwarded, "--bitrate", strconv.FormatFloat(v, 'f', -1, 64))
		}
		if v := argInt(args, "video_bitrate"); v > 0 {
			forwarded = append(forwarded, "--video-bitrate", fmt.Sprint(v))
		}
		if q := strings.TrimSpace(argString(args, "quality")); q != "" {
			forwarded = append(forwarded, "--quality", q)
		}
		if v := argFloat(args, "loudness", 0); v != 0 {
			forwarded = append(forwarded, "--loudness", strconv.FormatFloat(v, 'f', -1, 64))
		}
		if argBool(args, "audio_only") {
			forwarded = append(forwarded, "--audio-only")
		}
		if argBool(args, "transparent") {
			forwarded = append(forwarded, "--transparent")
		}
		_, hasFrom := args["from"]
		_, hasTo := args["to"]
		if hasFrom || hasTo {
			forwarded = append(forwarded, "--from", strconv.FormatFloat(argFloat(args, "from", 0), 'f', -1, 64))
			if hasTo {
				forwarded = append(forwarded, "--to", strconv.FormatFloat(argFloat(args, "to", 0), 'f', -1, 64))
			}
		}
		job, lerr := exportjob.Launch(path, presetID, container, forwarded, "")
		if lerr != nil {
			return timelineText(map[string]any{"ok": false, "error": lerr.Error()}, true)
		}
		return timelineText(map[string]any{"ok": true, "job": job, "jobs": []any{job}, "count": 1}, false)
	}
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	var settings timeline.ExportSettings
	if presetID := strings.TrimSpace(argString(args, "preset")); presetID != "" && !strings.EqualFold(presetID, "project") {
		preset, ok := timeline.FindExportPreset(presetID)
		if !ok {
			ids := make([]string, 0)
			for _, p := range timeline.ExportPresets() {
				ids = append(ids, p.ID)
			}
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("unknown preset %q (choose: %s)", presetID, strings.Join(ids, ", "))}, true)
		}
		settings = preset.Settings
	}
	if v := argInt(args, "width"); v > 0 {
		settings.Width = v
	}
	if v := argInt(args, "height"); v > 0 {
		settings.Height = v
	}
	if v := argFloat(args, "fps", 0); v > 0 {
		settings.FPS = v
	}
	if v := argFloat(args, "bitrate", 0); v > 0 {
		settings.Bitrate = int(v * 1000)
	}
	if v := argInt(args, "video_bitrate"); v > 0 {
		settings.Bitrate = v
	}
	if q := argString(args, "quality"); q != "" {
		settings.Quality = q
	}
	if v := argFloat(args, "loudness", 0); v != 0 {
		settings.LoudnessTarget = v
	}
	var exportRange *timeline.ExportRange
	_, hasFrom := args["from"]
	_, hasTo := args["to"]
	if hasFrom || hasTo {
		from := argFloat(args, "from", 0)
		to := argFloat(args, "to", 0)
		if !hasTo || to <= 0 {
			if doc, _, lerr := timeline.Load(path); lerr == nil {
				to = doc.Duration()
			}
		}
		exportRange = &timeline.ExportRange{From: from, To: to}
	}
	exportContainer := strings.ToLower(strings.TrimSpace(argString(args, "container")))
	if exportContainer == "" {
		exportContainer = "mp4"
	}
	if argBool(args, "transparent") && exportContainer != "webm" {
		if exportContainer == "gif" || exportContainer == "webp" {
			return timelineText(map[string]any{"ok": false, "error": "container " + exportContainer + " is already transparent; drop transparent"}, true)
		}
		return timelineText(map[string]any{"ok": false, "error": "--transparent keeps alpha — export with container webm (VP9/VP8 alpha); MP4 has no alpha channel"}, true)
	}
	tmpPath, terr := timeline.NewExportTempPath(filepath.Join(config.Home(), "tmp"))
	if terr != nil {
		return timelineText(map[string]any{"ok": false, "error": terr.Error()}, true)
	}
	defer os.Remove(tmpPath)
	res, err := timeline.Export(ctx, host, timeline.ExportOptions{
		DocumentPath:      path,
		Container:         exportContainer,
		Settings:          settings,
		Range:             exportRange,
		AudioOnly:         argBool(args, "audio_only"),
		Transparent:       argBool(args, "transparent"),
		Timeout:           30 * time.Minute,
		AllowFontFallback: argBool(args, "allow_font_fallback"),
		OutFile:           tmpPath,
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if strings.TrimSpace(res.Path) == "" {
		res.Path = tmpPath
	}
	asset, aerr := timeline.SaveExport(res, "", assets.Source{Kind: "render"})
	if aerr != nil {
		return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
	}
	fields := map[string]any{
		"ok": true, "container": res.Container, "mime": res.Mime, "bytes": res.Bytes,
		"chunks": res.Chunks, "duration": res.Duration, "asset": asset, "path": assetFilePath(asset.ID),
		"width": res.Width, "height": res.Height, "fps": res.FPS,
	}
	if res.Bitrate > 0 {
		fields["bitrate"] = res.Bitrate
	}
	if res.Quality != "" {
		fields["quality"] = res.Quality
	}
	if res.Loudness != nil {
		fields["loudness"] = res.Loudness
	}
	if exportRange != nil {
		fields["range"] = exportRange
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	ext := map[string]string{"mp4": ".mp4", "webm": ".webm", "mp3": ".mp3", "gif": ".gif", "webp": ".webp"}[res.Container]
	title := fmt.Sprintf("vivat export (%s, %.2fs)", res.Container, res.Duration)
	return []map[string]any{
		{"type": "text", "text": text},
		assetLinkBlock(asset, ext, title, res.Bytes),
	}, false
}

func timelineStoryboardMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	res, err := timeline.Storyboard(ctx, host, timeline.StoryboardOptions{
		DocumentPath:      path,
		Every:             argFloat(args, "every", 1),
		Start:             argFloat(args, "start", 0),
		End:               argFloat(args, "end", 0),
		Columns:           argInt(args, "columns"),
		TileWidth:         argInt(args, "tile_width"),
		Timeout:           90 * time.Second,
		AllowFontFallback: argBool(args, "allow_font_fallback"),
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	save := argBool(args, "save")
	fields := map[string]any{
		"ok": true, "frames": len(res.Times), "times": res.Times, "columns": res.Columns,
		"width": res.Width, "height": res.Height, "mime": res.Mime, "bytes": len(res.Image), "saved": save,
	}
	var link map[string]any
	if save {
		asset, aerr := assets.NewStore(config.Home()).PutBytes(res.Image, res.Mime, assets.Source{Kind: "render"})
		if aerr != nil {
			return timelineText(map[string]any{"ok": false, "error": aerr.Error()}, true)
		}
		fields["asset"] = asset
		fields["path"] = assetFilePath(asset.ID)
		link = assetLinkBlock(asset, ".png", fmt.Sprintf("vivat storyboard (%d frames)", len(res.Times)), len(res.Image))
	} else {
		dir, derr := config.NewScratchDir("mcp-storyboard")
		if derr != nil {
			return timelineText(map[string]any{"ok": false, "error": derr.Error()}, true)
		}
		ext := assets.ExtForMime(res.Mime)
		if ext == "" {
			ext = ".png"
		}
		path := filepath.Join(dir, "storyboard"+ext)
		if werr := os.WriteFile(path, res.Image, 0o644); werr != nil {
			return timelineText(map[string]any{"ok": false, "error": werr.Error()}, true)
		}
		fields["path"] = path
		fields["scratch"] = true
		link = scratchLinkBlock(path, res.Mime, fmt.Sprintf("vivat storyboard (%d frames)", len(res.Times)), len(res.Image))
	}
	if len(res.Warnings) > 0 {
		fields["warnings"] = res.Warnings
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	return []map[string]any{
		{"type": "text", "text": text},
		link,
	}, false
}

func timelineAnalyzeMCP(ctx context.Context, path string, args map[string]any) ([]map[string]any, bool) {
	host, err := newRenderHost()
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	defer host.Close()
	maxSamples := argInt(args, "max_samples")
	if maxSamples == 0 {
		maxSamples = argInt(args, "max")
	}
	res, err := recording.AnalyzeTimeline(ctx, host, path, recording.MotionOptions{
		FPS:        argFloat(args, "fps", 0),
		Start:      argFloat(args, "from", 0),
		End:        argFloat(args, "to", 0),
		MaxEdge:    argInt(args, "max_edge"),
		Threshold:  argFloat(args, "threshold", 0),
		MaxSamples: maxSamples,
		Timeout:    timeoutSecondsFrom(args, 0),
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	fields := map[string]any{}
	if data, merr := json.Marshal(res); merr == nil {
		_ = json.Unmarshal(data, &fields)
	}
	fields["ok"] = true
	return timelineText(fields, false)
}

// srtFromArgs reads SRT text for srt_import from inline `srt`, a file path
// (`srt_path`), or an asset library id (`asset`, with or without asset:).
func srtFromArgs(args map[string]any) (string, error) {
	if text := argString(args, "srt"); strings.TrimSpace(text) != "" {
		return text, nil
	}
	if path := strings.TrimSpace(argString(args, "srt_path")); path != "" {
		// asset:<id> is accepted here too: an SRT uploaded via a remote MCP
		// upload_required hint comes back as asset:<id> and is often passed
		// back through the same srt_path argument.
		if strings.HasPrefix(strings.ToLower(path), "asset:") {
			data, err := assets.NewStore(config.Home()).Read(strings.TrimPrefix(path, "asset:"))
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
		data, err := os.ReadFile(pathx.Normalize(path))
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	if id := strings.TrimSpace(argString(args, "asset")); id != "" {
		id = strings.TrimPrefix(id, "asset:")
		data, err := assets.NewStore(config.Home()).Read(id)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return "", errors.New("srt (text), srt_path or asset is required for action srt_import")
}

func timelineSRTImportMCP(path string, args map[string]any) ([]map[string]any, bool) {
	file, _, err := timeline.ResolveSource(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	info, err := os.Stat(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	doc, warnings, err := timeline.ParseTLML(string(before))
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if _, has := args["expected_revision"]; has {
		expected := argInt(args, "expected_revision")
		if doc.Revision != expected {
			return timelineText(map[string]any{
				"ok": false, "error": fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, expected),
				"revision": doc.Revision, "expectedRevision": expected,
			}, true)
		}
	}
	srtText, err := srtFromArgs(args)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	cues, err := subtitles.ParseSRT(srtText)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if len(cues) == 0 {
		return timelineText(map[string]any{"ok": false, "error": "no subtitle cues found"}, true)
	}
	next, notes, err := timeline.ImportCues(doc, cues, timeline.ImportCuesOptions{
		OffsetMs: int64(math.Round(argFloat(args, "offset", 0) * 1000)),
		Replace:  argBool(args, "replace"),
		Preset:   argString(args, "preset"),
	})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error(), "revision": doc.Revision}, true)
	}
	after := timeline.PrintTLML(next)
	diff := timeline.DiffLines(string(before), after)
	dryRun := argBool(args, "dry_run")
	written := false
	if !dryRun {
		if err := os.WriteFile(file, []byte(after), info.Mode().Perm()); err != nil {
			return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
		}
		written = true
	}
	fields := map[string]any{
		"ok":               true,
		"path":             file,
		"cues":             len(cues),
		"notes":            notes,
		"previousRevision": doc.Revision,
		"revision":         next.Revision,
		"dryRun":           dryRun,
		"written":          written,
		"changed":          diff != "",
	}
	if diff != "" {
		fields["diff"] = diff
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	return timelineText(fields, false)
}

func timelineSRTExportMCP(path string, trackID string) ([]map[string]any, bool) {
	doc, warnings, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	if trackID != "" {
		filtered := *doc
		filtered.Tracks = nil
		found := false
		for _, tr := range doc.Tracks {
			if tr.ID == trackID {
				if tr.Kind != "caption" {
					return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("track %s is a %s track; subtitles need a caption track", trackID, tr.Kind)}, true)
				}
				filtered.Tracks = append(filtered.Tracks, tr)
				found = true
			}
		}
		if !found {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("no track %s in this timeline", trackID)}, true)
		}
		doc = &filtered
	}
	cues := timeline.ExportCues(doc)
	srt := subtitles.FormatSRT(cues)
	if srt == "" {
		return timelineText(map[string]any{"ok": false, "error": "timeline has no caption overlays to export"}, true)
	}
	asset, err := assets.NewStore(config.Home()).PutBytes([]byte(srt), assets.MimeSRT, assets.Source{Kind: "subtitle"})
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	fields := map[string]any{
		"ok": true, "count": len(cues), "cues": cues, "asset": asset, "path": assetFilePath(asset.ID),
	}
	if len(warnings) > 0 {
		fields["warnings"] = warnings
	}
	text := jsonPayload("vivat.mcp-timeline@1", fields)
	return []map[string]any{
		{"type": "text", "text": text},
		assetLinkBlock(asset, ".srt", fmt.Sprintf("vivat subtitles (SRT, %d cues)", len(cues)), len(srt)),
	}, false
}

func timelineBeatsMCP(path string, args map[string]any) ([]map[string]any, bool) {
	baseDir := filepath.Dir(path)
	doc, _, err := timeline.Load(path)
	if err != nil {
		return timelineText(map[string]any{"ok": false, "error": err.Error()}, true)
	}
	baseDir = timeline.SourceDir(path)
	clipID := argString(args, "clip")
	src := strings.TrimSpace(argString(args, "src"))
	var clip *timeline.Clip
	if clipID != "" {
		for ti := range doc.Tracks {
			for ci := range doc.Tracks[ti].Clips {
				if doc.Tracks[ti].Clips[ci].ID == clipID {
					c := doc.Tracks[ti].Clips[ci]
					clip = &c
				}
			}
		}
		if clip == nil {
			return timelineText(map[string]any{"ok": false, "error": fmt.Sprintf("no clip %s in %s", clipID, path)}, true)
		}
		if src == "" {
			src = clip.Src
		}
	}
	if src == "" {
		return timelineText(map[string]any{"ok": false, "error": "beats needs src (a media file) or clip (with path)"}, true)
	}
	host, herr := newRenderHost()
	if herr != nil {
		return timelineText(map[string]any{"ok": false, "error": "beats need the browser audio decoder: " + herr.Error()}, true)
	}
	defer host.Close()
	levels, lerr := timeline.AudioLevels(context.Background(), host, timeline.ResolveSrc(baseDir, src), 0.01)
	if lerr != nil {
		return timelineText(map[string]any{"ok": false, "error": lerr.Error()}, true)
	}
	analysis := timeline.AnalyzeBeats(levels.RMS, timeline.BeatAnalyzeOptions{BucketSeconds: levels.BucketSeconds})
	if clip != nil {
		analysis = timeline.ClipBeatsOf(clip.At, clip.In, clip.For, timeline.ClipSpeed(clip), analysis)
	}
	fields := map[string]any{}
	if data, merr := json.Marshal(analysis); merr == nil {
		_ = json.Unmarshal(data, &fields)
	}
	fields["ok"] = true
	return timelineText(fields, false)
}

func timelineLoudnessMCP(path string, args map[string]any) ([]map[string]any, bool) {
	baseDir := timeline.SourceDir(path)
	src := strings.TrimSpace(argString(args, "src"))
	if src == "" {
		return timelineText(map[string]any{"ok": false, "error": "loudness needs src (a media file)"}, true)
	}
	host, herr := newRenderHost()
	if herr != nil {
		return timelineText(map[string]any{"ok": false, "error": "loudness needs the browser audio decoder: " + herr.Error()}, true)
	}
	defer host.Close()
	source := timeline.ResolveSrc(baseDir, src)
	levels, lerr := timeline.AudioLoudness(context.Background(), host, source, timeline.LoudnessOptions{})
	if lerr != nil {
		return timelineText(map[string]any{"ok": false, "error": lerr.Error()}, true)
	}
	if levels.Loudness == nil {
		return timelineText(map[string]any{"ok": false, "error": "the audio decoder returned no loudness measurement"}, true)
	}
	fields := map[string]any{}
	if data, merr := json.Marshal(levels.Loudness); merr == nil {
		_ = json.Unmarshal(data, &fields)
	}
	fields["ok"] = true
	fields["source"] = source
	return timelineText(fields, false)
}
