package story

import (
	"context"
	"strings"
	"testing"
)

func plausibilityDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("别关机", FormScript)
	return mustApply(t, doc,
		Op{"op": "set_meta", "expression": "删除一个东西，和失去一个人不是一回事。"},
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_fact", "id": "fact:phone", "text": "老人机是 2005 年款"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "老楼", "timeOfDay": "NIGHT", "storyTime": "2005 年冬", "pov": "lin", "characters": []any{"lin"},
			"goal": "留住录音", "conflict": "手机坏了", "outcome": "录音还在"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "老人机响起"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "她把语音存进 SIM 卡。"},
		Op{"op": "add_block", "beat": "b1", "id": "a2", "kind": "dialogue", "character": "lin", "text": "这手机还能撑十年。"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "街口", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": ""},
	)
}

func TestPlausibilityScanCore(t *testing.T) {
	doc := plausibilityDoc(t)
	var gotPrompt, gotSystem string
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		gotSystem, gotPrompt = system, prompt
		if !strings.Contains(system, "continuity and plausibility editor") {
			t.Errorf("system prompt = %q", system)
		}
		return "```json\n{\"findings\":[" +
			`{"block":"a1","issue":"physics","quote":"语音存进 SIM 卡","reason":"SIM 卡不能存储录音","confidence":0.9},` +
			`{"block":"a2","issue":"Anachronism","quote":"撑十年","reason":"2005 年的老人机撑不到 2015","confidence":0.8},` +
			`{"block":"a2","issue":"logic","quote":"x","reason":"low","confidence":0.3},` +
			`{"block":"zzz","issue":"physics","quote":"x","reason":"unknown block","confidence":0.9}` +
			"]}\n```", nil
	}
	report, err := PlausibilityScan(context.Background(), doc, PlausibilityScanOptions{Ask: ask})
	if err != nil {
		t.Fatalf("plausibility scan: %v", err)
	}
	// sc2 has no written blocks → only sc1 is scanned.
	if report.OK || report.Units != 1 || strings.Join(report.Scenes, ",") != "sc1" {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Findings) != 2 || len(report.Issues) != 2 {
		t.Fatalf("findings = %+v issues = %+v", report.Findings, report.Issues)
	}
	f1, f2 := report.Findings[0], report.Findings[1]
	if f1.Scene != "sc1" || f1.Block != "a1" || f1.Issue != "physics" || f1.Quote != "语音存进 SIM 卡" || f1.Confidence != 0.9 {
		t.Fatalf("finding 1 = %+v", f1)
	}
	if f2.Block != "a2" || f2.Issue != "anachronism" || f2.Confidence != 0.8 {
		t.Fatalf("finding 2 = %+v", f2)
	}
	for _, issue := range report.Issues {
		if issue.Code != "plausibility_llm" || issue.Severity != "warning" {
			t.Fatalf("issue = %+v", issue)
		}
	}
	// The prompt carries the setting evidence (expression, headings, facts, scene card, blocks).
	for _, want := range []string{
		"Story: 别关机",
		"Premise (expression): 删除一个东西，和失去一个人不是一回事。",
		"sc1: INT · 老楼 · NIGHT · storyTime: 2005 年冬",
		"sc2: EXT · 街口 · DAY",
		"fact:phone: 老人机是 2005 年款",
		"goal: 留住录音",
		"CAST: lin (林)",
		"[a1] action: 她把语音存进 SIM 卡。",
		"[a2] dialogue (speaker lin): 这手机还能撑十年。",
	} {
		if !strings.Contains(gotPrompt, want) {
			t.Errorf("plausibility prompt missing %q:\n%s", want, gotPrompt)
		}
	}
	if !strings.Contains(gotSystem, "anachronism") || !strings.Contains(gotSystem, "logic") || !strings.Contains(gotSystem, "speculative") {
		t.Errorf("system prompt missing scope/guard: %s", gotSystem)
	}

	// min-confidence filters findings; an unknown issue falls back to plausibility.
	report2, err := PlausibilityScan(context.Background(), doc, PlausibilityScanOptions{
		MinConfidence: 0.85,
		Ask: func(ctx context.Context, system, prompt string) (string, error) {
			return `[{"block":"a1","issue":"weird","quote":"q","reason":"r","confidence":0.9},{"block":"a2","issue":"logic","quote":"q","reason":"r","confidence":0.8}]`, nil
		},
	})
	if err != nil {
		t.Fatalf("threshold scan: %v", err)
	}
	if len(report2.Findings) != 1 || report2.Findings[0].Block != "a1" || report2.Findings[0].Issue != "plausibility" {
		t.Fatalf("threshold findings = %+v", report2.Findings)
	}
}

func TestPlausibilityUnitsFilterAndCache(t *testing.T) {
	doc := plausibilityDoc(t)
	units, scenes, err := plausUnits(doc, "b1")
	if err != nil || len(units) != 1 || len(scenes) != 1 || units[0].Scene != "sc1" {
		t.Fatalf("beat filter units=%d scenes=%v err=%v", len(units), scenes, err)
	}
	if _, _, err := plausUnits(doc, "sc404"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene err = %v", err)
	}
	// Cache: same prompt/params returns the stored report without calling Ask.
	calls := 0
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[{"block":"a1","issue":"physics","quote":"q","reason":"r","confidence":0.9}]}`, nil
	}
	dir := t.TempDir()
	r1, err := PlausibilityScan(context.Background(), doc, PlausibilityScanOptions{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0})
	if err != nil || r1.Cached || calls != 1 {
		t.Fatalf("first scan: %+v err=%v calls=%d", r1, err, calls)
	}
	r2, err := PlausibilityScan(context.Background(), doc, PlausibilityScanOptions{CacheDir: dir, Provider: "p", Model: "m", Temperature: 0})
	if err != nil || !r2.Cached || r2.CacheKey != r1.CacheKey || calls != 1 {
		t.Fatalf("cached scan: %+v err=%v calls=%d", r2, err, calls)
	}
}
