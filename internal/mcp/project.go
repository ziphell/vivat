package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
)

func projectArg(args map[string]any) string {
	if p := argString(args, "project"); p != "" {
		return p
	}
	return argString(args, "path")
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
		name := strings.TrimSpace(argString(args, "name"))
		if name == "" {
			name = strings.TrimSpace(root)
		}
		if name == "" {
			return fail("create needs name (the new project name)")
		}
		p, err := project.CreateNamed(name, project.CreateOptions{
			Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0),
		})
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(p.Info())), false
	case "state":
		if strings.TrimSpace(root) == "" {
			return fail("project is required (a project name/id or folder containing vivat.project.json; use action=list to list projects)")
		}
		info, err := project.List(root)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	}
	if strings.TrimSpace(root) == "" {
		return fail("project is required (a project name/id or folder containing vivat.project.json; use action=list to list projects)")
	}
	switch action {
	case "init":
		p, err := project.Init(root, argString(args, "name"), project.CreateOptions{
			Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0),
		})
		if err != nil {
			return fail(err.Error())
		}
		info := p.Info()
		fields := projectInfoFields(info)
		return jsonPayload("vivat.mcp-project@1", fields), false
	case "timeline_create":
		id := argString(args, "id")
		if id == "" {
			id = argString(args, "timeline")
		}
		if id == "" {
			return fail("timeline_create needs id")
		}
		info, err := project.CreateTimeline(root, id, argString(args, "title"), project.CreateOptions{
			Width: argInt(args, "width"), Height: argInt(args, "height"), FPS: argFloat(args, "fps", 0),
		})
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", map[string]any{"ok": true, "timeline": info}), false
	case "timeline_duplicate", "duplicate":
		from := argString(args, "from")
		to := argString(args, "to")
		if from == "" || to == "" {
			return fail("timeline_duplicate needs from and to (timeline ids)")
		}
		info, err := project.DuplicateTimeline(root, from, to, argString(args, "title"))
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
			return fail("timeline_rename needs id and title")
		}
		info, err := project.RenameTimeline(root, id, argString(args, "title"))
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
			return fail("timeline_remove needs id")
		}
		info, err := project.RemoveTimeline(root, id)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	case "set_default", "default":
		id := argString(args, "id")
		if id == "" {
			id = argString(args, "timeline")
		}
		if id == "" {
			return fail("set_default needs id")
		}
		info, err := project.SetDefault(root, id)
		if err != nil {
			return fail(err.Error())
		}
		return jsonPayload("vivat.mcp-project@1", projectInfoFields(info)), false
	case "export":
		return handleProjectExport(ctx, root, args)
	default:
		return fail(fmt.Sprintf("unknown action %q (list|state|create|init|timeline_create|timeline_duplicate|timeline_rename|timeline_remove|set_default|export)", action))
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
		"timelines":       info.Timelines,
	}
	if len(info.Warnings) > 0 {
		fields["warnings"] = info.Warnings
	}
	return fields
}
