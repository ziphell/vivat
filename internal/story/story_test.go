package story

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustApply(t *testing.T, doc *Document, ops ...Op) *Document {
	t.Helper()
	next, _, err := Apply(doc, ops)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return next
}

func issueCodes(report *CheckReport) map[string]int {
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
	}
	return codes
}

func sampleDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("测试剧", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_scene", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "role": "setup", "summary": "林发现有人盯梢", "device": "foreshadow", "payoff": "b2"},
		Op{"op": "add_beat", "scene": "sc1", "role": "reveal", "summary": "纸条揭示盯梢者"},
		Op{"op": "add_block", "beat": "b1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		Op{"op": "add_block", "beat": "b1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 1.5, "text": "门缝滑进纸条"},
	)
}

func TestApplyLifecycle(t *testing.T) {
	doc := New("测试剧", FormScript)
	next, notes, err := Apply(doc, []Op{
		{"op": "add_scene", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		{"op": "add_beat", "scene": "sc1", "role": "setup", "summary": "林发现有人盯梢", "device": "foreshadow", "payoff": "b2"},
		{"op": "add_beat", "scene": "sc1", "role": "reveal", "summary": "纸条揭示盯梢者"},
		{"op": "add_block", "beat": "b1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		{"op": "add_block", "beat": "b1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 1.5, "text": "门缝滑进纸条"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if doc.Revision != 0 || len(doc.Scenes) != 0 {
		t.Fatalf("input document was mutated: rev=%d scenes=%d", doc.Revision, len(doc.Scenes))
	}
	if next.Revision != 1 || len(notes) != 5 {
		t.Fatalf("revision=%d notes=%d (%v)", next.Revision, len(notes), notes)
	}
	counts := next.Counts()
	if counts != (Counts{Scenes: 1, Beats: 2, Blocks: 2, Shots: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	sc := &next.Scenes[0]
	if sc.ID != "sc1" || sc.Beats[0].ID != "b1" || sc.Beats[1].ID != "b2" {
		t.Fatalf("auto ids: %+v %+v", sc.ID, sc.Beats)
	}
	if sc.Beats[0].Blocks[0].ID != "l1" || sc.Beats[0].Blocks[1].ID != "s1" {
		t.Fatalf("block auto ids: %+v", sc.Beats[0].Blocks)
	}
	created := CreatedIDsBetween(doc, next)
	if strings.Join(created.Scenes, ",") != "sc1" || strings.Join(created.Beats, ",") != "b1,b2" || strings.Join(created.Blocks, ",") != "l1,s1" {
		t.Fatalf("created ids = %+v", created)
	}
	// A second batch bumps the revision and edits in place.
	next2 := mustApply(t, next,
		Op{"op": "update_block", "block": "l1", "text": "外面是谁？"},
		Op{"op": "update_scene", "scene": "sc1", "pov": ""},
	)
	if next2.Revision != 2 || next2.Scenes[0].POV != "" || next2.Scenes[0].Beats[0].Blocks[0].Text != "外面是谁？" {
		t.Fatalf("second batch: %+v", next2.Scenes[0])
	}
	if next.Scenes[0].Beats[0].Blocks[0].Text != "谁？" {
		t.Fatalf("first revision mutated by second batch")
	}
}

func TestCheckCleanSample(t *testing.T) {
	doc := sampleDoc(t)
	report := Check(doc, "sample")
	if !report.OK {
		t.Fatalf("unexpected errors: %+v", report.Issues)
	}
	if len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("unexpected issues: %+v", report.Issues)
	}
	if report.Revision != 1 || report.Scenes != 1 || report.Beats != 2 || report.Blocks != 2 || report.Shots != 1 {
		t.Fatalf("report counts = %+v", report)
	}
}

func TestCheckPlotRules(t *testing.T) {
	t.Run("speaker and pov not present", func(t *testing.T) {
		doc := New("t", FormScript)
		doc = mustApply(t, doc,
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"lin"}},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn"},
			Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "mo", "text": "来了。"},
		)
		report := Check(doc, "x")
		codes := issueCodes(report)
		if report.OK || codes["pov_not_present"] != 1 || codes["speaker_not_present"] != 1 {
			t.Fatalf("issues = %+v", report.Issues)
		}
	})

	t.Run("foreshadow payoff", func(t *testing.T) {
		doc := New("t", FormScript)
		doc = mustApply(t, doc,
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "device": "foreshadow"},
		)
		codes := issueCodes(Check(doc, "x"))
		if codes["foreshadow_unpaid"] != 1 {
			t.Fatalf("expected foreshadow_unpaid warning, got %+v", codes)
		}
		if report := Check(doc, "x"); !report.OK {
			t.Fatalf("unpaid foreshadow must be a warning only: %+v", report.Issues)
		}

		missing := mustApply(t, doc, Op{"op": "update_beat", "beat": "b1", "payoff": "b404"})
		report := Check(missing, "x")
		if report.OK || issueCodes(report)["payoff_missing"] != 1 {
			t.Fatalf("expected payoff_missing error, got %+v", report.Issues)
		}

		doc2 := New("t", FormScript)
		doc2 = mustApply(t, doc2,
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "埋下线索", "device": "foreshadow", "payoff": "b2"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "payoff", "summary": "回收线索", "after": "b1"},
		)
		if report := Check(doc2, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
			t.Fatalf("valid payoff flagged: %+v", report.Issues)
		}
		// Payoff placed before the setup beat.
		doc3 := New("t", FormScript)
		doc3 = mustApply(t, doc3,
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "payoff"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "device": "foreshadow", "payoff": "b2"},
		)
		report3 := Check(doc3, "x")
		if report3.OK || issueCodes(report3)["payoff_before_setup"] != 1 {
			t.Fatalf("expected payoff_before_setup error, got %+v", report3.Issues)
		}
	})

	t.Run("scene function and roles", func(t *testing.T) {
		doc := New("t", FormScript)
		doc = mustApply(t, doc,
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "铺垫"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "banter"},
		)
		codes := issueCodes(Check(doc, "x"))
		if codes["scene_no_turn"] != 1 || codes["beat_unknown_role"] != 1 {
			t.Fatalf("expected scene_no_turn + beat_unknown_role, got %+v", codes)
		}
	})

	t.Run("heading severity by form", func(t *testing.T) {
		doc := New("t", FormScript)
		doc = mustApply(t, doc,
			Op{"op": "add_scene", "id": "sc1", "pov": ""},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "x"},
		)
		report := Check(doc, "x")
		if report.OK || issueCodes(report)["heading_missing"] == 0 {
			t.Fatalf("script form: missing heading must be an error: %+v", report.Issues)
		}
		novel := New("t", FormNovel)
		novel = mustApply(t, novel,
			Op{"op": "add_scene", "id": "sc1"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn"},
			Op{"op": "add_block", "beat": "b1", "kind": "prose", "text": "雨下了一夜。"},
		)
		reportNovel := Check(novel, "x")
		if !reportNovel.OK || issueCodes(reportNovel)["heading_missing"] != 1 {
			t.Fatalf("novel form: missing heading must be a warning: %+v", reportNovel.Issues)
		}
	})

	t.Run("storyboard coverage and duration", func(t *testing.T) {
		doc := New("t", FormStoryboard)
		doc = mustApply(t, doc,
			Op{"op": "add_scene", "id": "sc1", "intExt": "EXT", "location": "码头", "timeOfDay": "DAWN"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "船靠岸", "blocks": nil},
			Op{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "text": "远景"},
		)
		codes := issueCodes(Check(doc, "x"))
		if codes["shot_duration_missing"] != 1 {
			t.Fatalf("expected shot_duration_missing, got %+v", codes)
		}
		doc2 := New("t", FormStoryboard)
		doc2 = mustApply(t, doc2,
			Op{"op": "add_scene", "id": "sc1", "intExt": "EXT", "location": "码头", "timeOfDay": "DAWN"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "船靠岸"},
		)
		if issueCodes(Check(doc2, "x"))["shot_coverage"] != 1 {
			t.Fatalf("expected shot_coverage warning: %+v", Check(doc2, "x").Issues)
		}
	})
}

