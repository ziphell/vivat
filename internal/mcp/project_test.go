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

func generatedID(id string) bool {
	return len(id) == 8 && strings.HasPrefix(id, "t")
}

func TestProjectMCPTool(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	proj := "我的短剧"

	text, isErr := handleProject(ctx, map[string]any{"action": "create", "project": proj})
	if isErr || !strings.Contains(text, `"ok":true`) || !strings.Contains(text, proj) {
		t.Fatalf("create = %s (err=%v)", text, isErr)
	}
	stored, err := project.ResolveStoredProject(proj)
	if err != nil {
		t.Fatal(err)
	}
	root := stored.Root
	defaultID := stored.DefaultTimelineID()
	if !generatedID(defaultID) {
		t.Fatalf("default timeline id = %q", defaultID)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_create", "project": proj, "name": "竖版 9:16", "width": 1080, "height": 1920})
	var created struct {
		Timeline struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"timeline"`
	}
	if err := json.Unmarshal([]byte(text), &created); err != nil || isErr || !generatedID(created.Timeline.ID) || created.Timeline.Name != "竖版 9:16" {
		t.Fatalf("timeline_create = %s (err=%v, parse=%v)", text, isErr, err)
	}
	verticalID := created.Timeline.ID
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_duplicate", "project": proj, "from": defaultID, "name": "第 1 集"})
	created = struct {
		Timeline struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"timeline"`
	}{}
	if err := json.Unmarshal([]byte(text), &created); err != nil || isErr || !generatedID(created.Timeline.ID) || created.Timeline.ID == defaultID || created.Timeline.Name != "第 1 集" {
		t.Fatalf("timeline_duplicate = %s (err=%v, parse=%v)", text, isErr, err)
	}
	epID := created.Timeline.ID
	text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": proj})
	var state struct {
		OK        bool   `json:"ok"`
		Default   string `json:"defaultTimeline"`
		Timelines []struct {
			ID string `json:"id"`
		} `json:"timelines"`
	}
	if err := json.Unmarshal([]byte(text), &state); err != nil || isErr || !state.OK || len(state.Timelines) != 3 || state.Default != defaultID {
		t.Fatalf("state = %s (err=%v, parse=%v)", text, isErr, err)
	}
	// paths are not accepted as project references
	if text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": root}); !isErr || !strings.Contains(text, "project store") {
		t.Fatalf("state by path = %s (err=%v)", text, isErr)
	}
	// vivat_timeline addressed by project name + timeline
	blocks, isErr := handleTimeline(ctx, map[string]any{"action": "state", "project": proj, "timeline": epID})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) {
		t.Fatalf("timeline state project+timeline = %v (err=%v)", blocks, isErr)
	}
	_, isErr = handleTimeline(ctx, map[string]any{"action": "state", "project": proj})
	if !isErr {
		t.Fatal("project without timeline should error")
	}
	_, isErr = handleTimeline(ctx, map[string]any{"action": "state", "path": filepath.Join(root, defaultID), "project": proj, "timeline": defaultID})
	if !isErr {
		t.Fatal("path + project both should error")
	}
	// rename (including the default timeline) / move / remove
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_rename", "project": proj, "id": epID, "name": "第 1 集 · 初剪"})
	if isErr || !strings.Contains(text, "第 1 集 · 初剪") || !strings.Contains(text, `"id":"`+epID+`"`) {
		t.Fatalf("rename = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_rename", "project": proj, "id": defaultID, "name": "正片"})
	if isErr || !strings.Contains(text, `"id":"`+defaultID+`"`) || !strings.Contains(text, `"name":"正片"`) {
		t.Fatalf("rename default = %s (err=%v)", text, isErr)
	}
	// Reorder: moving ep to position 0 makes it the default; set_default is gone.
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_move", "project": proj, "id": epID, "position": 0})
	if isErr || !strings.Contains(text, `"defaultTimeline":"`+epID+`"`) {
		t.Fatalf("timeline_move = %s (err=%v)", text, isErr)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "set_default", "project": proj, "id": verticalID}); !isErr || !strings.Contains(text, "timeline_move") {
		t.Fatalf("set_default = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_remove", "project": proj, "id": verticalID})
	if isErr || !strings.Contains(text, `"defaultTimeline":"`+epID+`"`) {
		t.Fatalf("remove vertical = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_remove", "project": proj, "id": epID})
	if isErr || !strings.Contains(text, `"defaultTimeline":"`+defaultID+`"`) {
		t.Fatalf("remove first = %s (err=%v)", text, isErr)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "timeline_remove", "project": proj, "id": defaultID}); !isErr || !strings.Contains(text, "last") {
		t.Fatalf("remove last = %s (err=%v)", text, isErr)
	}
	// components/fonts accept project + timeline and see project-shared templates.
	tpl := filepath.Join(root, "templates", "shared-card")
	if err := os.MkdirAll(tpl, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.json"), []byte(`{"version":1,"contentParams":[],"params":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "component.js"), []byte("window.TimelineMotion.define({mount(){},renderFrame(){},dispose(){}})"), 0o644); err != nil {
		t.Fatal(err)
	}
	blocks, isErr = handleTimeline(ctx, map[string]any{"action": "components", "project": proj, "timeline": defaultID})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), "shared-card") {
		t.Fatalf("components project+timeline = %v (err=%v)", blocks, isErr)
	}
	blocks, isErr = handleTimeline(ctx, map[string]any{"action": "fonts", "project": proj, "timeline": defaultID})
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
	if text, isErr = handleProject(ctx, map[string]any{"action": "export", "project": proj, "timelines": []any{defaultID}}); !isErr || !strings.Contains(text, "Chromium") {
		t.Fatalf("export without browser = %s (err=%v)", text, isErr)
	}
}

func TestProjectNamedStoreMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	text, isErr := handleProject(ctx, map[string]any{"action": "create", "project": "我的短剧"})
	if isErr || !strings.Contains(text, `"name":"我的短剧"`) || !strings.Contains(text, `"id":"project-`) {
		t.Fatalf("create = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "list"})
	if isErr || !strings.Contains(text, `"count":1`) || !strings.Contains(text, `"name":"我的短剧"`) {
		t.Fatalf("list = %s (err=%v)", text, isErr)
	}
	text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": "我的短剧"})
	var state struct {
		ID              string `json:"id"`
		DefaultTimeline string `json:"defaultTimeline"`
		Timelines       []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"timelines"`
	}
	if anErr := json.Unmarshal([]byte(text), &state); anErr != nil || isErr || state.ID == "" || !generatedID(state.DefaultTimeline) ||
		len(state.Timelines) != 1 || state.Timelines[0].ID != state.DefaultTimeline || state.Timelines[0].Name != "时间线 01" {
		t.Fatalf("state by name = %s (err=%v, parse=%v)", text, isErr, anErr)
	}
	// timeline_create takes only a title; the id is generated automatically
	text, isErr = handleProject(ctx, map[string]any{"action": "timeline_create", "project": "我的短剧", "name": "竖版"})
	var created struct {
		Timeline struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"timeline"`
	}
	if anErr := json.Unmarshal([]byte(text), &created); anErr != nil || isErr || !generatedID(created.Timeline.ID) || created.Timeline.Name != "竖版" {
		t.Fatalf("timeline_create by project name = %s (err=%v, parse=%v)", text, isErr, anErr)
	}
	blocks, isErr := handleTimeline(ctx, map[string]any{"action": "state", "project": "我的短剧", "timeline": created.Timeline.ID})
	if isErr || len(blocks) != 1 || !strings.Contains(blocks[0]["text"].(string), `"ok":true`) {
		t.Fatalf("timeline state by project name = %v (err=%v)", blocks, isErr)
	}
	// duplicate name refused
	text, isErr = handleProject(ctx, map[string]any{"action": "create", "project": "我的短剧"})
	if !isErr || !strings.Contains(text, "already exists") {
		t.Fatalf("duplicate create = %s (err=%v)", text, isErr)
	}
}

func TestProjectRenameMCP(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	ctx := context.Background()
	if text, isErr := handleProject(ctx, map[string]any{"action": "create", "project": "原名"}); isErr {
		t.Fatalf("create = %s", text)
	}
	text, isErr := handleProject(ctx, map[string]any{"action": "project_rename", "project": "原名", "new_name": "新名"})
	if isErr || !strings.Contains(text, `"name":"新名"`) || !strings.Contains(text, `"id":"project-`) {
		t.Fatalf("project_rename = %s (err=%v)", text, isErr)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "state", "project": "原名"}); !isErr {
		t.Fatalf("old name should fail = %s", text)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "project_rename", "project": "新名", "new_name": " "}); !isErr {
		t.Fatalf("empty rename should fail = %s", text)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "create", "project": "另一个"}); isErr {
		t.Fatalf("create second = %s", text)
	}
	if text, isErr = handleProject(ctx, map[string]any{"action": "project_rename", "project": "新名", "new_name": "另一个"}); !isErr || !strings.Contains(text, "already exists") {
		t.Fatalf("duplicate rename = %s (err=%v)", text, isErr)
	}
}
