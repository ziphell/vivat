package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLIProject(t *testing.T, args ...string) (int, map[string]any, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	var payload map[string]any
	_ = json.Unmarshal(out.Bytes(), &payload)
	return code, payload, out.String() + errb.String()
}

func TestProjectCLICommands(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	proj := "我的短剧"
	code, payload, raw := runCLIProject(t, "project", "create", proj, "--width", "320", "--height", "180", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project@1" || payload["name"] != proj {
		t.Fatalf("create: %d %s", code, raw)
	}
	root := payload["root"].(string)
	defaultID, _ := payload["defaultTimeline"].(string)
	if len(defaultID) != 8 || !strings.HasPrefix(defaultID, "t") {
		t.Fatalf("default timeline should have a generated id: %v", payload)
	}
	if _, err := os.Stat(filepath.Join(root, "vivat.project.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, defaultID, "index.tlml.html")); err != nil {
		t.Fatal(err)
	}
	// create: only title; id generated automatically
	code, payload, raw = runCLIProject(t, "project", "timeline", "create", proj, "--name", "竖版 9:16", "--width", "1080", "--height", "1920", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project-timeline@1" || payload["name"] != "竖版 9:16" {
		t.Fatalf("create timeline: %d %s", code, raw)
	}
	verticalID, _ := payload["id"].(string)
	if len(verticalID) != 8 || verticalID == defaultID {
		t.Fatalf("vertical id = %q", verticalID)
	}
	// duplicate: from id/title + optional title; new id generated automatically
	code, payload, raw = runCLIProject(t, "project", "timeline", "duplicate", proj, "竖版 9:16", "--name", "第 1 集", "--json")
	if code != ExitOK || payload["name"] != "第 1 集" {
		t.Fatalf("duplicate: %d %s", code, raw)
	}
	epID, _ := payload["id"].(string)
	if len(epID) != 8 || epID == verticalID || epID == defaultID {
		t.Fatalf("ep id = %q", epID)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "rename", proj, epID, "--name", "第 1 集 · 初剪", "--json")
	if code != ExitOK || payload["name"] != "第 1 集 · 初剪" || payload["id"] != epID {
		t.Fatalf("rename: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "list", proj, "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project-timelines@1" {
		t.Fatalf("list: %d %s", code, raw)
	}
	tls, _ := payload["timelines"].([]any)
	if len(tls) != 3 || tls[0].(map[string]any)["id"] != defaultID || tls[0].(map[string]any)["name"] != "时间线 01" {
		t.Fatalf("timelines = %v", payload["timelines"])
	}
	// timeline commands with --project name + --timeline
	code, payload, raw = runCLIProject(t, "timeline", "state", "--project", proj, "--timeline", verticalID, "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-timeline-state@1" {
		t.Fatalf("timeline state via project name: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "timeline", "apply", "--project", proj, "--timeline", epID,
		"--ops", `[{"op":"add_track","kind":"graphics"}]`, "--expected-revision", "1", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-timeline-apply@1" {
		t.Fatalf("timeline apply via project name: %d %s", code, raw)
	}
	// paths are not project references
	code, _, _ = runCLIProject(t, "timeline", "state", "--project", root, "--timeline", defaultID, "--json")
	if code == ExitOK {
		t.Fatal("project path should not be accepted as a project reference")
	}
	// missing project timeline → error
	code, _, _ = runCLIProject(t, "timeline", "state", "--project", proj, "--timeline", "missing")
	if code == ExitOK {
		t.Fatal("missing timeline should fail")
	}
	// every timeline can be renamed, including the initial/default one
	code, payload, raw = runCLIProject(t, "project", "timeline", "rename", proj, defaultID, "--name", "正片", "--json")
	if code != ExitOK || payload["name"] != "正片" || payload["id"] != defaultID {
		t.Fatalf("rename default: %d %s", code, raw)
	}
	code, _, _ = runCLIProject(t, "project", "timeline", "default", proj, verticalID, "--json")
	if code == ExitOK {
		t.Fatal("timeline default command should no longer exist")
	}
	// reorder: moving ep to position 0 makes it the default
	code, payload, raw = runCLIProject(t, "project", "timeline", "move", proj, epID, "--to", "0", "--json")
	if code != ExitOK || payload["defaultTimeline"] != epID {
		t.Fatalf("move: %d %s", code, raw)
	}
	afterMove, _ := payload["timelines"].([]any)
	if len(afterMove) != 3 || afterMove[0].(map[string]any)["id"] != epID || afterMove[1].(map[string]any)["id"] != defaultID {
		t.Fatalf("order after move = %v", payload["timelines"])
	}
	code, _, _ = runCLIProject(t, "project", "timeline", "move", proj, epID, "--to", "9", "--json")
	if code == ExitOK {
		t.Fatal("out-of-range move should fail")
	}
	// remove non-default, then the current first (default) timeline; the last refuses
	code, payload, raw = runCLIProject(t, "project", "timeline", "remove", proj, verticalID, "--json")
	if code != ExitOK || payload["defaultTimeline"] != epID {
		t.Fatalf("remove vertical: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "remove", proj, epID, "--json")
	if code != ExitOK || payload["defaultTimeline"] != defaultID {
		t.Fatalf("remove first: %d %s", code, raw)
	}
	code, _, _ = runCLIProject(t, "project", "timeline", "remove", proj, defaultID, "--json")
	if code == ExitOK {
		t.Fatal("removing the last timeline should fail")
	}
	// rename project: root/id/timelines stay; old name no longer resolves
	code, payload, raw = runCLIProject(t, "project", "rename", proj, "--name", "改名后", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project@1" || payload["name"] != "改名后" || payload["root"] != root {
		t.Fatalf("rename project: %d %s", code, raw)
	}
	code, _, _ = runCLIProject(t, "project", "show", proj, "--json")
	if code == ExitOK {
		t.Fatal("old project name should no longer resolve")
	}
	code, payload, raw = runCLIProject(t, "project", "show", "改名后", "--json")
	if code != ExitOK || payload["name"] != "改名后" || payload["root"] != root {
		t.Fatalf("show renamed project: %d %s", code, raw)
	}
	// init is gone — create is the only project creation command
	code, _, _ = runCLIProject(t, "project", "init", proj)
	if code == ExitOK {
		t.Fatal("project init should not exist")
	}
}

func TestProjectExportCLIValidation(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	proj := "Series"
	code, payload, raw := runCLIProject(t, "project", "create", proj, "--json")
	if code != ExitOK {
		t.Fatalf("create: %s", raw)
	}
	defaultID, _ := payload["defaultTimeline"].(string)
	code, _, raw = runCLIProject(t, "project", "timeline", "create", proj, "--name", "竖版 9:16", "--json")
	if code != ExitOK {
		t.Fatalf("create timeline: %s", raw)
	}
	// unknown timeline (validation happens before any browser render)
	code, payload, raw = runCLIProject(t, "project", "export", proj, "nope", "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "available:") {
		t.Fatalf("unknown timeline: %d %s", code, raw)
	}
	// names + --all conflict
	code, payload, raw = runCLIProject(t, "project", "export", proj, defaultID, "--all", "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "not both") {
		t.Fatalf("names+all: %d %s", code, raw)
	}
	// several outputs need a directory for --out
	outFile := filepath.Join(t.TempDir(), "out.mp4")
	if err := os.WriteFile(outFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, payload, raw = runCLIProject(t, "project", "export", proj, defaultID, "竖版 9:16", "--out", outFile, "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "directory") {
		t.Fatalf("multi out file: %d %s", code, raw)
	}
	// no timeline name
	code, _, _ = runCLIProject(t, "project", "export", proj, "--json")
	if code == ExitOK {
		t.Fatal("export without timeline names should fail")
	}
	// project path is not accepted as export project reference
	code, _, _ = runCLIProject(t, "project", "export", filepath.Join(t.TempDir(), "nope"), defaultID, "--json")
	if code == ExitOK {
		t.Fatal("export by path should fail")
	}
}

func TestProjectStoreCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	code, payload, raw := runCLIProject(t, "project", "create", "我的短剧", "--width", "320", "--height", "180", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project@1" || payload["name"] != "我的短剧" || payload["id"] == "" {
		t.Fatalf("create: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "list", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-projects@1" || payload["count"] != float64(1) {
		t.Fatalf("list projects: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "list", "我的短剧", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project@1" || payload["name"] != "我的短剧" {
		t.Fatalf("list one: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "create", "我的短剧", "--name", "竖版", "--json")
	if code != ExitOK {
		t.Fatalf("timeline create by name: %d %s", code, raw)
	}
	createdID, _ := payload["id"].(string)
	if len(createdID) != 8 {
		t.Fatalf("timeline create payload = %v", payload)
	}
	code, payload, raw = runCLIProject(t, "timeline", "state", "--project", "我的短剧", "--timeline", createdID, "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-timeline-state@1" {
		t.Fatalf("timeline state by project name: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "export", "我的短剧", "missing", "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "available:") {
		t.Fatalf("export unknown timeline by project name: %d %s", code, raw)
	}
	// duplicate project name refused
	code, _, _ = runCLIProject(t, "project", "create", "我的短剧", "--json")
	if code == ExitOK {
		t.Fatal("duplicate project create should fail")
	}
}
