package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoryCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep01")

	code, out, errOut := runCLI(t, "story", "create", dir, "--name", "雨夜", "--json")
	if code != ExitOK {
		t.Fatalf("create exit = %d, stderr = %s", code, errOut)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(out), &created); err != nil || created["format"] != "vivat.cli-story-create@1" || created["ok"] != true {
		t.Fatalf("create payload = %s (%v)", out, err)
	}
	file := filepath.Join(dir, "script.xml")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("script.xml not written: %v", err)
	}
	// Re-creating without --force is refused.
	if code, _, _ := runCLI(t, "story", "create", dir, "--json"); code != ExitError {
		t.Fatalf("create over existing: exit = %d", code)
	}

	ops := `[
	  {"op":"add_scene","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc1","role":"setup","summary":"林发现有人盯梢","device":"foreshadow","payoff":"b2"},
	  {"op":"add_beat","scene":"sc1","role":"reveal","summary":"纸条揭示盯梢者"},
	  {"op":"add_block","beat":"b1","kind":"dialogue","character":"lin","text":"谁？"},
	  {"op":"add_block","beat":"b1","kind":"shot","framing":"特写","movement":"缓推","durationSec":1.5,"text":"门缝滑进纸条"}
	]`
	// Dry-run does not advance the revision.
	code, out, errOut = runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--dry-run", "--json")
	if code != ExitOK {
		t.Fatalf("apply dry-run exit = %d, stderr = %s", code, errOut)
	}
	var dry map[string]any
	if err := json.Unmarshal([]byte(out), &dry); err != nil || dry["dryRun"] != true || dry["written"] != false || dry["revision"].(float64) != 1 {
		t.Fatalf("dry-run payload = %s (%v)", out, err)
	}
	// Real apply from revision 0.
	code, out, errOut = runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json")
	if code != ExitOK {
		t.Fatalf("apply exit = %d, stderr = %s", code, errOut)
	}
	var applied map[string]any
	if err := json.Unmarshal([]byte(out), &applied); err != nil || applied["format"] != "vivat.cli-story-apply@1" || applied["revision"].(float64) != 1 || applied["previousRevision"].(float64) != 0 {
		t.Fatalf("apply payload = %s (%v)", out, err)
	}
	createdIDs, _ := applied["createdIds"].(map[string]any)
	if createdIDs == nil || len(createdIDs["blocks"].([]any)) != 2 {
		t.Fatalf("createdIds = %v", applied["createdIds"])
	}
	// The receipt carries a line-level diff of script.xml (dry-run included).
	diffText, _ := applied["diff"].(string)
	if applied["changed"] != true || !strings.Contains(diffText, "+") || !strings.Contains(diffText, "@@ ") {
		t.Fatalf("apply diff = %v / %q", applied["changed"], diffText)
	}
	if dry["changed"] != true || dry["diff"] != diffText {
		t.Fatalf("dry-run diff differs from the real apply diff")
	}
	// A stale expected revision is a conflict and writes nothing.
	code, out, _ = runCLI(t, "story", "apply", dir, "--ops", `{"op":"set_meta","name":"x"}`, "--expected-revision", "0", "--json")
	if code != ExitError || !strings.Contains(out, "revision conflict") || !strings.Contains(out, `"revision": 1`) {
		t.Fatalf("conflict exit = %d out = %s", code, out)
	}

	// Show returns a summary (counts + outline window) by default; --full gives the document.
	code, out, errOut = runCLI(t, "story", "show", dir, "--json")
	if code != ExitOK {
		t.Fatalf("show exit = %d, stderr = %s", code, errOut)
	}
	var summary struct {
		Ok       bool `json:"ok"`
		Revision int  `json:"revision"`
		Outline  struct {
			TotalScenes int              `json:"totalScenes"`
			Scenes      []map[string]any `json:"scenes"`
		} `json:"outline"`
	}
	if err := json.Unmarshal([]byte(out), &summary); err != nil || !summary.Ok || summary.Revision != 1 || summary.Outline.TotalScenes != 1 || len(summary.Outline.Scenes) != 1 || strings.Contains(out, `"document"`) {
		t.Fatalf("show summary payload = %s (%v)", out, err)
	}
	// Show --full reports the whole document at revision 1.
	code, out, errOut = runCLI(t, "story", "show", dir, "--full", "--json")
	if code != ExitOK {
		t.Fatalf("show --full exit = %d, stderr = %s", code, errOut)
	}
	var shown struct {
		Ok       bool `json:"ok"`
		Document struct {
			Name     string `json:"name"`
			Revision int    `json:"revision"`
		} `json:"document"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil || !shown.Ok || shown.Document.Name != "雨夜" || shown.Document.Revision != 1 {
		t.Fatalf("show payload = %s (%v)", out, err)
	}

	// Check passes on the clean sample.
	code, out, errOut = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK {
		t.Fatalf("check exit = %d, out = %s, stderr = %s", code, out, errOut)
	}
	var report struct {
		Ok     bool `json:"ok"`
		Errors int  `json:"errors"`
		Shots  int  `json:"shots"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || !report.Ok || report.Errors != 0 || report.Shots != 1 {
		t.Fatalf("check payload = %s (%v)", out, err)
	}

	// Exports: Fountain to stdout, novel to a file, storyboard as JSON content.
	code, out, errOut = runCLI(t, "story", "export", dir, "--form", "script")
	if code != ExitOK || !strings.Contains(out, "INT. 茶楼 - NIGHT") || !strings.Contains(out, "谁？") || strings.Contains(out, "门缝滑进纸条") {
		t.Fatalf("script export exit = %d out = %s stderr = %s", code, out, errOut)
	}
	novelPath := filepath.Join(t.TempDir(), "ep01.md")
	code, _, errOut = runCLI(t, "story", "export", dir, "--form", "novel", "--out", novelPath)
	if code != ExitOK {
		t.Fatalf("novel export exit = %d stderr = %s", code, errOut)
	}
	novelBytes, err := os.ReadFile(novelPath)
	if err != nil || !strings.Contains(string(novelBytes), "lin：“谁？”") {
		t.Fatalf("novel export = %s (%v)", string(novelBytes), err)
	}
	code, out, errOut = runCLI(t, "story", "export", dir, "--form", "storyboard", "--json")
	if code != ExitOK {
		t.Fatalf("storyboard export exit = %d stderr = %s", code, errOut)
	}
	var exported struct {
		Ok      bool   `json:"ok"`
		Form    string `json:"form"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(out), &exported); err != nil || !exported.Ok || exported.Form != "storyboard" || !strings.Contains(exported.Content, "**s1** · 特写 / 缓推 / 1.5s") {
		t.Fatalf("storyboard export payload = %s (%v)", out, err)
	}

	// A speaker outside the scene cast fails check with exit 1.
	badOps := `[
	  {"op":"add_scene","id":"sc2","intExt":"EXT","location":"码头","timeOfDay":"DAWN","characters":["lin"]},
	  {"op":"add_beat","scene":"sc2","id":"b9","role":"turn"},
	  {"op":"add_block","beat":"b9","id":"l9","kind":"dialogue","character":"mo","text":"我来了。"}
	]`
	if code, _, errOut := runCLI(t, "story", "apply", dir, "--ops", badOps, "--expected-revision", "1", "--json"); code != ExitOK {
		t.Fatalf("bad ops apply exit = %d stderr = %s", code, errOut)
	}
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitError || !strings.Contains(out, "speaker_not_present") || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("check with speaker leak: exit = %d out = %s", code, out)
	}
}

func TestStoryKnowledgeCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep02")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "密信", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林","goal":"查清真相"},
	  {"op":"add_character","id":"mo","name":"莫"},
	  {"op":"add_fact","id":"fact:rain","text":"今夜大雨","public":true},
	  {"op":"add_fact","id":"fact:betray","text":"莫家已叛变"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"林撞见密信"},
	  {"op":"add_scene","id":"sc2","intExt":"EXT","location":"雨巷","timeOfDay":"NIGHT","pov":"mo","characters":["mo"]},
	  {"op":"add_beat","scene":"sc2","id":"b2","role":"turn","summary":"莫盘算"},
	  {"op":"add_block","beat":"b2","id":"a2","kind":"action","text":"莫走进雨夜。","mentions":["fact:rain"]},
	  {"op":"add_knowledge","character":"lin","fact":"fact:betray","at":"sc1","via":"witnessed"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}

	// Clean ledger passes check with characters/facts counted.
	code, out, errOut := runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK {
		t.Fatalf("check exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var report struct {
		Ok         bool `json:"ok"`
		Characters int  `json:"characters"`
		Facts      int  `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || !report.Ok || report.Characters != 2 || report.Facts != 2 {
		t.Fatalf("check payload = %s (%v)", out, err)
	}

	// POV packet for Mo at sc2 must contain the public fact but not the secret.
	code, out, errOut = runCLI(t, "story", "pov", dir, "--scene", "sc2", "--json")
	if code != ExitOK {
		t.Fatalf("pov exit = %d stderr = %s", code, errOut)
	}
	var pov struct {
		Ok        bool   `json:"ok"`
		Scene     string `json:"scene"`
		Character string `json:"character"`
		Context   struct {
			Knows []struct {
				Fact string `json:"fact"`
				Text string `json:"text"`
			} `json:"knows"`
			Secrets []struct {
				Fact string `json:"fact"`
			} `json:"secrets"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(out), &pov); err != nil || !pov.Ok || pov.Scene != "sc2" || pov.Character != "mo" || len(pov.Context.Knows) != 1 || pov.Context.Knows[0].Fact != "fact:rain" {
		t.Fatalf("pov payload = %s (%v)", out, err)
	}
	// The unknown fact is listed only as a red line (secrets), never as knowledge.
	if len(pov.Context.Secrets) != 1 || pov.Context.Secrets[0].Fact != "fact:betray" {
		t.Fatalf("pov secrets = %s", out)
	}
	knowsJSON, _ := json.Marshal(pov.Context.Knows)
	if strings.Contains(string(knowsJSON), "莫家已叛变") {
		t.Fatalf("unknown fact leaked into pov knows: %s", out)
	}
	// Lin at sc2 (explicit character) knows the secret.
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc2", "--character", "lin", "--json")
	if code != ExitOK || !strings.Contains(out, "莫家已叛变") || !strings.Contains(out, `"character": "lin"`) {
		t.Fatalf("lin pov = %s", out)
	}

	// Mo's POV scene mentions the secret → check fails with knowledge_leak.
	leak := `[{"op":"update_block","block":"a2","mentions":["fact:rain","fact:betray"]}]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", leak, "--expected-revision", "1", "--json"); code != ExitOK {
		t.Fatalf("apply leak exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitError || !strings.Contains(out, "knowledge_leak") || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("leak check exit = %d out = %s", code, out)
	}

	// Record Mo learning the secret at sc2 → check passes again.
	fix := `[{"op":"add_knowledge","character":"mo","fact":"fact:betray","at":"sc2","via":"toldBy:lin"}]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", fix, "--expected-revision", "2", "--json"); code != ExitOK {
		t.Fatalf("apply fix exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "story", "check", dir, "--json"); code != ExitOK {
		t.Fatalf("check after fix exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc2", "--json")
	if code != ExitOK || !strings.Contains(out, "莫家已叛变") || !strings.Contains(out, "toldBy:lin") {
		t.Fatalf("mo pov after learning = %s", out)
	}

	// Unknown scene is an error, in JSON mode too.
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc404", "--json")
	if code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "not found") {
		t.Fatalf("pov unknown scene exit = %d out = %s", code, out)
	}
}

func TestStoryKernelCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep05")

	code, out, errOut := runCLI(t, "story", "kernel", "create", dir, "--name", "雨夜 IP", "--json")
	if code != ExitOK {
		t.Fatalf("kernel create exit = %d stderr = %s", code, errOut)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(out), &created); err != nil || created["format"] != "vivat.cli-story-kernel-create@1" || created["ok"] != true {
		t.Fatalf("kernel create payload = %s (%v)", out, err)
	}
	kops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_character","id":"mo","name":"莫"},
	  {"op":"add_fact","id":"fact:rain","text":"今夜大雨","public":true},
	  {"op":"add_event","id":"e1","title":"雨夜结盟","characters":["lin"]},
	  {"op":"add_event","id":"e2","title":"莫家背叛","requires":["e1"],"characters":["lin","mo"]},
	  {"op":"add_event","id":"e3","title":"支线：莫家救场","variant":true}
	]`
	code, out, errOut = runCLI(t, "story", "kernel", "apply", dir, "--ops", kops, "--expected-revision", "0", "--json")
	if code != ExitOK {
		t.Fatalf("kernel apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var applied map[string]any
	if err := json.Unmarshal([]byte(out), &applied); err != nil || applied["format"] != "vivat.cli-story-kernel-apply@1" || applied["revision"].(float64) != 1 {
		t.Fatalf("kernel apply payload = %s (%v)", out, err)
	}
	createdIDs, _ := applied["createdIds"].(map[string]any)
	if createdIDs == nil || len(createdIDs["events"].([]any)) != 3 {
		t.Fatalf("kernel createdIds = %v", applied["createdIds"])
	}

	code, out, errOut = runCLI(t, "story", "kernel", "show", dir, "--json")
	if code != ExitOK {
		t.Fatalf("kernel show exit = %d stderr = %s", code, errOut)
	}
	var shown struct {
		Ok     bool `json:"ok"`
		Counts struct {
			Events   int `json:"events"`
			Variants int `json:"variants"`
		} `json:"counts"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil || !shown.Ok || shown.Counts.Events != 3 || shown.Counts.Variants != 1 {
		t.Fatalf("kernel show payload = %s (%v)", out, err)
	}
	if code, out, errOut := runCLI(t, "story", "kernel", "check", dir, "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("kernel check exit = %d out = %s stderr = %s", code, out, errOut)
	}
	// Stale expected revision is a conflict.
	if code, out, _ := runCLI(t, "story", "kernel", "apply", dir, "--ops", `{"op":"set_meta","name":"x"}`, "--expected-revision", "0", "--json"); code != ExitError || !strings.Contains(out, "revision conflict") {
		t.Fatalf("kernel conflict exit = %d out = %s", code, out)
	}

	// The script lives in the same directory and anchors to the sibling kernel.
	if code, out, errOut := runCLI(t, "story", "create", dir, "--name", "雨夜 剧本", "--json"); code != ExitOK {
		t.Fatalf("story create exit = %d out = %s stderr = %s", code, out, errOut)
	}
	sops := `[
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"雨夜结盟","covers":["e1"]},
	  {"op":"set_meta","omits":["e2"]}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", sops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("story apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK {
		t.Fatalf("anchored check exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var report struct {
		Ok     bool   `json:"ok"`
		Kernel string `json:"kernel"`
		Errors int    `json:"errors"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || !report.Ok || report.Kernel != "ip.xml" || report.Errors != 0 {
		t.Fatalf("anchored check payload = %s (%v)", out, err)
	}

	// Covering an unknown kernel event fails check.
	bad := `[{"op":"update_beat","beat":"b1","covers":["e1","e404"]},{"op":"set_meta","omits":[]}]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", bad, "--expected-revision", "1", "--json"); code != ExitOK {
		t.Fatalf("bad anchoring apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitError || !strings.Contains(out, "kernel_unknown_event") || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("kernel error check exit = %d out = %s", code, out)
	}
}

func TestStoryToTimelineCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep06")
	out := filepath.Join(t.TempDir(), "cut06")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "雨夜", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"setup","summary":"林发现盯梢"},
	  {"op":"add_block","beat":"b1","id":"s1","kind":"shot","framing":"特写","movement":"缓推","durationSec":1.5,"text":"门缝滑进纸条"},
	  {"op":"add_block","beat":"b1","id":"l1","kind":"dialogue","character":"lin","text":"谁？"},
	  {"op":"add_beat","scene":"sc1","id":"b2","role":"turn","summary":"纸条揭示盯梢者"}
	]`
	if code, out2, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out2, errOut)
	}
	code, outStr, errOut := runCLI(t, "story", "to-timeline", dir, "--out", out, "--json")
	if code != ExitOK {
		t.Fatalf("to-timeline exit = %d out = %s stderr = %s", code, outStr, errOut)
	}
	var payload struct {
		Ok     bool `json:"ok"`
		Result struct {
			Duration float64 `json:"duration"`
			Cards    int     `json:"cards"`
			Captions int     `json:"captions"`
			Markers  int     `json:"markers"`
			Shots    int     `json:"shots"`
			Revision int     `json:"revision"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(outStr), &payload); err != nil || !payload.Ok {
		t.Fatalf("to-timeline payload = %s (%v)", outStr, err)
	}
	// s1 1.5 + l1 1.2 + b2 card 2.0 = 4.7s
	if payload.Result.Duration != 4.7 || payload.Result.Cards != 2 || payload.Result.Captions != 1 || payload.Result.Markers != 3 || payload.Result.Shots != 1 {
		t.Fatalf("result = %+v", payload.Result)
	}
	if _, err := os.Stat(filepath.Join(out, "index.tlml.html")); err != nil {
		t.Fatalf("index.tlml.html missing: %v", err)
	}
	// The projected timeline passes `vivat timeline check`.
	if code, outStr, errOut := runCLI(t, "timeline", "check", out, "--json"); code != ExitOK {
		t.Fatalf("timeline check exit = %d out = %s stderr = %s", code, outStr, errOut)
	}
	// Refuses to overwrite without --force; --force succeeds.
	if code, _, errOut := runCLI(t, "story", "to-timeline", dir, "--out", out, "--json"); code != ExitError {
		t.Fatalf("overwrite without force: exit = %d stderr = %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "story", "to-timeline", dir, "--out", out, "--force", "--width", "1080", "--height", "1920", "--json"); code != ExitOK {
		t.Fatalf("force exit = %d stderr = %s", code, errOut)
	}
}

func TestStoryDevicesCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	// Catalog listing and lookup.
	code, out, errOut := runCLI(t, "story", "devices", "--json")
	if code != ExitOK {
		t.Fatalf("devices exit = %d stderr = %s", code, errOut)
	}
	var list struct {
		Ok      bool `json:"ok"`
		Count   int  `json:"count"`
		Devices []struct {
			ID       string `json:"id"`
			Category string `json:"category"`
			Label    string `json:"label"`
		} `json:"devices"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || !list.Ok || list.Count < 8 {
		t.Fatalf("devices payload = %s (%v)", out, err)
	}
	code, out, _ = runCLI(t, "story", "devices", "--category", "pacing", "--json")
	if code != ExitOK || !strings.Contains(out, `"category": "pacing"`) {
		t.Fatalf("pacing filter = %s", out)
	}
	code, out, _ = runCLI(t, "story", "device", "foreshadow", "--json")
	if code != ExitOK || !strings.Contains(out, `"label": "伏笔"`) || !strings.Contains(out, `"key": "subject"`) {
		t.Fatalf("device show = %s", out)
	}
	if code, out, _ := runCLI(t, "story", "device", "nope", "--json"); code != ExitError || !strings.Contains(out, `"ok": false`) {
		t.Fatalf("unknown device exit = %d out = %s", code, out)
	}

	// Instantiate into a scene.
	dir := filepath.Join(t.TempDir(), "ep07")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "雨夜", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	base := `[
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"开场"}
	]`
	if code, _, errOut := runCLI(t, "story", "apply", dir, "--ops", base, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d stderr = %s", code, errOut)
	}
	code, out, errOut = runCLI(t, "story", "instantiate", dir, "--scene", "sc1", "--device", "foreshadow", "--param", "subject=密信", "--expected-revision", "1", "--json")
	if code != ExitOK {
		t.Fatalf("instantiate exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var inst struct {
		Ok         bool `json:"ok"`
		Applied    int  `json:"applied"`
		Revision   int  `json:"revision"`
		CreatedIDs struct {
			Beats []string `json:"beats"`
		} `json:"createdIds"`
	}
	if err := json.Unmarshal([]byte(out), &inst); err != nil || !inst.Ok || inst.Applied != 2 || inst.Revision != 2 || strings.Join(inst.CreatedIDs.Beats, ",") != "foreshadow-1,foreshadow-2" {
		t.Fatalf("instantiate payload = %s (%v)", out, err)
	}
	// Quest chain with 4 stages.
	code, out, errOut = runCLI(t, "story", "instantiate", dir, "--scene", "sc1", "--device", "quest-chain", "--param", "stages=4", "--param", "subject=寻药", "--expected-revision", "2", "--json")
	if code != ExitOK || !strings.Contains(out, "quest-chain-4") || !strings.Contains(out, `"applied": 4`) {
		t.Fatalf("quest instantiate exit = %d out = %s stderr = %s", code, out, errOut)
	}
	// Everything instantiates cleanly: check passes with no issues.
	code, out, errOut = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK {
		t.Fatalf("check exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var report struct {
		Ok     bool `json:"ok"`
		Issues []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || !report.Ok {
		t.Fatalf("check payload = %s (%v)", out, err)
	}
	// Only the scene-card advisory may be present (the fixture scene has no goal / conflict / outcome).
	for _, is := range report.Issues {
		if is.Code != "scene_spine_missing" {
			t.Fatalf("unexpected check issue: %s", out)
		}
	}
	// Unknown device / bad param fail.
	if code, out, _ := runCLI(t, "story", "instantiate", dir, "--scene", "sc1", "--device", "nope", "--json"); code != ExitError || !strings.Contains(out, "unknown device") {
		t.Fatalf("unknown device instantiate: exit = %d out = %s", code, out)
	}
	if code, out, _ := runCLI(t, "story", "instantiate", dir, "--scene", "sc1", "--device", "foreshadow", "--param", "bogus=1", "--json"); code != ExitError || !strings.Contains(out, "unknown param") {
		t.Fatalf("bad param instantiate: exit = %d out = %s", code, out)
	}
}

func TestStoryToTimelineRefsCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epR")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "雨夜", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(dir, "media", "shot.mp4")
	if err := os.WriteFile(clip, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	ops := `[
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"镜头"},
	  {"op":"add_block","beat":"b1","id":"s1","kind":"shot","ref":"media/shot.mp4","durationSec":1.5,"text":"真镜头"},
	  {"op":"add_block","beat":"b1","id":"s2","kind":"shot","ref":"media/none.mp4","durationSec":2,"text":"缺素材的文字卡"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	out := filepath.Join(t.TempDir(), "cutR")
	code, outStr, errOut := runCLI(t, "story", "to-timeline", dir, "--out", out, "--json")
	if code != ExitOK {
		t.Fatalf("to-timeline exit = %d out = %s stderr = %s", code, outStr, errOut)
	}
	var payload struct {
		Ok     bool `json:"ok"`
		Result struct {
			Clips    int     `json:"clips"`
			Cards    int     `json:"cards"`
			Duration float64 `json:"duration"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(outStr), &payload); err != nil || !payload.Ok || payload.Result.Clips != 1 || payload.Result.Cards != 1 || payload.Result.Duration != 3.5 {
		t.Fatalf("to-timeline payload = %s (%v)", outStr, err)
	}
	if code, outStr, errOut := runCLI(t, "timeline", "check", out, "--json"); code != ExitOK {
		t.Fatalf("timeline check exit = %d out = %s stderr = %s", code, outStr, errOut)
	}
	// --refs off projects every shot as a text card.
	outOff := filepath.Join(t.TempDir(), "cutR-off")
	code, outStr, _ = runCLI(t, "story", "to-timeline", dir, "--out", outOff, "--refs", "off", "--json")
	if code != ExitOK || !strings.Contains(outStr, `"clips": 0`) || !strings.Contains(outStr, `"cards": 2`) {
		t.Fatalf("refs off payload = %s", outStr)
	}
	if code, outStr, _ := runCLI(t, "story", "to-timeline", dir, "--out", filepath.Join(t.TempDir(), "cutR-bad"), "--refs", "wat", "--json"); code != ExitError || !strings.Contains(outStr, "refs must be auto|off") {
		t.Fatalf("bad refs exit = %d out = %s", code, outStr)
	}
}

func TestStorySimulateCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epS")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "门", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_flag","id":"intro","desc":"开场","initial":true},
	  {"op":"add_flag","id":"has_key","desc":"拿到钥匙"},
	  {"op":"add_flag","id":"never","desc":"永假"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"门厅","timeOfDay":"NIGHT"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"setup","summary":"找到钥匙","sets":["has_key"]},
	  {"op":"add_beat","scene":"sc1","id":"b2","role":"turn","summary":"开门","when":["has_key"]}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, errOut := runCLI(t, "story", "simulate", dir, "--json")
	if code != ExitOK {
		t.Fatalf("simulate exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var sim struct {
		Ok        bool     `json:"ok"`
		Flags     int      `json:"flags"`
		Beats     int      `json:"beats"`
		Reachable int      `json:"reachable"`
		Final     []string `json:"final"`
		Steps     []any    `json:"steps"`
		Issues    []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &sim); err != nil || !sim.Ok || sim.Flags != 3 || sim.Beats != 2 || sim.Reachable != 2 || len(sim.Steps) != 2 {
		t.Fatalf("simulate payload = %s (%v)", out, err)
	}
	if strings.Join(sim.Final, ",") != "has_key,intro" {
		t.Fatalf("final flags = %v", sim.Final)
	}
	if len(sim.Issues) != 1 || sim.Issues[0].Code != "flag_never_set" {
		t.Fatalf("simulate issues = %+v", sim.Issues)
	}
	// check reports the same warning and the flags count.
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"flags": 3`) || !strings.Contains(out, "flag_never_set") {
		t.Fatalf("check payload = %s", out)
	}
	// A beat whose flag is never set fails simulate and check.
	badOps := `[{"op":"add_beat","scene":"sc1","id":"b3","role":"payoff","summary":"打不开","when":["never"]}]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", badOps, "--expected-revision", "1", "--json"); code != ExitOK {
		t.Fatalf("apply bad exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, _ = runCLI(t, "story", "simulate", dir, "--json")
	if code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "precondition_unmet") {
		t.Fatalf("simulate unmet exit = %d out = %s", code, out)
	}
	if code, out, _ := runCLI(t, "story", "check", dir, "--json"); code != ExitError || !strings.Contains(out, "precondition_unmet") {
		t.Fatalf("check unmet exit = %d out = %s", code, out)
	}
}

func TestStoryDevicesPackCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := filepath.Join(t.TempDir(), "epP")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "店", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	base := `[
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"店","timeOfDay":"DAY"},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"开场"}
	]`
	if code, _, errOut := runCLI(t, "story", "apply", dir, "--ops", base, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d stderr = %s", code, errOut)
	}
	packPath := filepath.Join(t.TempDir(), "acme.json")
	pack := `{
	  "name": "acme",
	  "devices": [{
	    "id": "acme/price-tag", "version": 1, "category": "structure", "label": "价格牌",
	    "when": "亮出价格", "guidance": "价格与前文目标一致",
	    "params": [{"key": "price", "label": "价格", "type": "string", "default": "¥99"}],
	    "beats": [
	      {"key": "offer", "role": "turn", "device": true, "summary": "亮出价格：{price}", "tags": ["promo"]},
	      {"key": "close", "role": "payoff", "summary": "成交拍板"}
	    ]
	  }]
	}`
	if err := os.WriteFile(packPath, []byte(pack), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLI(t, "story", "devices", "validate", packPath, "--json")
	if code != ExitOK || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"devices": 1`) {
		t.Fatalf("validate exit = %d out = %s stderr = %s", code, out, errOut)
	}
	// A pack using the reserved builtin namespace fails validation.
	badPath := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badPath, []byte(strings.Replace(pack, `"acme/price-tag"`, `"builtin/price-tag"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runCLI(t, "story", "devices", "validate", badPath, "--json"); code != ExitError || !strings.Contains(out, "device_id_builtin") {
		t.Fatalf("bad validate exit = %d out = %s", code, out)
	}
	if code, _, _ := runCLI(t, "story", "devices", "add", badPath, "--json"); code != ExitError {
		t.Fatalf("bad add exit = %d", code)
	}

	code, out, errOut = runCLI(t, "story", "devices", "add", packPath, "--json")
	if code != ExitOK || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, "acme.json") {
		t.Fatalf("add exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, "story", "devices", "add", packPath, "--json"); code != ExitError {
		t.Fatalf("duplicate add without force exit = %d", code)
	}
	if code, out, _ := runCLI(t, "story", "devices", "--source", "user", "--json"); code != ExitOK || !strings.Contains(out, `"count": 1`) || !strings.Contains(out, "acme/price-tag") || !strings.Contains(out, `"source": "user"`) {
		t.Fatalf("devices user source = %s", out)
	}
	if code, out, _ := runCLI(t, "story", "devices", "dir", "--json"); code != ExitOK || !strings.Contains(out, "acme.json") || !strings.Contains(out, `"format": "vivat.cli-story-devices-dir@1"`) {
		t.Fatalf("devices dir = %s", out)
	}

	code, out, errOut = runCLI(t, "story", "instantiate", dir, "--scene", "sc1", "--device", "acme/price-tag", "--param", "price=¥199", "--expected-revision", "1", "--json")
	if code != ExitOK || !strings.Contains(out, "price-tag-1") || !strings.Contains(out, "price-tag-2") {
		t.Fatalf("instantiate exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "story", "check", dir, "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("check exit = %d out = %s stderr = %s", code, out, errOut)
	}
	if code, out, _ := runCLI(t, "story", "devices", "remove", "acme", "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("remove exit = %d out = %s", code, out)
	}
	if code, out, _ := runCLI(t, "story", "devices", "--source", "user", "--json"); code != ExitOK || !strings.Contains(out, `"count": 0`) {
		t.Fatalf("devices after remove = %s", out)
	}
}

func TestStoryLeakscanCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epL")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "密信", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_fact","id":"fact:rain","text":"今夜大雨","public":true},
	  {"op":"add_fact","id":"fact:betray","text":"莫家已叛变"},
	  {"op":"add_fact","id":"fact:letter","text":"那封信在莫手里"},
	  {"op":"add_knowledge","character":"lin","fact":"fact:betray","at":"sc1","via":"witnessed"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"开场"},
	  {"op":"add_block","beat":"b1","id":"a1","kind":"action","text":"林倚窗，想着那封信。"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}

	oldAsk := storyLeakAsk
	t.Cleanup(func() { storyLeakAsk = oldAsk })
	var gotProvider, gotModel, gotPrompt string
	var gotTemp float64
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		gotProvider, gotModel, gotPrompt, gotTemp = provider, model, prompt, temperature
		return `{"findings":[{"block":"a1","fact":"fact:letter","quote":"想着那封信","reason":"林还没收到信","confidence":0.9}]}`, nil
	}
	code, out, errOut := runCLI(t, "story", "leakscan", dir, "--provider", "p1", "--model", "m1", "--temperature", "0.2", "--json")
	if code != ExitError {
		t.Fatalf("leakscan exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var payload struct {
		Ok       bool     `json:"ok"`
		Name     string   `json:"name"`
		Units    int      `json:"units"`
		Scenes   []string `json:"scenes"`
		Findings []struct {
			Scene      string  `json:"scene"`
			Character  string  `json:"character"`
			Block      string  `json:"block"`
			Fact       string  `json:"fact"`
			Confidence float64 `json:"confidence"`
		} `json:"findings"`
		Issues []struct {
			Code     string `json:"code"`
			Severity string `json:"severity"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Ok || payload.Name != "密信" || payload.Units != 1 || len(payload.Findings) != 1 || len(payload.Issues) != 1 {
		t.Fatalf("leakscan payload = %s (%v)", out, err)
	}
	f := payload.Findings[0]
	if f.Scene != "sc1" || f.Character != "lin" || f.Block != "a1" || f.Fact != "fact:letter" || f.Confidence != 0.9 {
		t.Fatalf("finding = %+v", f)
	}
	if payload.Issues[0].Code != "knowledge_leak_llm" || payload.Issues[0].Severity != "warning" {
		t.Fatalf("issues = %+v", payload.Issues)
	}
	if gotProvider != "p1" || gotModel != "m1" || gotTemp != 0.2 || !strings.Contains(gotPrompt, "SECRET FACTS") || !strings.Contains(gotPrompt, "fact:letter") || !strings.Contains(gotPrompt, "fact:betray") {
		t.Fatalf("ask args provider=%q model=%q temp=%v prompt:\n%s", gotProvider, gotModel, gotTemp, gotPrompt)
	}
	// Threshold filter drops the 0.9 finding.
	if code, out, _ := runCLI(t, "story", "leakscan", dir, "--min-confidence", "0.95", "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) || strings.Contains(out, `"block": "a1"`) {
		t.Fatalf("threshold leakscan exit = %d out = %s", code, out)
	}
	// Clean answer and filter errors (default temperature is 0).
	askCalls := 0
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		askCalls++
		gotTemp = temperature
		return `{"findings":[]}`, nil
	}
	code, out, _ = runCLI(t, "story", "leakscan", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"ok": true`) || strings.Contains(out, `"cached": true`) {
		t.Fatalf("clean leakscan exit = %d out = %s", code, out)
	}
	if gotTemp != 0 {
		t.Fatalf("default temperature = %v, want 0", gotTemp)
	}
	if code, out, _ := runCLI(t, "story", "leakscan", dir, "--scene", "sc404", "--json"); code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "not found") {
		t.Fatalf("unknown scene exit = %d out = %s", code, out)
	}
	// Same content + parameters → cached report, the model is not called; the
	// cache is per (content, provider, model, temperature, min-confidence, scene).
	callsBefore := askCalls
	storyLeakAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		askCalls++
		return "", fmt.Errorf("model offline")
	}
	code, out, _ = runCLI(t, "story", "leakscan", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"cached": true`) || !strings.Contains(out, `"ok": true`) || askCalls != callsBefore {
		t.Fatalf("cached leakscan exit = %d out = %s calls=%d", code, out, askCalls)
	}
	// --refresh calls the model again (and reports its error).
	if code, out, _ := runCLI(t, "story", "leakscan", dir, "--json", "--refresh"); code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "model offline") || askCalls != callsBefore+1 {
		t.Fatalf("refresh leakscan exit = %d out = %s", code, out)
	}
}

func TestStoryMemoryCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epMem")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "密信", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_character","id":"mo","name":"莫"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"林撞见密信"},
	  {"op":"add_scene","id":"sc2","intExt":"EXT","location":"雨巷","timeOfDay":"DAWN","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc2","id":"b2","role":"turn","summary":"次日"},
	  {"op":"add_memory","character":"lin","at":"b1","text":"林记得门缝滑进的纸条","feeling":"警觉","salience":0.9,"distortion":"他以为是风"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, errOut := runCLI(t, "story", "pov", dir, "--scene", "sc2", "--json")
	if code != ExitOK {
		t.Fatalf("pov exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var payload struct {
		Context struct {
			Memories []struct {
				At         string  `json:"at"`
				Scene      string  `json:"scene"`
				Text       string  `json:"text"`
				Feeling    string  `json:"feeling"`
				Salience   float64 `json:"salience"`
				Distortion string  `json:"distortion"`
				Derived    bool    `json:"derived"`
			} `json:"memories"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || len(payload.Context.Memories) != 1 {
		t.Fatalf("pov payload = %s (%v)", out, err)
	}
	m := payload.Context.Memories[0]
	if m.At != "b1" || m.Scene != "sc1" || m.Text != "林记得门缝滑进的纸条" || m.Feeling != "警觉" || m.Salience != 0.9 || m.Distortion != "他以为是风" || m.Derived {
		t.Fatalf("memory = %+v", m)
	}
	// Text output lists the memory stream too.
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc2")
	if code != ExitOK || !strings.Contains(out, "memories (1):") || !strings.Contains(out, "林记得门缝滑进的纸条") || !strings.Contains(out, "remembers it as: 他以为是风") {
		t.Fatalf("pov text = %s", out)
	}
	// check reports the memory count.
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"memory": 1`) {
		t.Fatalf("check payload = %s", out)
	}
}

func TestStoryStateArcCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epArc")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "弧光", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林","want":"查清家变真相","need":"学会信任别人"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"林发现密信"},
	  {"op":"add_scene","id":"sc2","intExt":"EXT","location":"雨巷","timeOfDay":"DAWN","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc2","id":"b2","role":"transition","summary":"林决定求助"},
	  {"op":"add_state","character":"lin","at":"sc1","goal":"查清真相","mask":"公事公办","tension":"嘴硬心软"},
	  {"op":"add_state","character":"lin","at":"b2","goal":"保住莫家","mask":"失控的恨","tension":"开始怀疑父亲"},
	  {"op":"add_arc","id":"lin-growth","character":"lin","from":"谁也不信","to":"愿意托付","turns":["b1","b2"]}
	]`
	// The transition beat with no cause would warn state_without_cause; b2 role is set to turn below via a second apply.
	ops = strings.Replace(ops, `"role":"transition","summary":"林决定求助"`, `"role":"turn","summary":"林决定求助"`, 1)
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	code, out, errOut := runCLI(t, "story", "pov", dir, "--scene", "sc2", "--json")
	if code != ExitOK {
		t.Fatalf("pov exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var payload struct {
		Context struct {
			Want  string `json:"want"`
			Need  string `json:"need"`
			State *struct {
				At      string `json:"at"`
				Goal    string `json:"goal"`
				Mask    string `json:"mask"`
				Tension string `json:"tension"`
			} `json:"state"`
		} `json:"context"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Context.Want != "查清家变真相" || payload.Context.Need != "学会信任别人" {
		t.Fatalf("pov core = %s (%v)", out, err)
	}
	if payload.Context.State == nil || payload.Context.State.At != "b2" || payload.Context.State.Goal != "保住莫家" || payload.Context.State.Mask != "失控的恨" || payload.Context.State.Tension != "开始怀疑父亲" {
		t.Fatalf("pov state = %+v", payload.Context.State)
	}
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc2")
	if code != ExitOK || !strings.Contains(out, "want: 查清家变真相") || !strings.Contains(out, "state @b2:") || !strings.Contains(out, "tension=开始怀疑父亲") {
		t.Fatalf("pov text = %s", out)
	}
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"states": 2`) || !strings.Contains(out, `"arcs": 1`) || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("check payload = %s", out)
	}
}

func TestStoryRelationsArcReplayCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epRel")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "关系", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_character","id":"mo","name":"莫"},
	  {"op":"add_flag","id":"gate"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"初遇"},
	  {"op":"add_scene","id":"sc2","intExt":"EXT","location":"雨巷","timeOfDay":"NIGHT","pov":"lin","characters":["lin","mo"]},
	  {"op":"add_beat","scene":"sc2","id":"b2","role":"payoff","summary":"共患难","sets":["gate"]},
	  {"op":"add_scene","id":"sc3","intExt":"EXT","location":"渡口","timeOfDay":"DAWN","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc3","id":"b3","role":"turn","summary":"托付"},
	  {"op":"add_relation","from":"lin","to":"mo","kind":"对手","stance":"不信任"},
	  {"op":"add_relation","from":"lin","to":"mo","at":"sc2","kind":"盟友","stance":"开始依赖"},
	  {"op":"add_state","character":"lin","at":"b2","goal":"保住莫家"},
	  {"op":"add_memory","character":"lin","at":"b3","text":"林记得那天的渡口"},
	  {"op":"add_arc","id":"lin-growth","character":"lin","from":"谁也不信","to":"愿意托付","turns":["b1","b2","b3"]}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	// POV at sc2: effective relation + state.
	code, out, _ := runCLI(t, "story", "pov", dir, "--scene", "sc2", "--json")
	var pov struct {
		Context struct {
			State *struct {
				Goal string `json:"goal"`
			} `json:"state"`
			Relations []struct {
				To     string `json:"to"`
				Kind   string `json:"kind"`
				Stance string `json:"stance"`
				At     string `json:"at"`
			} `json:"relations"`
		} `json:"context"`
	}
	if code != ExitOK || json.Unmarshal([]byte(out), &pov) != nil || pov.Context.State == nil || pov.Context.State.Goal != "保住莫家" || len(pov.Context.Relations) != 1 {
		t.Fatalf("pov payload = %s", out)
	}
	if r := pov.Context.Relations[0]; r.To != "mo" || r.Kind != "盟友" || r.Stance != "开始依赖" || r.At != "sc2" {
		t.Fatalf("relation = %+v", r)
	}
	code, out, _ = runCLI(t, "story", "pov", dir, "--scene", "sc2")
	if code != ExitOK || !strings.Contains(out, "relations (1):") || !strings.Contains(out, "→ mo (莫) · 盟友 · 开始依赖") {
		t.Fatalf("pov text = %s", out)
	}
	// Simulate: arc turn replay (b1 idle, b2 flag+state+relation, b3 memory).
	code, out, _ = runCLI(t, "story", "simulate", dir, "--json")
	if code != ExitOK {
		t.Fatalf("simulate exit = %d out = %s", code, out)
	}
	var sim struct {
		OK   bool `json:"ok"`
		Arcs []struct {
			ID      string `json:"id"`
			Changed int    `json:"changed"`
			Total   int    `json:"total"`
			Turns   []struct {
				Beat    string   `json:"beat"`
				Changed bool     `json:"changed"`
				Reasons []string `json:"reasons"`
			} `json:"turns"`
		} `json:"arcs"`
		Issues []struct {
			Code string `json:"code"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &sim); err != nil || !sim.OK || len(sim.Arcs) != 1 {
		t.Fatalf("simulate payload = %s (%v)", out, err)
	}
	arc := sim.Arcs[0]
	if arc.ID != "lin-growth" || arc.Changed != 2 || arc.Total != 3 || arc.Turns[0].Changed || strings.Join(arc.Turns[1].Reasons, ",") != "flag,state,relation" || strings.Join(arc.Turns[2].Reasons, ",") != "memory" {
		t.Fatalf("arc replay = %+v", arc)
	}
	idle := 0
	for _, is := range sim.Issues {
		if is.Code == "arc_turn_idle" {
			idle++
		}
	}
	if idle != 1 {
		t.Fatalf("expected one arc_turn_idle: %+v", sim.Issues)
	}
	code, out, _ = runCLI(t, "story", "simulate", dir)
	if code != ExitOK || !strings.Contains(out, "arc lin-growth (lin): 2/3 turns changed") || !strings.Contains(out, "(idle)") {
		t.Fatalf("simulate text = %s", out)
	}
	// check JSON carries counts.
	code, out, _ = runCLI(t, "story", "check", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"relations": 2`) || !strings.Contains(out, `"arcs": 1`) || !strings.Contains(out, `"states": 1`) {
		t.Fatalf("check payload = %s", out)
	}
}

func TestStoryPersonascanCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epPers")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "人设", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林","want":"查清家变真相","need":"学会信任别人","lie":"只能靠自己"},
	  {"op":"add_state","character":"lin","at":"sc1","goal":"查清真相","mask":"公事公办","tension":"嘴硬心软"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"林拒绝求助"},
	  {"op":"add_block","beat":"b1","id":"a1","kind":"action","text":"林冷冷地拒绝了求助。"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}
	oldAsk := storyPersonaAsk
	t.Cleanup(func() { storyPersonaAsk = oldAsk })
	var gotProvider, gotModel, gotPrompt string
	storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		gotProvider, gotModel, gotPrompt = provider, model, prompt
		return `{"findings":[{"block":"a1","issue":"out_of_character","quote":"冷冷地拒绝","reason":"他此刻嘴硬心软","confidence":0.9}]}`, nil
	}
	code, out, errOut := runCLI(t, "story", "personascan", dir, "--provider", "p1", "--model", "m1", "--json")
	if code != ExitError {
		t.Fatalf("personascan exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var payload struct {
		Ok       bool     `json:"ok"`
		Units    int      `json:"units"`
		Scenes   []string `json:"scenes"`
		Findings []struct {
			Scene      string  `json:"scene"`
			Character  string  `json:"character"`
			Block      string  `json:"block"`
			Issue      string  `json:"issue"`
			Confidence float64 `json:"confidence"`
		} `json:"findings"`
		Issues []struct {
			Code     string `json:"code"`
			Severity string `json:"severity"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Ok || payload.Units != 1 || len(payload.Findings) != 1 || len(payload.Issues) != 1 {
		t.Fatalf("personascan payload = %s (%v)", out, err)
	}
	f := payload.Findings[0]
	if f.Scene != "sc1" || f.Character != "lin" || f.Block != "a1" || f.Issue != "out_of_character" || f.Confidence != 0.9 {
		t.Fatalf("finding = %+v", f)
	}
	if payload.Issues[0].Code != "persona_drift" || payload.Issues[0].Severity != "warning" {
		t.Fatalf("issues = %+v", payload.Issues)
	}
	if gotProvider != "p1" || gotModel != "m1" || !strings.Contains(gotPrompt, "want: 查清家变真相") || !strings.Contains(gotPrompt, "tension: 嘴硬心软") || !strings.Contains(gotPrompt, "[a1] action") {
		t.Fatalf("ask args provider=%q model=%q prompt:\n%s", gotProvider, gotModel, gotPrompt)
	}
	if code, out, _ := runCLI(t, "story", "personascan", dir, "--min-confidence", "0.95", "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) || strings.Contains(out, `"block": "a1"`) {
		t.Fatalf("threshold personascan = %d %s", code, out)
	}
	storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return `{"findings":[]}`, nil
	}
	if code, out, _ := runCLI(t, "story", "personascan", dir, "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"units": 1`) {
		t.Fatalf("clean personascan = %d %s", code, out)
	}
	// The clean report is cached: the same content + parameters does not call the model.
	storyPersonaAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		return "", fmt.Errorf("model offline")
	}
	if code, out, _ := runCLI(t, "story", "personascan", dir, "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"cached": true`) {
		t.Fatalf("cached personascan = %d %s", code, out)
	}
	if code, out, _ := runCLI(t, "story", "personascan", dir, "--json", "--refresh"); code != ExitError || !strings.Contains(out, `"ok": false`) || !strings.Contains(out, "model offline") {
		t.Fatalf("ask error = %d %s", code, out)
	}
}

func TestStorySeriesCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	root := t.TempDir()
	code, out, errOut := runCLI(t, "story", "series", "create", root, "--name", "雨夜", "--json")
	if code != ExitOK || !strings.Contains(out, "vivat.cli-story-series-create@1") {
		t.Fatalf("series create exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// Two episodes: mo learns fact:letter in ep01 only; ep02 inherits it.
	for _, ep := range []string{"ep01", "ep02"} {
		dir := filepath.Join(root, ep)
		if code, _, errOut := runCLI(t, "story", "create", dir, "--name", ep); code != ExitOK {
			t.Fatalf("create %s: %s", ep, errOut)
		}
		ops := `[{"op":"add_character","id":"lin","name":"林"},{"op":"add_character","id":"mo","name":"莫"},` +
			`{"op":"add_fact","id":"fact:letter","text":"信在莫手里"},` +
			`{"op":"add_scene","id":"sc1","intExt":"INT","location":"茶楼","timeOfDay":"NIGHT","pov":"mo","characters":["lin","mo"],"goal":"g","conflict":"c","outcome":"o"},` +
			`{"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"信落在地上"}]`
		if ep == "ep01" {
			ops = strings.TrimSuffix(ops, "]") + `,{"op":"add_knowledge","character":"mo","fact":"fact:letter","at":"b1","via":"witnessed"}]`
		}
		if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops); code != ExitOK {
			t.Fatalf("apply %s exit=%d out=%s stderr=%s", ep, code, out, errOut)
		}
	}
	// Register both episodes.
	code, out, errOut = runCLI(t, "story", "series", "apply", root, "--expected-revision", "0", "--ops",
		`[{"op":"add_episode","id":"ep01","path":"ep01"},{"op":"add_episode","id":"ep02","path":"ep02"}]`, "--json")
	if code != ExitOK || !strings.Contains(out, `"revision": 1`) {
		t.Fatalf("series apply exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// A stale revision is a conflict.
	if code, _, _ := runCLI(t, "story", "series", "apply", root, "--expected-revision", "0", "--ops", `{"op":"set_meta","name":"x"}`); code != ExitError {
		t.Fatalf("stale series apply should fail")
	}
	code, out, errOut = runCLI(t, "story", "series", "show", root, "--json")
	if code != ExitOK || !strings.Contains(out, "ep02") || !strings.Contains(out, "雨夜") {
		t.Fatalf("series show exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// Series outline: one line per episode with counts and seconds; series
	// grep searches every episode and tags the episode.
	code, out, errOut = runCLI(t, "story", "series", "outline", root, "--json")
	if code != ExitOK || !strings.Contains(out, `"totalScenes"`) || !strings.Contains(out, `"ep02"`) {
		t.Fatalf("series outline exit=%d out=%s stderr=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "story", "series", "grep", root, "茶楼")
	if code != ExitOK || !strings.Contains(out, "ep01") || !strings.Contains(out, "scene.location") {
		t.Fatalf("series grep exit=%d out=%s stderr=%s", code, out, errOut)
	}
	// Series check: ep02 passes with the carry from ep01 (fact:letter is
	// established by ep01 even though ep02 declares no knowledge for it).
	code, out, errOut = runCLI(t, "story", "series", "check", root, "--json")
	if code != ExitOK {
		t.Fatalf("series check exit=%d out=%s stderr=%s", code, out, errOut)
	}
	var rep struct {
		Ok       bool `json:"ok"`
		Episodes []struct {
			ID string `json:"id"`
			OK bool   `json:"ok"`
		} `json:"episodes"`
		TotalSeconds float64 `json:"totalSeconds"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || !rep.Ok || len(rep.Episodes) != 2 || !rep.Episodes[1].OK {
		t.Fatalf("series check payload = %s (%v)", out, err)
	}
	// pov on ep02 shows the series context and the inherited knowledge.
	code, out, errOut = runCLI(t, "story", "pov", filepath.Join(root, "ep02"), "--scene", "sc1", "--character", "mo")
	if code != ExitOK || !strings.Contains(out, "series: 雨夜 · episode ep02 (carried from ep01)") || !strings.Contains(out, "learnedAt ep01") {
		t.Fatalf("ep02 pov exit=%d out=%s stderr=%s", code, out, errOut)
	}
}
