package story

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func leakscanDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("密信", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		Op{"op": "add_fact", "id": "fact:letter", "text": "那封信在莫手里"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林倚窗，想着那封信。"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "莫盘算"},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫走进雨夜。"},
		Op{"op": "add_block", "beat": "b2", "id": "l2", "kind": "dialogue", "character": "mo", "text": "该走了。"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "长街", "timeOfDay": "DAWN"},
		Op{"op": "add_beat", "scene": "sc3", "id": "b3", "role": "turn", "summary": "天亮"},
		Op{"op": "add_block", "beat": "b3", "id": "a3", "kind": "action", "text": "雨停了。"},
	)
}

func TestLeakScanCore(t *testing.T) {
	doc := leakscanDoc(t)
	prompts := map[string]string{}
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		if !strings.Contains(system, "continuity editor") {
			t.Errorf("system prompt = %q", system)
		}
		switch {
		case strings.Contains(prompt, "Viewpoint character: lin (林)"):
			prompts["lin"] = prompt
			return "```json\n{\"findings\":[" +
				`{"block":"a1","fact":"fact:letter","quote":"想着那封信","reason":"林还没有收到信","confidence":0.9},` +
				`{"block":"l1","fact":"fact:betray","quote":"","reason":"known fact","confidence":0.9},` +
				`{"block":"zzz","fact":"fact:letter","quote":"x","reason":"unknown block","confidence":0.9}` +
				"]}\n```", nil
		case strings.Contains(prompt, "Viewpoint character: mo (莫)"):
			prompts["mo"] = prompt
			return `{"findings":[` +
				`{"block":"a2","fact":"fact:betray","quote":"莫走进雨夜","reason":"暗示他知道叛变","confidence":0.8},` +
				`{"block":"l2","fact":"fact:letter","quote":"该走了","reason":"low","confidence":0.3}]}`, nil
		}
		t.Fatalf("unexpected prompt:\n%s", prompt)
		return "", nil
	}
	report, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: ask})
	if err != nil {
		t.Fatalf("leak scan: %v", err)
	}
	// sc3 has no POV -> no narration unit; units = sc1/lin + sc2/mo.
	if report.OK || report.Units != 2 || strings.Join(report.Scenes, ",") != "sc1,sc2" {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Findings) != 2 || len(report.Issues) != 2 {
		t.Fatalf("findings = %+v issues = %+v", report.Findings, report.Issues)
	}
	f1, f2 := report.Findings[0], report.Findings[1]
	if f1.Scene != "sc1" || f1.Character != "lin" || f1.Block != "a1" || f1.Fact != "fact:letter" || f1.Quote != "想着那封信" || f1.Confidence != 0.9 {
		t.Fatalf("finding 1 = %+v", f1)
	}
	if f2.Scene != "sc2" || f2.Character != "mo" || f2.Block != "a2" || f2.Fact != "fact:betray" || f2.Confidence != 0.8 {
		t.Fatalf("finding 2 = %+v", f2)
	}
	for _, issue := range report.Issues {
		if issue.Code != "knowledge_leak_llm" || issue.Severity != "warning" {
			t.Fatalf("issue = %+v", issue)
		}
	}
	if errs, warns := report.IssueCounts(); errs != 0 || warns != 2 {
		t.Fatalf("issue counts = %d/%d", errs, warns)
	}

	// Prompts carry the right known/secret split and the blocks.
	linP := prompts["lin"]
	if !strings.Contains(linP, "KNOWN FACTS") || !strings.Contains(linP, "- fact:betray: 莫家已叛变") || !strings.Contains(linP, "- fact:rain: 今夜大雨") {
		t.Fatalf("lin prompt known section:\n%s", linP)
	}
	if !strings.Contains(linP, "SECRET FACTS") || !strings.Contains(linP, "- fact:letter: 那封信在莫手里") {
		t.Fatalf("lin prompt secret section:\n%s", linP)
	}
	linSecret := linP[strings.Index(linP, "SECRET FACTS"):strings.Index(linP, "BLOCKS:")]
	if strings.Contains(linSecret, "fact:betray") {
		t.Fatalf("lin knows fact:betray; it must not be listed as secret:\n%s", linSecret)
	}
	if !strings.Contains(linP, "[a1] action: 林倚窗，想着那封信。") || !strings.Contains(linP, "[l1] dialogue (speaker lin): 谁？") {
		t.Fatalf("lin prompt blocks:\n%s", linP)
	}
	moP := prompts["mo"]
	moSecret := moP[strings.Index(moP, "SECRET FACTS"):strings.Index(moP, "BLOCKS:")]
	if !strings.Contains(moSecret, "fact:betray") || !strings.Contains(moSecret, "fact:letter") {
		t.Fatalf("mo secrets:\n%s", moSecret)
	}
	moKnown := moP[strings.Index(moP, "KNOWN FACTS"):strings.Index(moP, "SECRET FACTS")]
	if !strings.Contains(moKnown, "fact:rain") || strings.Contains(moKnown, "fact:betray") {
		t.Fatalf("mo known:\n%s", moKnown)
	}
}

