package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/project"
)

func TestProjectMCPTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	proj := "我的短剧"

	text, isErr := handleProject(ctx, map[string]any{"action": "create", "name": proj})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, proj) {
		t.Fatalf("create = %s (err=%v)", text, isErr)
	}
	stored, err := project.ResolveStoredProject(proj)
	if err != nil {
		t.Fatal(err)
	}
	root := stored.Root
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_create", "project": proj, "id": "vertical", "title": "竖版 9:16", "width": 1080, "height": 1920})
	if isErr || !strings.Contains(text, `"vertical"`) {
		t.Fatalf("timeline_create = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_duplicate", "project": proj, "from": "main", "to": "ep01", "title": "第 1 集"})
	if isErr || !strings.Contains(text, `"ep01"`) {
		t.Fatalf("timeline_duplicate = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": proj})
	var state struct {
		OK        bool `json:"ok"`
		Timelines []struct {
			ID string `json:"id"`
		} `json:"timelines"`
	}
	if err := json.Unmarshal([]byte(text), &state); err != nil || isErr || !state.OK || len(state.Timelines) != 3 {
		t.Fatalf("state = %s (err=%v, parse=%v)", text, isErr, err)
	}
	// paths are not accepted as project references
	if text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": root}); !isErr || !strings.Contains(text, "project store") {
		t.Fatalf("state by path = %s (err=%v)", text, isErr)
	}

	// vivat_timeline addressed by project name + timeline
	blocks, isErr := handleTimeline(ctx, map[string]any{"action": "state", "project": proj, "timeline": "ep01"})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) {
		t.Fatalf("timeline state project+timeline = %v (err=%v)", blocks, isErr)
	}
	_, isErr = handleTimeline(ctx, map[string]any{"action": "state", "project": proj})
	if !isErr {
		t.Fatal("project without timeline should error")
	}
	_, isErr = handleTimeline(ctx, map[string]any{"action": "state", "path": filepath.Join(root, "main"), "project": proj, "timeline": "main"})
	if !isErr {
		t.Fatal("path + project both should error")
	}
	// rename / remove / default
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_rename", "project": proj, "id": "ep01", "title": "第 1 集 · 初剪"})
	if isErr || !strings.Contains(text, "第 1 集 · 初剪") {
		t.Fatalf("rename = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "set_default", "project": proj, "id": "ep01"})
	if isErr || !strings.Contains(text, `"defaultTimeline":"ep01"`) {
		t.Fatalf("set_default = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_remove", "project": proj, "id": "vertical"})
	if isErr || !strings.Contains(text, `"ok":true`) {
		t.Fatalf("remove = %s (err=%v)", text, isErr)
	}
	// components/fonts accept project + timeline and see project-shared templates.
	tpl := filepath.Join(root, "templates", "shared-card")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.json"), []byte(`{"version":1,"contentParams":[],"params":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.js"), []byte("window.CraftMotion.define({mount(){},renderFrame(){},dispose(){}})"), 0o644); err != nil {
		t.Fatal(err)
	}
	blocks, isErr = handleTimeline(ctx, map[string]any{"action": "components", "project": proj, "timeline": "main"})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), "shared-card") {
		t.Fatalf("components project+timeline = %v (err=%v)", blocks, isErr)
	}
	blocks, isErr = handleTimeline(ctx, map[string]any{"action": "fonts", "project": proj, "timeline": "main"})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) {
		t.Fatalf("fonts project+timeline = %v (err=%v)", blocks, isErr)
	}
	// project export validates named timelines before looking for a browser
	if text, isErr = handleProject(ctx, map[string]any{"action": "export", "project": proj}); !isErr || !strings.Contains(text, "timelines") {
		t.Fatalf("export without names = %s (err=%v)", text, isErr)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "export", "project": proj, "timelines": []any{"missing"}}); !isErr || !strings.Contains(text, "available:") {
		t.Fatalf("export unknown timeline = %s (err=%v)", text, isErr)
	}
	oldBrowser := timelineBrowserAvailable
	timelineBrowserAvailable = func() bool { return false }
	defer func() { timelineBrowserAvailable = oldBrowser }()
	if text, isErr = handleProject(ctx, map[string]any{"action": "export", "project": proj, "timelines": []any{"main"}}); !isErr || !strings.Contains(text, "Chromium") {
		t.Fatalf("export without browser = %s (err=%v)", text, isErr)
	}
}

func TestProjectNamedStoreMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	text, isErr := handleProject(ctx, map[string]any{"action": "create", "name": "我的短剧"})
	if isErr || !strings.Contains(text, `"name":"我的短剧"`) || !strings.Contains(text, `"id":"project-`) {
		t.Fatalf("create = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "list"})
	if isErr || !strings.Contains(text, `"count":1`) || !strings.Contains(text, `"name":"我的短剧"`) {
		t.Fatalf("list = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": "我的短剧"})
	if isErr || !strings.Contains(text, `"defaultTimeline":"main"`) {
		t.Fatalf("state by name = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_create", "project": "我的短剧", "id": "vertical"})
	if isErr || !strings.Contains(text, `"id":"vertical"`) {
		t.Fatalf("timeline_create by project name = %s (err=%v)", text, isErr)
	}
	blocks, isErr := handleTimeline(ctx, map[string]any{"action": "state", "project": "我的短剧", "timeline": "vertical"})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) {
		t.Fatalf("timeline state by project name = %v (err=%v)", blocks, isErr)
	}
	// duplicate name refused
	text, isErr = handleProject(ctx, map[string]any{"action": "create", "name": "我的短剧"})
	if !isErr || !strings.Contains(text, "already exists") {
		t.Fatalf("duplicate create = %s (err=%v)", text, isErr)
	}
}