func TestOpsRejectInvalid(t *testing.T) {
	doc := New("t", FormScript)
	if _, _, err := Apply(doc, []Op{{"op": "add_block", "beat": "b1", "kind": "dialogue", "character": "lin", "text": "x"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected beat not found, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "nope"}}); err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Fatalf("expected unknown op, got %v", err)
	}
	// Auto scene is created, then a dialogue without character fails Validate.
	_, _, err := Apply(doc, []Op{
		{"op": "add_scene", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
		{"op": "add_beat", "scene": "sc1", "role": "turn"},
		{"op": "add_block", "beat": "b1", "kind": "dialogue", "text": "无角色"},
	})
	if err == nil || !strings.Contains(err.Error(), "dialogue requires character") {
		t.Fatalf("expected dialogue requires character, got %v", err)
	}
	// Shot fields on a non-shot block.
	_, _, err = Apply(doc, []Op{
		{"op": "add_scene", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
		{"op": "add_beat", "scene": "sc1", "role": "turn"},
		{"op": "add_block", "beat": "b1", "kind": "action", "text": "走", "framing": "特写"},
	})
	if err == nil || !strings.Contains(err.Error(), "only to kind=shot") {
		t.Fatalf("expected shot-only error, got %v", err)
	}
	// Duplicate explicit id in the same batch.
	_, _, err = Apply(doc, []Op{
		{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "a", "timeOfDay": "DAY"},
		{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "b", "timeOfDay": "NIGHT"},
	})
	if err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("expected duplicate id error, got %v", err)
	}
	// Removing a beat that another beat pays off is refused.
	withPayoff := mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "a", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "device": "foreshadow", "payoff": "b2"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "payoff"},
	)
	if _, _, err := Apply(withPayoff, []Op{{"op": "remove_beat", "beat": "b2"}}); err == nil || !strings.Contains(err.Error(), "referenced as payoff") {
		t.Fatalf("expected payoff reference error, got %v", err)
	}
	// Remove the payoff reference first, then the beat.
	fixed := mustApply(t, withPayoff, Op{"op": "update_beat", "beat": "b1", "payoff": ""})
	fixed = mustApply(t, fixed, Op{"op": "remove_beat", "beat": "b2"})
	if len(fixed.Scenes[0].Beats) != 1 || fixed.Scenes[0].Beats[0].ID != "b1" {
		t.Fatalf("beats after remove = %+v", fixed.Scenes[0].Beats)
	}
}

