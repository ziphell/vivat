package story

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func personaTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("人设", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林", "want": "查清家变真相", "need": "学会信任别人", "lie": "只能靠自己", "truth": "有人值得托付", "wound": "被父亲抛弃过"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "mask": "公事公办", "tension": "嘴硬心软"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林拒绝求助"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林冷冷地拒绝了求助。"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "我一个人就够了。"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "莫盘算"},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫走进雨夜。"},
	)
}

func TestPersonaScanCore(t *testing.T) {
	doc := personaTestDoc(t)
	var gotPrompt string
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		if !strings.Contains(system, "character consistency editor") {
			t.Errorf("system prompt = %q", system)
		}
		gotPrompt = prompt
		return "```json\n{\"findings\":[" +
			`{"block":"a1","issue":"out_of_character","quote":"冷冷地拒绝","reason":"他此刻嘴硬心软","confidence":0.9},` +
			`{"block":"a1","issue":"out_of_character","quote":"dup","reason":"dup","confidence":0.9},` +
			`{"block":"l1","issue":"weird","quote":"我一个人就够了","reason":"与张力矛盾","confidence":0.8},` +
			`{"block":"l1","issue":"unmotivated_shift","quote":"low","reason":"low","confidence":0.3},` +
			`{"block":"zzz","issue":"out_of_character","quote":"x","reason":"unknown block","confidence":0.9}` +
			"]}\n```", nil
	}
	report, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Ask: ask})
	if err != nil {
		t.Fatalf("persona scan: %v", err)
	}
	// Only lin (core + state) has a unit; mo has no persona data and is skipped.
	if report.OK || report.Units != 1 || strings.Join(report.Scenes, ",") != "sc1" {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Findings) != 2 || len(report.Issues) != 2 {
		t.Fatalf("findings = %+v issues = %+v", report.Findings, report.Issues)
	}
	f1, f2 := report.Findings[0], report.Findings[1]
	if f1.Scene != "sc1" || f1.Character != "lin" || f1.Block != "a1" || f1.Issue != "out_of_character" || f1.Confidence != 0.9 || f1.Quote != "冷冷地拒绝" {
		t.Fatalf("finding 1 = %+v", f1)
	}
	if f2.Block != "l1" || f2.Issue != "out_of_character" || f2.Confidence != 0.8 {
		t.Fatalf("finding 2 = %+v", f2)
	}
	for _, issue := range report.Issues {
		if issue.Code != "persona_drift" || issue.Severity != "warning" || issue.Scene != "sc1" {
			t.Fatalf("issue = %+v", issue)
		}
	}
	if errs, warns := report.IssueCounts(); errs != 0 || warns != 2 {
		t.Fatalf("issue counts = %d/%d", errs, warns)
	}
	for _, want := range []string{
		"Character: lin (林)",
		"- want: 查清家变真相",
		"- need: 学会信任别人",
		"- lie: 只能靠自己",
		"- truth: 有人值得托付",
		"- wound: 被父亲抛弃过",
		"- goal: 查清真相",
		"- mask: 公事公办",
		"- tension: 嘴硬心软",
		"[a1] action: 林冷冷地拒绝了求助。",
		"[l1] dialogue (speaker lin): 我一个人就够了。",
		"PRESENT: lin, mo",
	} {
		if !strings.Contains(gotPrompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, gotPrompt)
		}
	}
	// Threshold drops everything below 0.95.
	high, err := PersonaScan(context.Background(), doc, PersonaScanOptions{MinConfidence: 0.95, Ask: ask})
	if err != nil || !high.OK || len(high.Findings) != 0 {
		t.Fatalf("threshold report = %+v err=%v", high, err)
	}
}

