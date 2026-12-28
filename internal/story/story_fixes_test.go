package story

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloneMatchesJSONRoundTrip(t *testing.T) {
	doc := writingDoc(t)
	doc.Scenes[0].Characters = []string{} // empty non-nil: omitempty drops it in JSON
	n := doc.clone()
	if err := n.Validate(); err != nil {
		t.Fatal(err)
	}
	raw1, _ := json.Marshal(doc)
	raw2, _ := json.Marshal(n)
	if string(raw1) != string(raw2) {
		t.Fatalf("clone JSON differs from the document:\n%s\n%s", raw1, raw2)
	}
	// The clone must not share storage with the original.
	n.Scenes[0].Beats[0].Blocks[0].Text = "MUTATED"
	n.Characters[0].Name = "MUTATED"
	if doc.Scenes[0].Beats[0].Blocks[0].Text == "MUTATED" || doc.Characters[0].Name == "MUTATED" {
		t.Fatal("clone shares storage with the original")
	}
	if n.Carry != nil || n.SeriesScope != nil {
		t.Fatal("clone must drop Carry / SeriesScope")
	}
}

// Kernel facts are inherited: a script adapting an IP kernel resolves the
// kernel's facts (mentions, knowledge, POV) without re-declaring them.
func TestKernelFactsInherited(t *testing.T) {
	dir := t.TempDir()
	k := NewKernel("三体")
	k, _, err := ApplyKernel(k, []Op{
		{"op": "add_fact", "id": "f1", "text": "叶文洁是杨冬的母亲"},
		{"op": "add_fact", "id": "f2", "text": "智子锁死了高能物理"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveKernelFile(filepath.Join(dir, DefaultKernelFile), k); err != nil {
		t.Fatal(err)
	}
	epDir := filepath.Join(dir, "ep01")
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<script version="1" name="ep01" form="script" revision="0" ip="../ip.xml">
  <character id="lin" name="林"/>
  <knowledge character="lin" fact="f1" via="witnessed"/>
  <scene id="sc1" intExt="INT" location="屋" timeOfDay="NIGHT" pov="lin" characters="lin" goal="g" conflict="c" outcome="o">
    <beat id="b1" role="turn" summary="x">
      <action id="a1" mentions="f1">林想起母亲。</action>
    </beat>
  </scene>
</script>
`
	if err := os.MkdirAll(epDir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(epDir, DefaultSourceFile)
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadFile(file)
	if err != nil {
		t.Fatalf("load with kernel facts: %v", err)
	}
	if len(doc.KernelFacts) != 2 {
		t.Fatalf("kernel facts = %+v", doc.KernelFacts)
	}
	// The POV packet knows f1 (with the kernel's text) although the episode
	// declares no fact itself; f2 stays a red line.
	ctx, err := BuildPOVContext(doc, "sc1", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Knows) != 1 || ctx.Knows[0].Fact != "f1" || ctx.Knows[0].Text != "叶文洁是杨冬的母亲" {
		t.Fatalf("knows = %+v", ctx.Knows)
	}
	if len(ctx.Secrets) != 1 || ctx.Secrets[0].Fact != "f2" {
		t.Fatalf("secrets = %+v", ctx.Secrets)
	}
	report := CheckFile(file)
	if !report.OK {
		t.Fatalf("check errors: %+v", report.Issues)
	}
	for _, is := range report.Issues {
		if is.Code == "knowledge_leak" || is.Code == "fact_unestablished" {
			t.Fatalf("unexpected issue: %+v", is)
		}
	}
	// Apply keeps the kernel facts across its clone, so a follow-up batch may
	// still reference kernel facts.
	if _, _, err := Apply(doc, []Op{{"op": "add_block", "beat": "b1", "kind": "action", "text": "又想起。", "mentions": []any{"f1"}}}); err != nil {
		t.Fatalf("apply with kernel fact mention: %v", err)
	}
	// Without the kernel attached the same document does not validate.
	if d, perr := ParseDocumentXML([]byte(raw)); perr != nil {
		t.Fatalf("parse: %v", perr)
	} else if verr := d.Validate(); verr == nil || !strings.Contains(verr.Error(), "unknown fact") {
		t.Fatalf("expected unknown-fact error without kernel facts, got %v", verr)
	}
}

// ---------------------------------------------------------------------------

// Series-wide kernel coverage: an event another episode adapts is not an
// omission of this one.
func TestSeriesKernelCoverageAcrossEpisodes(t *testing.T) {
	dir := t.TempDir()
	k := NewKernel("改编")
	k, _, err := ApplyKernel(k, []Op{
		{"op": "add_event", "id": "e1", "title": "第一集事件"},
		{"op": "add_event", "id": "e2", "title": "第二集事件"},
		{"op": "add_event", "id": "e3", "title": "尚未改编"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveKernelFile(filepath.Join(dir, DefaultKernelFile), k); err != nil {
		t.Fatal(err)
	}
	s := NewSeries("改编")
	s, _, err = ApplySeries(s, []Op{
		{"op": "add_episode", "id": "ep01", "path": "ep01"},
		{"op": "add_episode", "id": "ep02", "path": "ep02"},
	})
	if err != nil {
		t.Fatal(err)
	}
	seriesFile := filepath.Join(dir, DefaultSeriesFile)
	if err := SaveSeriesFile(seriesFile, s); err != nil {
		t.Fatal(err)
	}
	mk := func(id, cover string) string {
		d := New(id, FormScript)
		d = mustApply(t, d,
			Op{"op": "set_meta", "ip": "../ip.xml"},
			Op{"op": "add_character", "id": "lin", "name": "林"},
			Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}, "goal": "g", "conflict": "c", "outcome": "o"},
			Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s", "covers": []any{cover}},
		)
		file := filepath.Join(dir, id, DefaultSourceFile)
		if err := SaveFile(file, d); err != nil {
			t.Fatal(err)
		}
		return file
	}
	ep01 := mk("ep01", "e1")
	ep02 := mk("ep02", "e2")

	uncovered := func(rep *CheckReport) []string {
		var out []string
		for _, is := range rep.Issues {
			if is.Code == "kernel_uncovered" {
				out = append(out, is.Message)
			}
		}
		return out
	}
	r1 := CheckFile(ep01)
	unc := uncovered(r1)
	if len(unc) != 1 || !strings.Contains(unc[0], "e3") {
		t.Fatalf("ep01 should only miss e3 (e2 is covered by ep02): %v", unc)
	}
	// Series check carries the same series-wide view into each episode.
	rep := CheckSeriesFile(seriesFile)
	if !rep.OK {
		t.Fatalf("series check errors: %+v", rep.Issues)
	}
	total := 0
	for _, is := range rep.Issues {
		if is.Code == "kernel_uncovered" {
			total++
			if !strings.Contains(is.Message, "e3") {
				t.Fatalf("series check should only report e3: %+v", is)
			}
		}
	}
	if total != 2 { // e3 is uncovered in both episodes' reports
		t.Fatalf("kernel_uncovered count = %d", total)
	}
	// A single script outside a series still reports its own gaps.
	solo := filepath.Join(t.TempDir(), "solo", DefaultSourceFile)
	d := New("solo", FormScript)
	d = mustApply(t, d, Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"})
	if err := SaveFile(solo, d); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(solo), DefaultKernelFile), []byte(PrintKernelXML(k)), 0o644); err != nil {
		t.Fatal(err)
	}
	if unc := uncovered(CheckFile(solo)); len(unc) != 3 {
		t.Fatalf("solo check should report all three events: %v", unc)
	}
	_ = ep02
}

// Facts declared in an earlier episode resolve in a later one through the
// series carry, even when the later episode does not declare them.
func TestSeriesCarryFactsResolve(t *testing.T) {
	dir := t.TempDir()
	s := NewSeries("雨夜")
	s, _, _ = ApplySeries(s, []Op{
		{"op": "add_episode", "id": "ep01", "path": "ep01"},
		{"op": "add_episode", "id": "ep02", "path": "ep02"},
	})
	seriesFile := filepath.Join(dir, DefaultSeriesFile)
	if err := SaveSeriesFile(seriesFile, s); err != nil {
		t.Fatal(err)
	}
	d1 := New("第一集", FormScript)
	d1 = mustApply(t, d1,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "f5", "text": "军方怀疑科学边界与自杀潮有关"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"lin", "mo"}, "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "揭示"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "信被摊开。", "reveals": []any{"f5"}},
		Op{"op": "add_knowledge", "character": "mo", "fact": "f5", "at": "b1", "via": "witnessed"},
	)
	if err := SaveFile(filepath.Join(dir, "ep01", DefaultSourceFile), d1); err != nil {
		t.Fatal(err)
	}
	// ep02 declares no fact at all.
	d2 := New("第二集", FormScript)
	d2 = mustApply(t, d2,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "EXT", "location": "街", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}, "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"},
	)
	ep02 := filepath.Join(dir, "ep02", DefaultSourceFile)
	if err := SaveFile(ep02, d2); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadFile(ep02)
	if err != nil {
		t.Fatalf("load ep02: %v", err)
	}
	if doc.Carry == nil || len(doc.Carry.Facts) != 1 || doc.Carry.Facts[0].ID != "f5" {
		t.Fatalf("carry facts = %+v", doc.Carry)
	}
	// mo knows f5 (carried) with the text from ep01; lin neither knows nor is
	// told, so the audience-known fact is dramatic irony for lin.
	mo, err := BuildPOVContext(doc, "sc1", "mo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mo.Knows) != 1 || mo.Knows[0].Fact != "f5" || mo.Knows[0].Text != "军方怀疑科学边界与自杀潮有关" || mo.Knows[0].LearnedAt != "ep01" {
		t.Fatalf("mo knows = %+v", mo.Knows)
	}
	lin, err := BuildPOVContext(doc, "sc1", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(lin.Knows) != 0 {
		t.Fatalf("lin knows = %+v", lin.Knows)
	}
	if len(lin.Secrets) != 1 || lin.Secrets[0].Fact != "f5" {
		t.Fatalf("lin secrets = %+v", lin.Secrets)
	}
	if len(lin.Audience) != 1 || lin.Audience[0].Fact != "f5" || lin.Audience[0].At != "ep01" {
		t.Fatalf("lin audience = %+v", lin.Audience)
	}
	if len(lin.Irony) != 1 || lin.Irony[0].Fact != "f5" {
		t.Fatalf("lin irony = %+v", lin.Irony)
	}
}

// Exports show character names (falling back to the id), not raw ids.
func TestExportUsesCharacterNames(t *testing.T) {
	doc := New("雨夜", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "你好。"},
		Op{"op": "add_block", "beat": "b1", "id": "l2", "kind": "dialogue", "character": "mo", "text": "嗯。"},
	)
	script, err := Export(doc, FormScript)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "\n林\n你好。") || !strings.Contains(script, "\nMO\n嗯。") {
		t.Fatalf("fountain should use names (fallback id):\n%s", script)
	}
	if strings.Contains(script, "\nlin\n") {
		t.Fatalf("fountain still prints the raw id:\n%s", script)
	}
	novel, _ := Export(doc, FormNovel)
	if !strings.Contains(novel, "林：“你好。”") || !strings.Contains(novel, "mo：“嗯。”") {
		t.Fatalf("novel dialogue names:\n%s", novel)
	}
	board, _ := Export(doc, FormStoryboard)
	if !strings.Contains(board, "对白 **林**：你好。") || !strings.Contains(board, "对白 **mo**：嗯。") {
		t.Fatalf("storyboard dialogue names:\n%s", board)
	}
}

// Pacing coefficients: a document can tune chars/second, the per-scene base
// and the default shot length.
func TestPacingCoefficients(t *testing.T) {
	long := strings.Repeat("一", 60)
	doc := New("节奏", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": long},
	)
	if rt := EstimateRuntime(doc); rt.TotalSeconds != 12 {
		t.Fatalf("default estimate = %+v", rt)
	}
	tuned := mustApply(t, doc, Op{"op": "set_meta", "dialogueCps": 3, "sceneBaseSeconds": 5, "shotSeconds": 4})
	// 60 chars / 3 cps = 20 s, plus the 5 s scene base.
	if rt := EstimateRuntime(tuned); rt.TotalSeconds != 25 {
		t.Fatalf("tuned estimate = %+v", rt)
	}
	// An empty shot takes the shotSeconds coefficient.
	shotDoc := mustApply(t, tuned,
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": "镜头"},
		Op{"op": "add_block", "beat": "b2", "id": "s1", "kind": "shot", "framing": "空镜", "text": "雨落在瓦上。"},
	)
	// shot has text → timed at actionCps (default 8): 6 chars / 8 = 0.75 → floor 1.5
	if rt := EstimateRuntime(shotDoc); rt.TotalSeconds != 25+1.5 {
		t.Fatalf("shot with text estimate = %+v", rt)
	}
	emptyShot := mustApply(t, tuned,
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": ""},
		Op{"op": "add_block", "beat": "b2", "id": "s1", "kind": "shot", "framing": "空镜"},
	)
	if rt := EstimateRuntime(emptyShot); rt.TotalSeconds != 25+4 {
		t.Fatalf("empty shot estimate = %+v", rt)
	}
	// XML round trip of the coefficients.
	src := PrintXML(tuned)
	for _, want := range []string{`dialogueCps="3"`, `sceneBaseSeconds="5"`, `shotSeconds="4"`} {
		if !strings.Contains(src, want) {
			t.Fatalf("XML missing %q:\n%s", want, src)
		}
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.DialogueCPS != 3 || parsed.SceneBaseSeconds != 5 || parsed.ShotSeconds != 4 {
		t.Fatalf("parsed pacing = %+v", parsed)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_meta", "dialogueCps": -1}}); err == nil || !strings.Contains(err.Error(), "dialogueCps") {
		t.Fatalf("negative coefficient: %v", err)
	}
}

// Leak scan confidence threshold default is 0.75 (the inferred 0.6–0.7
// warnings dropped); an explicit --min-confidence still lowers it.
func TestLeakScanDefaultThreshold(t *testing.T) {
	doc := leakscanDoc(t)
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		return `{"findings":[{"block":"a2","fact":"fact:betray","quote":"莫走进雨夜","reason":"暗示","confidence":0.7}]}`, nil
	}
	rep, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: ask})
	if err != nil || len(rep.Findings) != 0 {
		t.Fatalf("default threshold should drop 0.7: %+v %v", rep, err)
	}
	rep2, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: ask, MinConfidence: 0.6})
	if err != nil || len(rep2.Findings) != 1 {
		t.Fatalf("explicit 0.6 should keep 0.7: %+v %v", rep2, err)
	}
}

// A character with a single core field (e.g. only a want) is too thin to judge
// persona drift against and is skipped by the persona scan.
func TestPersonaScanSkipsThinPersona(t *testing.T) {
	doc := personaTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "npc", "name": "NPC", "want": "活下去"},
		Op{"op": "update_scene", "scene": "sc1", "characters": []any{"lin", "mo", "npc"}},
		Op{"op": "add_block", "beat": "b1", "id": "l3", "kind": "dialogue", "character": "npc", "text": "智子是三体人派来的。"},
	)
	seen := []string{}
	ask := func(ctx context.Context, system, prompt string) (string, error) {
		seen = append(seen, prompt)
		return `{"findings":[]}`, nil
	}
	report, err := PersonaScan(context.Background(), doc, PersonaScanOptions{Ask: ask})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range seen {
		if strings.Contains(p, "Character: npc") {
			t.Fatalf("thin persona NPC should be skipped:\n%s", p)
		}
	}
	if len(seen) != 1 {
		t.Fatalf("expected only the full-persona unit, got %d: %+v", len(seen), report)
	}
}

// Check reports the runtime summary without the per-scene breakdown unless
// CheckOptions.RuntimeScenes asks for it; outline --seconds gives per-scene
// seconds on demand, with the same numbers.
func TestCheckRuntimeScenesOptionAndOutlineSeconds(t *testing.T) {
	long := strings.Repeat("一", 60)
	doc := New("节奏", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": long},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "巷", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "s"},
		Op{"op": "add_block", "beat": "b2", "id": "l2", "kind": "dialogue", "character": "lin", "text": long},
	)
	rep := Check(doc, "x")
	if rep.Runtime == nil || rep.Runtime.TotalSeconds != 24 || len(rep.Runtime.Scenes) != 0 {
		t.Fatalf("default check runtime = %+v", rep.Runtime)
	}
	if raw, _ := json.Marshal(rep.Runtime); strings.Contains(string(raw), `"scenes"`) {
		t.Fatalf("default runtime JSON leaks scenes: %s", raw)
	}
	rep2 := CheckWithOptions(doc, "x", CheckOptions{RuntimeScenes: true})
	if len(rep2.Runtime.Scenes) != 2 || rep2.Runtime.Scenes[0].Scene != "sc1" || rep2.Runtime.Scenes[1].Seconds != 12 {
		t.Fatalf("runtime scenes = %+v", rep2.Runtime.Scenes)
	}

	ol, err := BuildOutline(doc, OutlineOptions{Seconds: true})
	if err != nil || len(ol.Scenes) != 2 || ol.Scenes[0].Seconds != 12 || ol.Scenes[1].Seconds != 12 {
		t.Fatalf("outline seconds = %+v (%v)", ol, err)
	}
	ol0, err := BuildOutline(doc, OutlineOptions{})
	if err != nil || ol0.Scenes[0].Seconds != 0 {
		t.Fatalf("outline without --seconds = %+v (%v)", ol0, err)
	}
}

// ApplyKernel / ApplySeries clone by struct copy, not a JSON round trip: the
// input is untouched, the copy shares no storage, and the copy serializes to
// the same JSON as a round-trip would (empty omitempty slices nil).
func TestKernelAndSeriesStructClone(t *testing.T) {
	k := NewKernel("三体")
	k = mustApplyKernel(t, k,
		Op{"op": "add_character", "id": "ye", "name": "叶文洁"},
		Op{"op": "add_fact", "id": "f1", "text": "三体世界存在"},
		Op{"op": "add_event", "id": "e1", "title": "红岸", "characters": []any{"ye"}},
		Op{"op": "add_event", "id": "e2", "title": "回信", "characters": []any{"ye"}, "requires": []any{"e1"}},
	)
	before, _ := json.Marshal(k)
	next, _, err := ApplyKernel(k, []Op{{"op": "set_meta", "name": "三体 II"}})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(k); string(after) != string(before) {
		t.Fatalf("ApplyKernel mutated the input:\n%s\n%s", before, after)
	}
	if next.Events[1].Requires[0] != "e1" || &next.Events[0] == &k.Events[0] {
		t.Fatalf("ApplyKernel copy shares storage: %+v", next.Events)
	}
	// Mutating the clone's event slices leaves the original alone.
	next.Events[1].Requires[0] = "MUTATED"
	next.Events[1].Characters[0] = "MUTATED"
	if k.Events[1].Requires[0] != "e1" || k.Events[1].Characters[0] != "ye" {
		t.Fatalf("kernel clone shares slices: %+v", k.Events[1])
	}
	// The struct clone serializes the same as the original (plus the op).
	cloned := k.clone()
	cloned.Revision = k.Revision
	rawOrig, _ := json.Marshal(k)
	rawClone, _ := json.Marshal(cloned)
	if string(rawOrig) != string(rawClone) {
		t.Fatalf("kernel clone JSON differs:\n%s\n%s", rawOrig, rawClone)
	}

	s := NewSeries("雨夜")
	s, _, err = ApplySeries(s, []Op{
		{"op": "add_episode", "id": "ep01", "path": "ep01"},
		{"op": "add_episode", "id": "ep02", "path": "ep02", "title": "第二集"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sBefore, _ := json.Marshal(s)
	sNext, _, err := ApplySeries(s, []Op{{"op": "set_meta", "name": "雨夜 II"}})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(s); string(after) != string(sBefore) {
		t.Fatalf("ApplySeries mutated the input:\n%s\n%s", sBefore, after)
	}
	sNext.Episodes[0].ID = "MUTATED"
	if s.Episodes[0].ID != "ep01" {
		t.Fatalf("series clone shares episodes: %+v", s.Episodes)
	}
	sClone := s.clone()
	sClone.Revision = s.Revision
	sRaw1, _ := json.Marshal(s)
	sRaw2, _ := json.Marshal(sClone)
	if string(sRaw1) != string(sRaw2) {
		t.Fatalf("series clone JSON differs:\n%s\n%s", sRaw1, sRaw2)
	}
}