func TestLeakScanFiltersAndThreshold(t *testing.T) {
	doc := leakscanDoc(t)
	// Scene filter by scene id and by beat id.
	var calls int
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[{"block":"a2","fact":"fact:betray","quote":"莫走进雨夜","reason":"x","confidence":0.8}]}`, nil
	}
	report, err := LeakScan(context.Background(), doc, LeakScanOptions{Scene: "sc2", Ask: ask})
	if err != nil || calls != 1 || !strings.HasPrefix(report.Scenes[0], "sc2") || len(report.Findings) != 1 {
		t.Fatalf("scene filter: calls=%d report=%+v err=%v", calls, report, err)
	}
	calls = 0
	byBeat, err := LeakScan(context.Background(), doc, LeakScanOptions{Scene: "b1", Ask: func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		if !strings.Contains(prompt, "Viewpoint character: lin") {
			t.Errorf("beat filter scanned wrong scene:\n%s", prompt)
		}
		return `{"findings":[]}`, nil
	}})
	if err != nil || calls != 1 || !byBeat.OK || byBeat.Scenes[0] != "sc1" {
		t.Fatalf("beat filter: calls=%d report=%+v err=%v", calls, byBeat, err)
	}
	if _, err := LeakScan(context.Background(), doc, LeakScanOptions{Scene: "sc404", Ask: ask}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene error = %v", err)
	}
	// Threshold: confidence 0.8 dropped at 0.95; omitted confidence counts as 1.
	high, err := LeakScan(context.Background(), doc, LeakScanOptions{MinConfidence: 0.95, Ask: ask})
	if err != nil || !high.OK || len(high.Findings) != 0 {
		t.Fatalf("threshold report = %+v err=%v", high, err)
	}
	omitted, err := LeakScan(context.Background(), doc, LeakScanOptions{MinConfidence: 0.95, Ask: func(ctx context.Context, system, prompt string) (string, error) {
		return `{"findings":[{"block":"a2","fact":"fact:betray","reason":"no confidence given"}]}`, nil
	}})
	if err != nil || len(omitted.Findings) != 1 || omitted.Findings[0].Confidence != 1 {
		t.Fatalf("omitted confidence = %+v err=%v", omitted, err)
	}
	// Ask error propagates with the unit context.
	wantErr := errors.New("model offline")
	if _, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: func(ctx context.Context, system, prompt string) (string, error) { return "", wantErr }}); err == nil || !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "leak scan sc1/lin") {
		t.Fatalf("ask error = %v", err)
	}
}

func TestParseLeakFindings(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
	}{
		{"object", `{"findings":[{"block":"a1","fact":"f1","confidence":0.9}]}`, 1},
		{"empty object", `{"findings":[]}`, 0},
		{"bare array", `[{"block":"a1","fact":"f1"}]`, 1},
		{"prose around", "Here you go:\n{\"findings\":[{\"block\":\"a1\",\"fact\":\"f1\"}]}\nthanks", 1},
		{"fenced", "```json\n{\"findings\":[{\"block\":\"a1\",\"fact\":\"f1\"}]}\n```", 1},
	}
	for _, tc := range cases {
		got, err := ParseLeakFindings(tc.in)
		if err != nil || len(got) != tc.want {
			t.Fatalf("%s: got %d (%+v) err=%v", tc.name, len(got), got, err)
		}
	}
	if _, err := ParseLeakFindings("no json here"); err == nil {
		t.Fatal("expected parse error for non-JSON answer")
	}
	if _, err := ParseLeakFindings(`{"findings":`); err == nil {
		t.Fatal("expected parse error for malformed JSON")
	}
}