func TestPersonaScanSkipsWithoutPersona(t *testing.T) {
	doc := New("无", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "x"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林坐着。"},
	)
	calls := 0
	report, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Ask: func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[]}`, nil
	}})
	if err != nil || !report.OK || calls != 0 || report.Units != 0 || len(report.Findings) != 0 {
		t.Fatalf("no-persona scan: calls=%d report=%+v err=%v", calls, report, err)
	}
}

func TestPersonaScanFiltersAndErrors(t *testing.T) {
	doc := personaTestDoc(t)
	// Scene filter by scene id and beat id.
	var calls int
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[{"block":"a1","issue":"contradiction","reason":"x","confidence":0.9}]}`, nil
	}
	report, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Scene: "sc1", Ask: ask})
	if err != nil || calls != 1 || len(report.Findings) != 1 || report.Findings[0].Block != "a1" {
		t.Fatalf("scene filter: calls=%d report=%+v err=%v", calls, report, err)
	}
	calls = 0
	byBeat, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Scene: "b1", Ask: ask})
	if err != nil || calls != 1 || len(byBeat.Findings) != 1 {
		t.Fatalf("beat filter: calls=%d report=%+v err=%v", calls, byBeat, err)
	}
	// mo-only scene has no persona unit.
	none, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Scene: "sc2", Ask: ask})
	if err != nil || none.Units != 0 || !none.OK {
		t.Fatalf("sc2 = %+v err=%v", none, err)
	}
	if _, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Scene: "sc404", Ask: ask}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene error = %v", err)
	}
	// Omitted confidence counts as 1.
	omitted, err := PersonaScan(context.Background(), doc, PersonaScanOptions{MinConfidence: 0.95, Ask: func(ctx context.Context, system, prompt string) (string, error) {
		return `{"findings":[{"block":"a1","reason":"no confidence"}]}`, nil
	}})
	if err != nil || len(omitted.Findings) != 1 || omitted.Findings[0].Confidence != 1 || omitted.Findings[0].Issue != "out_of_character" {
		t.Fatalf("omitted confidence = %+v err=%v", omitted, err)
	}
	// Ask error propagates with the unit context.
	wantErr := errors.New("model offline")
	if _, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Ask: func(ctx context.Context, system, prompt string) (string, error) { return "", wantErr }}); err == nil || !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "persona scan sc1/lin") {
		t.Fatalf("ask error = %v", err)
	}
}

func TestParsePersonaFindings(t *testing.T) {
	for _, in := range []string{
		`{"findings":[{"block":"a1","issue":"contradiction","confidence":0.9}]}`,
		`[{"block":"a1","issue":"contradiction"}]`,
		"Here:\n{\"findings\":[{\"block\":\"a1\"}]}\nthanks",
		"```json\n{\"findings\":[{\"block\":\"a1\"}]}\n```",
	} {
		got, err := ParsePersonaFindings(in)
		if err != nil || len(got) != 1 {
			t.Fatalf("parse %q = %+v err=%v", in, got, err)
		}
	}
	if got, err := ParsePersonaFindings(`{"findings":[]}`); err != nil || len(got) != 0 {
		t.Fatalf("empty = %+v err=%v", got, err)
	}
	if _, err := ParsePersonaFindings("no json"); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestPersonaScanCache(t *testing.T) {
	doc := personaTestDoc(t)
	dir := t.TempDir()
	calls := 0
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[{"block":"a1","issue":"out_of_character","quote":"冷冷地拒绝","reason":"嘴硬心软","confidence":0.9}]}`, nil
	}
	opts := PersonaScanOptions{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0}
	r1, err := PersonaScan(context.Background(), doc, opts)
	if err != nil || r1.Cached || r1.CacheKey == "" || len(r1.Findings) != 1 {
		t.Fatalf("first scan = %+v err=%v", r1, err)
	}
	first := calls
	r2, err := PersonaScan(context.Background(), doc, opts)
	if err != nil || !r2.Cached || r2.CacheKey != r1.CacheKey || len(r2.Findings) != 1 || calls != first {
		t.Fatalf("cached scan = %+v err=%v", r2, err)
	}
	opts.Refresh = true
	r3, err := PersonaScan(context.Background(), doc, opts)
	if err != nil || r3.Cached || calls <= first {
		t.Fatalf("refresh scan = %+v err=%v", r3, err)
	}
	opts.Refresh = false
	opts.Temperature = 0.4
	r4, err := PersonaScan(context.Background(), doc, opts)
	if err != nil || r4.Cached || r4.CacheKey == r1.CacheKey {
		t.Fatalf("temperature variant = %+v err=%v", r4, err)
	}
}
