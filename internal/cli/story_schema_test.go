package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorySchemaCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	code, out, errOut := runCLI(t, "story", "schema", "--json")
	if code != ExitOK {
		t.Fatalf("story schema --json exit = %d stderr = %s", code, errOut)
	}
	var payload struct {
		Format   string `json:"format"`
		Set      string `json:"set"`
		Document string `json:"document"`
		Ops      []struct {
			Name   string `json:"name"`
			Fields []struct {
				Name     string   `json:"name"`
				Type     string   `json:"type"`
				Required bool     `json:"required"`
				Enum     []string `json:"enum"`
			} `json:"fields"`
		} `json:"ops"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("schema json: %v\n%s", err, out)
	}
	if payload.Format != "vivat.cli-story-schema@1" || payload.Set != "script" || payload.Document != "script-source@1" {
		t.Fatalf("schema header = %+v", payload)
	}
	if len(payload.Ops) != 37 {
		t.Fatalf("script ops = %d, want 37", len(payload.Ops))
	}
	foundCharacter := false
	for _, op := range payload.Ops {
		if op.Name != "add_character" {
			continue
		}
		foundCharacter = true
		fields := map[string]bool{}
		for _, f := range op.Fields {
			fields[f.Name] = true
		}
		for _, want := range []string{"want", "need", "lie", "truth", "wound"} {
			if !fields[want] {
				t.Errorf("add_character schema missing field %q", want)
			}
		}
	}
	if !foundCharacter {
		t.Fatal("add_character not in script schema")
	}

	// --op narrows to one op; text output prints one field per line.
	code, out, errOut = runCLI(t, "story", "schema", "--op", "add_state")
	if code != ExitOK {
		t.Fatalf("story schema --op exit = %d stderr = %s", code, errOut)
	}
	for _, want := range []string{"add_state", "character", "required", "at", "goal", "mask", "tension"} {
		if !strings.Contains(out, want) {
			t.Errorf("schema --op add_state missing %q:\n%s", want, out)
		}
	}
	code, out, errOut = runCLI(t, "story", "schema", "--op", "set_meta", "--json")
	if code != ExitOK || !strings.Contains(out, `"name": "expression"`) {
		t.Fatalf("set_meta schema missing expression: (%d) %s %s", code, out, errOut)
	}

	// Other sets and all.
	code, out, errOut = runCLI(t, "story", "schema", "--set", "shots", "--json")
	if code != ExitOK || !strings.Contains(out, `"format": "vivat.cli-story-schema@1"`) || !strings.Contains(out, `"set": "shots"`) || !strings.Contains(out, `"name": "add_take"`) {
		t.Fatalf("shots schema = (%d) %s %s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "story", "schema", "--set", "all", "--json")
	if code != ExitOK {
		t.Fatalf("schema all exit = %d stderr = %s", code, errOut)
	}
	var all struct {
		Sets []struct {
			Set string `json:"set"`
		} `json:"sets"`
	}
	if err := json.Unmarshal([]byte(out), &all); err != nil || len(all.Sets) != 4 {
		t.Fatalf("schema all = %s (%v)", out, err)
	}

	// Unknown set / op are usage errors with guidance.
	if code, _, _ := runCLI(t, "story", "schema", "--set", "bogus"); code != ExitUsage {
		t.Fatalf("bogus set exit = %d", code)
	}
	code, _, errOut = runCLI(t, "story", "schema", "--op", "add_charcter")
	if code != ExitUsage || !strings.Contains(errOut, `did you mean "add_character"`) || !strings.Contains(errOut, "valid ops") {
		t.Fatalf("bogus op = (%d) %s", code, errOut)
	}
}

func TestStoryApplyHelpCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	code, out, errOut := runCLI(t, "story", "apply", "--help")
	if code != ExitOK {
		t.Fatalf("story apply --help exit = %d stderr = %s", code, errOut)
	}
	for _, want := range []string{"usage: vivat story apply", "add_character", "want", "wound", "add_state", "tension", "vivat story schema --set script --json"} {
		if !strings.Contains(out, want) {
			t.Errorf("story apply --help missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = runCLI(t, "story", "apply", "--help", "--json")
	if code != ExitOK {
		t.Fatalf("story apply --help --json exit = %d stderr = %s", code, errOut)
	}
	var help struct {
		Format string `json:"format"`
		Set    string `json:"set"`
		Usage  string `json:"usage"`
		Ops    []struct {
			Name string `json:"name"`
		} `json:"ops"`
	}
	if err := json.Unmarshal([]byte(out), &help); err != nil {
		t.Fatalf("apply help json: %v\n%s", err, out)
	}
	if help.Format != "vivat.cli-story-apply-help@1" || help.Set != "script" || help.Usage == "" || len(help.Ops) != 37 {
		t.Fatalf("apply help json = %+v (ops %d)", help, len(help.Ops))
	}

	cases := map[string]string{
		"shots":  "add_take",
		"kernel": "add_event",
		"series": "add_episode",
	}
	for set, wantOp := range cases {
		code, out, errOut := runCLI(t, "story", set, "apply", "--help")
		if code != ExitOK {
			t.Fatalf("%s apply --help exit = %d stderr = %s", set, code, errOut)
		}
		if !strings.Contains(out, wantOp) || !strings.Contains(out, "--set "+set) {
			t.Errorf("%s apply --help missing %q:\n%s", set, wantOp, out)
		}
	}
}

func TestStoryUnknownOpCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep01")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "demo", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	code, _, errOut := runCLI(t, "story", "apply", dir, "--ops", `[{"op":"bogus"}]`)
	if code != ExitError {
		t.Fatalf("unknown op exit = %d", code)
	}
	for _, want := range []string{`unknown op "bogus"`, "valid ops (37):", "add_character", "vivat story schema --set script"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("unknown op stderr missing %q:\n%s", want, errOut)
		}
	}
	code, _, errOut = runCLI(t, "story", "apply", dir, "--ops", `[{"op":"add_charcter","id":"c1"}]`)
	if code != ExitError || !strings.Contains(errOut, `did you mean "add_character"`) {
		t.Fatalf("typo op = (%d) %s", code, errOut)
	}
	// JSON error mode carries the same guidance.
	code, out, _ := runCLI(t, "story", "apply", dir, "--ops", `[{"op":"bogus"}]`, "--json")
	if code != ExitError {
		t.Fatalf("unknown op json exit = %d", code)
	}
	var fail struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &fail); err != nil || fail.OK || !strings.Contains(fail.Error, "valid ops (37):") {
		t.Fatalf("unknown op json payload = %s (%v)", out, err)
	}
}

func TestSkillHelpAndLsCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	code, out, errOut := runCLI(t, "skill", "--help")
	if code != ExitOK {
		t.Fatalf("skill --help exit = %d stderr = %s", code, errOut)
	}
	for _, want := range []string{"skill print", "list | ls", "story-writing"} {
		if !strings.Contains(out, want) {
			t.Errorf("skill --help missing %q:\n%s", want, out)
		}
	}
	code, out, errOut = runCLI(t, "skill", "ls")
	if code != ExitOK {
		t.Fatalf("skill ls exit = %d stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "story-writing") {
		t.Errorf("skill ls output missing bundled story-writing:\n%s", out)
	}
	code, out, errOut = runCLI(t, "story", "--help")
	if code != ExitOK || !strings.Contains(out, "vivat story schema") {
		t.Fatalf("story --help = (%d) %s %s", code, out, errOut)
	}
}
