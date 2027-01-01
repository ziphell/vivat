package mcp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
)

func projectArg(args map[string]any) string {
	return strings.TrimSpace(argString(args, "project"))
}

func handleProject(ctx context.Context, args map[string]any) (string, bool) {
	action := strings.ToLower(strings.TrimSpace(argString(args, "action")))
	fail := func(msg string) (string, bool) {
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": false, "error": msg}), true
	}
	root := projectArg(args)
	if action == "" {
		action = "state"
	}
	switch action {
	case "list", "projects":
		projects, warnings, err := project.ListProjects()
		if err != nil {
			return fail(err.Error())
		}
		fields := map[string]any{"ok": true, "storeDir": project.StoreDir(), "count": len(projects), "projects": projects}
		if len(warnings) > 0 {
			fields["warnings"] = warnings
		}
		return jsonPayload("vivat.mcp-project@1", fields), false
	case "create":
		name := projectArg(args)
		if name == "" {
			return fail("create needs project (the new project name)")
		}
		p, err := project.CreateNamed(name, project.CreateOptions{
			Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0),
		})
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(p.Info())), false
	case "project_rename", "rename_project":
		if root == "" {
			return fail("project_rename needs project (the existing project name/id)")
		}
		newName := strings.TrimSpace(argString(args, "new_name"))
		if newName == "" {
			return fail("project_rename needs new_name (the new project name)")
		}
		p, err := project.ResolveStoredProject(root)
		if err != nil {
			return fail(err.Error())
		}
		info, err := project.RenameProject(p.Root, newName)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	case "state":
		if root == "" {
			return fail("project is required (a project name/id; use action=list to list projects)")
		}
		p, err := project.ResolveStoredProject(root)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(p.Info())), false
	}
	if root == "" {
		return fail("project is required (a project name/id; use action=list to list projects)")
	}
	stored, serr := project.ResolveStoredProject(root)
	if serr != nil {
		return fail(serr.Error())
	}
	root = stored.Root
	switch action {
	case "story_create":
		if strings.TrimSpace(argString(args, "story_id")) != "" || strings.TrimSpace(argString(args, "id")) != "" {
			return fail("story_create generates the story id automatically; pass name/form instead")
		}
		form := strings.ToLower(strings.TrimSpace(argString(args, "form")))
		if form == "" {
			form = story.FormScript
		}
		if !story.FormValid(form) {
			return fail(fmt.Sprintf("unknown form %q (want script|novel|storyboard)", argString(args, "form")))
		}
		name := strings.TrimSpace(argString(args, "name"))
		expr := strings.TrimSpace(argString(args, "expression"))
		info, err := project.CreateStory(root, name, func(scriptPath string) error {
			n := name
			if n == "" {
				n = filepath.Base(filepath.Dir(scriptPath))
			}
			doc := story.New(n, form)
			doc.Expression = expr
			return story.SaveFile(scriptPath, doc)
		})
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "story": info}), false
	case "story_rename":
		ref := strings.TrimSpace(argString(args, "story_id"))
		if ref == "" {
			ref = strings.TrimSpace(argString(args, "story"))
		}
		if ref == "" {
			ref = strings.TrimSpace(argString(args, "id"))
		}
		if ref == "" {
			return fail("story_rename needs story (id or name) and name")
		}
		info, err := project.RenameStory(root, ref, argString(args, "name"))
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "story": info}), false
	case "story_remove":
		ref := strings.TrimSpace(argString(args, "story_id"))
		if ref == "" {
			ref = strings.TrimSpace(argString(args, "story"))
		}
		if ref == "" {
			ref = strings.TrimSpace(argString(args, "id"))
		}
		if ref == "" {
			return fail("story_remove needs story (id or name)")
		}
		if err := project.RemoveStory(root, ref); err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "removed": ref}), false
	case "timeline_create":
		if strings.TrimSpace(argString(args, "id")) != "" || strings.TrimSpace(argString(args, "timeline")) != "" {
			return fail("timeline_create generates the timeline id automatically; pass name and optional size instead")
		}
		opts := project.CreateOptions{Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0)}
		if sref := strings.TrimSpace(argString(args, "story")); sref != "" {
			ref, rerr := stored.Story(sref)
			if rerr != nil {
				return fail(rerr.Error())
			}
			opts.StoryID = ref.Entry.ID
			if doc, lerr := story.LoadFile(ref.SourcePath); lerr == nil {
				opts.StoryRevision = doc.Revision
			}
		}
		info, err := project.CreateTimeline(root, argString(args, "name"), opts)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "timeline": info}), false
	case "timeline_duplicate", "duplicate":
		from := argString(args, "from")
		if from == "" {
			return fail("timeline_duplicate needs from (timeline id or unique name)")
		}
		if strings.TrimSpace(argString(args, "to")) != "" {
			return fail("timeline_duplicate generates the new timeline id automatically; pass from and optional name")
		}
		info, err := project.DuplicateTimeline(root, from, argString(args, "name"))
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "timeline": info}), false
	case "timeline_rename", "rename":
		id := argString(args, "id")
		if id == "" {
			id = argString(args, "timeline")
		}
		if id == "" {
			return fail("timeline_rename needs id (or unique name) and name")
		}
		info, err := project.RenameTimeline(root, id, argString(args, "name"))
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "timeline": info}), false
	case "timeline_remove", "remove":
		id := argString(args, "id")
		if id == "" {
			id = argString(args, "timeline")
		}
		if id == "" {
			return fail("timeline_remove needs id (or unique name)")
		}
		info, err := project.RemoveTimeline(root, id)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	case "timeline_move", "timeline_reorder", "move":
		id := argString(args, "id")
		if id == "" {
			id = argString(args, "timeline")
		}
		if id == "" {
			return fail("timeline_move needs id (or unique name) and position (0-based position)")
		}
		position, hasPosition := args["position"]
		if !hasPosition {
			position, hasPosition = args["to"]
		}
		if !hasPosition {
			return fail("timeline_move needs position (0-based position; 0 makes it the default timeline)")
		}
		to := argInt(map[string]any{"position": position}, "position")
		info, err := project.MoveTimeline(root, id, to)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	case "set_default", "default":
		return fail("set_default was removed: timelines are ordered and the first one is the default; use timeline_move with to=0")
	case "media_list", "media":
		items, lerr := stored.ListMedia()
		if lerr != nil {
			return fail(lerr.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "project": stored.ID(), "count": len(items), "media": items}), false
	case "media_add", "media_import":
		paths := argStringList(args, "paths")
		if p := strings.TrimSpace(argString(args, "path")); p != "" {
			paths = append([]string{p}, paths...)
		}
		if len(paths) == 0 {
			return fail("media_add needs path or paths (local files; network URLs must be downloaded first)")
		}
		if payload, ok := FirstRemotePathIn(ctx, "project", stored.ID(), paths); ok {
			return payload, true
		}
		imported := make([]map[string]any, 0, len(paths))
		for _, path := range paths {
			asset, ierr := stored.ImportMediaPath(path, argString(args, "mime"))
			if ierr != nil {
				return fail(ierr.Error())
			}
			imported = append(imported, map[string]any{"id": asset.ID, "name": asset.Source.Name, "mime": asset.Mime, "size": asset.Size, "mediaType": asset.MediaType, "kind": asset.Kind})
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "project": stored.ID(), "count": len(imported), "imported": imported, "ref": "asset:" + imported[0]["id"].(string)}), false
	case "media_remove", "media_rm":
		id := argString(args, "id")
		if id == "" {
			return fail("media_remove needs id (asset id)")
		}
		deleted, derr := stored.RemoveMedia(id)
		if derr != nil {
			return fail(derr.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "project": stored.ID(), "id": id, "deleted": deleted}), false
	case "media_replace":
		from := strings.TrimSpace(argString(args, "from"))
		if from == "" {
			from = strings.TrimSpace(argString(args, "old"))
		}
		to := strings.TrimSpace(argString(args, "to"))
		if to == "" {
			to = strings.TrimSpace(argString(args, "new"))
		}
		if payload, ok := remotePathProblem(ctx, "project", stored.ID(), to); ok {
			return payload, true
		}
		res, rerr := stored.ReplaceMedia(from, to)
		if rerr != nil {
			return fail(rerr.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{
			"ok": true, "project": stored.ID(), "from": res.From, "to": res.To,
			"replaced": res.Replaced, "timelines": res.Timelines,
		}), false
	case "export":
		return handleProjectExport(ctx, root, args)
	default:
		return fail(fmt.Sprintf("unknown action %q (list|state|create|project_rename|story_create|story_rename|story_remove|timeline_create|timeline_duplicate|timeline_rename|timeline_remove|timeline_move|media_list|media_add|media_remove|media_replace|export)", action))
	}
}

func projectInfoFields(info project.ProjectInfo) map[string]any {
	fields := map[string]any{
		"ok":              true,
		"id":              info.ID,
		"root":            info.Root,
		"manifestPath":    info.ManifestPath,
		"name":            info.Name,
		"defaultTimeline": info.DefaultTimeline,
		"stories":         info.Stories,
		"timelines":       info.Timelines,
	}
	if len(info.Warnings) > 0 {
		fields["warnings"] = info.Warnings
	}
	return fields
}
