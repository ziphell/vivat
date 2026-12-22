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
	root := filepath.Join(t.TempDir(), "series")
	code, payload, raw := runCLIProject(t, "project", "init", root, "--name", "我的短剧", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project@1" || payload["name"] != "我的短剧" {
		t.Fatalf("init: %d %s", code, raw)
	}
	if _, err := os.Stat(filepath.Join(root, "vivat.project.json")); err != nil {
		t.Fatal(err)
	}
	// create / duplicate / rename / list
	code, _, raw = runCLIProject(t, "project", "timeline", "create", root, "vertical", "--title", "竖版 9:16", "--width", "1080", "--height", "1920", "--json")
	if code != ExitOK {
		t.Fatalf("create timeline: %d %s", code, raw)
	}
	code, _, raw = runCLIProject(t, "project", "timeline", "duplicate", root, "main", "ep01", "--title", "第 1 集", "--json")
	if code != ExitOK || !strings.Contains(raw, `"ep01"`) {
		t.Fatalf("duplicate: %d %s", code, raw)
	}
	code, _, raw = runCLIProject(t, "project", "timeline", "rename", root, "ep01", "--title", "第 1 集 · 初剪", "--json")
	if code != ExitOK || !strings.Contains(raw, "第 1 集 · 初剪") {
		t.Fatalf("rename: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "list", root, "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-project-timelines@1" {
		t.Fatalf("list: %d %s", code, raw)
	}
	tls, _ := payload["timelines"].([]any)
	if len(tls) != 3 {
		t.Fatalf("timelines = %v", payload["timelines"])
	}
	// timeline commands with --project/--timeline
	code, payload, raw = runCLIProject(t, "timeline", "state", "--project", root, "--timeline", "vertical", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-timeline-state@1" {
		t.Fatalf("timeline state via project: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "timeline", "apply", "--project", root, "--timeline", "ep01",
		"--ops", `[{"op":"add_track","kind":"graphics"}]`, "--expected-revision", "1", "--json")
	if code != ExitOK || payload["format"] != "vivat.cli-timeline-apply@1" {
		t.Fatalf("timeline apply via project: %d %s", code, raw)
	}
	// conflicting project + positional path is refused by positional count
	code, _, _ = runCLIProject(t, "timeline", "state", root, "--project", root, "--timeline", "main")
	if code == ExitOK {
		t.Fatal("conflicting positional path + project should fail")
	}
	// missing project timeline → error
	code, _, _ = runCLIProject(t, "timeline", "state", "--project", root, "--timeline", "missing")
	if code == ExitOK {
		t.Fatal("missing timeline should fail")
	}
	// default / remove / last refusal
	code, payload, raw = runCLIProject(t, "project", "timeline", "default", root, "vertical", "--json")
	if code != ExitOK || payload["defaultTimeline"] != "vertical" {
		t.Fatalf("default: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "project", "timeline", "remove", root, "vertical", "--json")
	if code != ExitOK || payload["defaultTimeline"] == "vertical" {
		t.Fatalf("remove: %d %s", code, raw)
	}
	// init existing → error (non-usage)
	code, _, _ = runCLIProject(t, "project", "init", root, "--name", "again")
	if code == ExitOK {
		t.Fatal("duplicate init should fail")
	}
}

func TestProjectExportCLIValidation(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "series")
	code, _, raw := runCLIProject(t, "project", "init", root, "--name", "Series", "--json")
	if code != ExitOK {
		t.Fatalf("init: %s", raw)
	}
	code, _, raw = runCLIProject(t, "project", "timeline", "create", root, "vertical", "--json")
	if code != ExitOK {
		t.Fatalf("create: %s", raw)
	}
	// unknown timeline (validation happens before any browser render)
	code, payload, raw := runCLIProject(t, "project", "export", root, "nope", "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "available:") {
		t.Fatalf("unknown timeline: %d %s", code, raw)
	}
	// names + --all conflict
	code, payload, raw = runCLIProject(t, "project", "export", root, "main", "--all", "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "not both") {
		t.Fatalf("names+all: %d %s", code, raw)
	}
	// several outputs need a directory for --out
	outFile := filepath.Join(t.TempDir(), "out.mp4")
	if err := os.WriteFile(outFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, payload, raw = runCLIProject(t, "project", "export", root, "main", "vertical", "--out", outFile, "--json")
	if code == ExitOK || payload["ok"] != false || !strings.Contains(raw, "directory") {
		t.Fatalf("multi out file: %d %s", code, raw)
	}
	// no timeline name
	code, _, _ = runCLIProject(t, "project", "export", root, "--json")
	if code == ExitOK {
		t.Fatal("export without names should fail")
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
	code, _, raw = runCLIProject(t, "project", "timeline", "create", "我的短剧", "vertical", "--title", "竖版", "--json")
	if code != ExitOK {
		t.Fatalf("timeline create by name: %d %s", code, raw)
	}
	code, payload, raw = runCLIProject(t, "timeline", "state", "--project", "我的短剧", "--timeline", "vertical", "--json")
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
