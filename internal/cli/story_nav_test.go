package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func navTestDoc(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "ep01")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "导航"); code != ExitOK {
		t.Fatalf("create: %s", errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林","voice":"冷硬"},
	  {"op":"add_character","id":"mo","name":"莫"},
	  {"op":"add_fact","id":"fact:x","text":"信在莫手里"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"],"goal":"逼问","conflict":"撒谎","outcome":"跟踪"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"林逼问莫"},
	  {"op":"add_block","beat":"b1","id":"l1","kind":"dialogue","character":"mo","intent":"岔开话题","text":"我没什么好说的。"},
	  {"op":"add_knowledge","character":"lin","fact":"fact:x","at":"b1"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops); code != ExitOK {
		t.Fatalf("apply: exit=%d out=%s err=%s", code, out, errOut)
	}
	return dir
}

func TestStoryNavCLI(t *testing.T) {
	dir := navTestDoc(t)

	// outline json + text
	code, out, errOut := runCLI(t, "story", "outline", dir, "--depth", "beat", "--json")
	if code != ExitOK || !strings.Contains(out, `"vivat.cli-story-outline@1"`) || !strings.Contains(out, `"id": "b1"`) || !strings.Contains(out, `"goal": "逼问"`) {
		t.Fatalf("outline json = %d %s %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "outline", dir, "--depth", "beat")
	if code != ExitOK || !strings.Contains(out, "scenes 1–1 of 1") || !strings.Contains(out, "b1 [turn] 林逼问莫") || !strings.Contains(out, "characters: lin(林) mo(莫)") {
		t.Fatalf("outline text = %d %s", code, out)
	}
	// read block text + json
	code, out, _ = runCLI(t, "story", "read", dir, "l1")
	if code != ExitOK || !strings.Contains(out, "block l1 (dialogue)") || !strings.Contains(out, "intent: 岔开话题") || !strings.Contains(out, "beat b1") {
		t.Fatalf("read text = %d %s", code, out)
	}
	code, out, _ = runCLI(t, "story", "read", dir, "sc1", "--json")
	if code != ExitOK || !strings.Contains(out, `"kind": "scene"`) || !strings.Contains(out, `"l1"`) {
		t.Fatalf("read scene json = %d %s", code, out)
	}
	if code, _, _ := runCLI(t, "story", "read", dir, "nope"); code != ExitError {
		t.Fatalf("read unknown id exit = %d", code)
	}
	// grep text
	code, out, _ = runCLI(t, "story", "grep", dir, "岔开")
	if code != ExitOK || !strings.Contains(out, "block.intent") || !strings.Contains(out, "sc1/b1/l1") {
		t.Fatalf("grep text = %d %s", code, out)
	}
	code, out, _ = runCLI(t, "story", "grep", dir, "茶楼", "--json")
	if code != ExitOK || !strings.Contains(out, `"vivat.cli-story-grep@1"`) || !strings.Contains(out, `"field": "location"`) {
		t.Fatalf("grep json = %d %s", code, out)
	}
	// refs text + json
	code, out, _ = runCLI(t, "story", "refs", dir, "fact:x")
	if code != ExitOK || !strings.Contains(out, "refs for fact fact:x") || !strings.Contains(out, "knowledge") || !strings.Contains(out, "lin") {
		t.Fatalf("refs text = %d %s", code, out)
	}
	code, out, _ = runCLI(t, "story", "refs", dir, "lin", "--json")
	if code != ExitOK || !strings.Contains(out, `"kind": "character"`) || !strings.Contains(out, `"pov"`) {
		t.Fatalf("refs json = %d %s", code, out)
	}
	if code, _, _ := runCLI(t, "story", "refs", dir, "nope"); code != ExitError {
		t.Fatalf("refs unknown id exit = %d", code)
	}
}