func TestLeakScanSkipsWhenNoSecrets(t *testing.T) {
	doc := New("公开", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "x"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "雨下个不停。"},
	)
	calls := 0
	report, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[]}`, nil
	}})
	if err != nil || !report.OK || calls != 0 || report.Units != 0 {
		t.Fatalf("no-secrets scan: calls=%d report=%+v err=%v", calls, report, err)
	}
}

// The report cache (CacheDir) fingerprints the exact prompts + parameters: the
// same content answers from disk without calling the model again, Refresh
// recomputes, a changed parameter or an edited document is a new key, and a
// corrupt entry is simply recomputed.
func TestLeakScanCacheAndKey(t *testing.T) {
	doc := leakscanDoc(t)
	dir := t.TempDir()
	calls := 0
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		calls++
		return `{"findings":[{"block":"a1","fact":"fact:letter","quote":"想着那封信","reason":"林还没有收到信","confidence":0.9}]}`, nil
	}
	base := LeakScanOptions{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0}
	r1, err := LeakScan(context.Background(), doc, base)
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 || r1.Cached || r1.CacheKey == "" || len(r1.Findings) != 1 || r1.OK {
		t.Fatalf("first scan = %+v calls=%d", r1, calls)
	}
	firstCalls := calls
	r2, err := LeakScan(context.Background(), doc, base)
	if err != nil || !r2.Cached || r2.CacheKey != r1.CacheKey || len(r2.Findings) != 1 || r2.OK || calls != firstCalls {
		t.Fatalf("cached scan = %+v err=%v calls=%d", r2, err, calls)
	}
	// A cache hit does not need Ask at all (e.g. a gate re-checking an old build).
	if hit, err := LeakScan(context.Background(), doc, LeakScanOptions{CacheDir: dir, Provider: "p", Model: "m", Temperature: 0}); err != nil || !hit.Cached {
		t.Fatalf("cache hit without Ask = %+v err=%v", hit, err)
	}
	// Refresh recomputes and overwrites.
	r3, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0, Refresh: true})
	if err != nil || r3.Cached || calls <= firstCalls {
		t.Fatalf("refresh scan = %+v err=%v calls=%d", r3, err, calls)
	}
	// Different model / temperature / min confidence → different key, fresh call.
	for _, opts := range []LeakScanOptions{
		{Ask: ask, CacheDir: dir, Provider: "p", Model: "m2", Temperature: 0},
		{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0.5},
		{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0, MinConfidence: 0.5},
	} {
		r, err := LeakScan(context.Background(), doc, opts)
		if err != nil || r.Cached || r.CacheKey == r1.CacheKey {
			t.Fatalf("variant %+v = %+v err=%v", opts, r, err)
		}
	}
	// Scene filter is part of the key.
	sc1, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: ask, CacheDir: dir, Provider: "p", Model: "m", Temperature: 0, Scene: "sc1"})
	if err != nil || sc1.Cached || sc1.CacheKey == r1.CacheKey || len(sc1.Scenes) != 1 {
		t.Fatalf("scene scan = %+v err=%v", sc1, err)
	}
	// Editing the document changes the unit prompts → new key, fresh call.
	edited := mustApply(t, doc, Op{"op": "update_block", "block": "a1", "text": "林倚窗，想着那封信，起身去找莫。"})
	before := calls
	r4, err := LeakScan(context.Background(), edited, base)
	if err != nil || r4.Cached || r4.CacheKey == r1.CacheKey || calls == before {
		t.Fatalf("edited scan = %+v err=%v", r4, err)
	}
	// A corrupt cache file is ignored and recomputed.
	entries, _ := os.ReadDir(dir)
	corrupted := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "leakscan-") {
			_ = os.WriteFile(filepath.Join(dir, e.Name()), []byte("{not json"), 0o600)
			corrupted++
		}
	}
	if corrupted == 0 {
		t.Fatal("no cache files written")
	}
	before = calls
	r5, err := LeakScan(context.Background(), doc, base)
	if err != nil || r5.Cached || calls == before {
		t.Fatalf("corrupt cache scan = %+v err=%v", r5, err)
	}
}