func TestExportViews(t *testing.T) {
	doc := sampleDoc(t)
	fountain, err := Export(doc, FormScript)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Title: 测试剧", "INT. 茶楼 - NIGHT", "LIN", "谁？"} {
		if !strings.Contains(fountain, want) {
			t.Errorf("fountain missing %q:\n%s", want, fountain)
		}
	}
	if strings.Contains(fountain, "门缝滑进纸条") {
		t.Errorf("shot block leaked into the script export:\n%s", fountain)
	}
	novel, err := Export(doc, FormNovel)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# 测试剧", "## 茶楼 · NIGHT", "lin：“谁？”"} {
		if !strings.Contains(novel, want) {
			t.Errorf("novel missing %q:\n%s", want, novel)
		}
	}
	if strings.Contains(novel, "特写") {
		t.Errorf("shot block leaked into the novel export:\n%s", novel)
	}
	board, err := Export(doc, FormStoryboard)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## sc1 · INT. 茶楼 - NIGHT", "POV: lin", "### b1 · setup", "**s1** · 特写 / 缓推 / 1.5s", "林发现有人盯梢", "对白 **lin**：谁？"} {
		if !strings.Contains(board, want) {
			t.Errorf("storyboard missing %q:\n%s", want, board)
		}
	}
	if _, err := Export(doc, "comic"); err == nil {
		t.Fatal("expected unknown form error")
	}
	// Empty form uses the primary form.
	if got, _ := Export(doc, ""); got != fountain {
		t.Fatal("empty form should default to script")
	}
}

func TestSaveLoadAndResolve(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ep01")
	file, err := ResolveCreatePath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(file) != DefaultSourceFile {
		t.Fatalf("create path = %s", file)
	}
	doc := sampleDoc(t)
	if err := SaveFile(file, doc); err != nil {
		t.Fatal(err)
	}
	resolved, resolvedDir, err := ResolveSource(dir)
	if err != nil || resolved != file || resolvedDir != dir {
		t.Fatalf("resolve dir = %s %s %v", resolved, resolvedDir, err)
	}
	if resolved2, _, err := ResolveSource(file); err != nil || resolved2 != file {
		t.Fatalf("resolve file = %s %v", resolved2, err)
	}
	loaded, err := LoadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != doc.Revision || loaded.Name != doc.Name || loaded.Form != doc.Form || loaded.Counts() != doc.Counts() {
		t.Fatalf("round trip mismatch: %+v vs %+v", loaded, doc)
	}
	raw, err := os.ReadFile(file)
	if err != nil || !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("saved file should end with newline")
	}
}

// dropCode returns the issues without the given codes — for baselines written
// before a new advisory check existed (e.g. scene_spine_missing).
func dropCode(issues []CheckIssue, codes ...string) []CheckIssue {
	skip := map[string]bool{}
	for _, c := range codes {
		skip[c] = true
	}
	out := make([]CheckIssue, 0, len(issues))
	for _, is := range issues {
		if !skip[is.Code] {
			out = append(out, is)
		}
	}
	return out
}
