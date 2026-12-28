package story

import (
	"context"
	"strings"
	"testing"
)

func factBelief(facts []POVFact, fact string) (string, bool) {
	for _, kf := range facts {
		if kf.Fact == fact {
			return kf.Belief, true
		}
	}
	return "", false
}

// A knowledge entry anchored at a beat applies from that beat onward: a block
// earlier in the same scene that mentions the fact is a leak, a block at or
// after the anchor is not.
func TestKnowledgePerBeatResolution(t *testing.T) {
	doc := New("同场", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "开场"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林盯着那封信。"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "reveal", "summary": "林读到信"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b3", "role": "turn", "summary": "林反应"},
		Op{"op": "add_block", "beat": "b3", "id": "a3", "kind": "action", "text": "林明白莫家已叛变。"},
	)
	// Lin learns the secret at b2: the b1 block mentioning it leaks, the b3 block does not.
	early := mustApply(t, doc, Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "b2"})
	leak := mustApply(t, early, Op{"op": "update_block", "block": "a1", "mentions": []any{"fact:betray"}})
	report := Check(leak, "x")
	if report.OK || issueCodes(report)["knowledge_leak"] != 1 {
		t.Fatalf("expected one knowledge_leak for the b1 block, got %+v", report.Issues)
	}
	for _, issue := range report.Issues {
		if issue.Code == "knowledge_leak" && (issue.Block != "a1" || issue.Beat != "b1") {
			t.Fatalf("leak location = %+v", issue)
		}
	}
	ok := mustApply(t, leak,
		Op{"op": "update_block", "block": "a1", "mentions": []any{}},
		Op{"op": "update_block", "block": "a3", "mentions": []any{"fact:betray"}},
	)
	if r := Check(ok, "x"); !r.OK || issueCodes(r)["knowledge_leak"] != 0 {
		t.Fatalf("b3 mention should not leak: %+v", r.Issues)
	}
	// Position-level view: unknown before b2, known from b2 onward.
	order := discourseOrder(ok)
	if knownFactSetAtPosition(ok, order, "lin", [2]int{0, 0})["fact:betray"] {
		t.Fatal("lin should not know fact:betray at b1")
	}
	if !knownFactSetAtPosition(ok, order, "lin", [2]int{0, 1})["fact:betray"] {
		t.Fatal("lin should know fact:betray at b2")
	}
	// The scene POV packet lists it with learnedAt b2.
	ctx, err := BuildPOVContext(ok, "sc1", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, kf := range ctx.Knows {
		if kf.Fact == "fact:betray" && kf.LearnedAt == "b2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("POV knows = %+v", ctx.Knows)
	}
}

// A character may hold several entries for one fact at different anchors: the
// latest anchor at or before a point wins, so a belief can be corrected later.
func TestKnowledgeBeliefEvolution(t *testing.T) {
	doc := knowledgeDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "remove_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "belief": "莫家还是盟友", "via": "toldBy:mo"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "b3", "belief": "", "via": "witnessed"},
	)
	order := discourseOrder(doc)
	start := knownFactsAtPositionWith(doc, order, "lin", [2]int{0, -1})
	if belief, ok := factBelief(start, "fact:betray"); !ok || belief != "莫家还是盟友" {
		t.Fatalf("lin at sc1 start = %+v", start)
	}
	later := knownFactsAtPositionWith(doc, order, "lin", [2]int{2, 0})
	if belief, ok := factBelief(later, "fact:betray"); !ok || belief != "" {
		t.Fatalf("lin at b3 must hold the corrected belief: %+v", later)
	}
	// POV at sc1 (end of scene) still sees the opening belief; at sc3 the correction.
	sc1, err := BuildPOVContext(doc, "sc1", "")
	if err != nil {
		t.Fatal(err)
	}
	if belief, _ := factBelief(sc1.Knows, "fact:betray"); belief != "莫家还是盟友" {
		t.Fatalf("sc1 belief = %+v", sc1.Knows)
	}
	sc3, err := BuildPOVContext(doc, "sc3", "")
	if err != nil {
		t.Fatal(err)
	}
	if belief, ok := factBelief(sc3.Knows, "fact:betray"); !ok || belief != "" {
		t.Fatalf("sc3 belief = %+v", sc3.Knows)
	}
	for _, kf := range sc3.Knows {
		if kf.Fact == "fact:betray" && (kf.Via != "witnessed" || kf.LearnedAt != "b3") {
			t.Fatalf("sc3 entry should be the b3 one: %+v", kf)
		}
	}
	// update_knowledge with at touches only that anchor.
	up := mustApply(t, doc, Op{"op": "update_knowledge", "character": "lin", "fact": "fact:betray", "at": "b3", "via": "inferred"})
	viaAt := func(d *Document, at string) string {
		for i := range d.Knowledge {
			if d.Knowledge[i].Character == "lin" && d.Knowledge[i].Fact == "fact:betray" && d.Knowledge[i].At == at {
				return d.Knowledge[i].Via
			}
		}
		return ""
	}
	if viaAt(up, "b3") != "inferred" || viaAt(up, "sc1") != "toldBy:mo" {
		t.Fatalf("update with at changed the wrong entry: %+v", up.Knowledge)
	}
	if r := Check(doc, "x"); !r.OK {
		t.Fatalf("baseline should stay clean: %+v", r.Issues)
	}
}

// The LLM leak scan groups a knower's blocks into segments by known set, so a
// fact learned at a later beat stays secret for the blocks before it.
func TestLeakScanSegmentsByBeat(t *testing.T) {
	doc := New("分段", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:letter", "text": "信在莫手里"},
		Op{"op": "add_fact", "id": "fact:other", "text": "无人知晓的秘密"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "develop", "summary": "开场"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林看着窗外。"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "reveal", "summary": "得知"},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "林想起那封信。"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:letter", "at": "b2", "via": "toldBy:mo"},
	)
	var prompts []string
	report, err := LeakScan(context.Background(), doc, LeakScanOptions{Ask: func(ctx context.Context, system, prompt string) (string, error) {
		prompts = append(prompts, prompt)
		return `{"findings":[]}`, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if report.Units != 2 || len(prompts) != 2 {
		t.Fatalf("units = %d prompts = %d\n%+v", report.Units, len(prompts), report)
	}
	secretOf := func(p string) string { return p[strings.Index(p, "SECRET FACTS"):strings.Index(p, "BLOCKS:")] }
	first, second := prompts[0], prompts[1]
	if !strings.Contains(first, "[a1] action: 林看着窗外。") || strings.Contains(first, "[a2]") {
		t.Fatalf("first segment blocks:\n%s", first)
	}
	if !strings.Contains(first, "- fact:letter: 信在莫手里") || !strings.Contains(first, "- fact:other: 无人知晓的秘密") {
		t.Fatalf("first segment secrets:\n%s", secretOf(first))
	}
	if !strings.Contains(second, "[a2] action: 林想起那封信。") || strings.Contains(second, "[a1]") {
		t.Fatalf("second segment blocks:\n%s", second)
	}
	// By b2 the letter is known; only the never-known secret remains.
	if strings.Contains(secretOf(second), "fact:letter") || !strings.Contains(secretOf(second), "fact:other") {
		t.Fatalf("second segment secrets:\n%s", secretOf(second))
	}
}

// Beat-level presence: explicit beat.characters decides; otherwise the scene
// POV, a dialogue speaker, or a witness of a revealed fact is present (scene
// cast alone is not).
func TestBeatPresenceAndDerivedMemory(t *testing.T) {
	doc := New("在场", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:x", "text": "密信"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "develop", "summary": "林独白"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": "莫开口"},
		Op{"op": "add_block", "beat": "b2", "id": "l2", "kind": "dialogue", "character": "mo", "text": "我走了。"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b3", "role": "reveal", "summary": "揭示"},
		Op{"op": "add_block", "beat": "b3", "id": "a3", "kind": "action", "text": "信落在地上。", "reveals": []any{"fact:x"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b4", "role": "develop", "summary": "莫独处", "characters": []any{"mo"}},
		Op{"op": "add_scene", "id": "sc2", "intExt": "INT", "location": "屋", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b9", "role": "turn", "summary": "后来"},
	)
	sc1 := &doc.Scenes[0]
	beatByID := func(id string) *Beat {
		for bi := range sc1.Beats {
			if sc1.Beats[bi].ID == id {
				return &sc1.Beats[bi]
			}
		}
		t.Fatalf("beat %s not found", id)
		return nil
	}
	for _, tc := range []struct {
		beat, char string
		want       bool
	}{
		{"b1", "lin", true}, {"b1", "mo", false}, // scene cast alone is not beat presence
		{"b2", "mo", true}, {"b2", "lin", true}, // mo speaks; lin is the POV
		{"b3", "mo", true},                       // reveal witness (in the scene cast)
		{"b4", "lin", false}, {"b4", "mo", true}, // explicit beat cast decides
	} {
		if got := beatHasCharacter(sc1, beatByID(tc.beat), tc.char); got != tc.want {
			t.Errorf("beatHasCharacter(%s, %s) = %v, want %v", tc.beat, tc.char, got, tc.want)
		}
	}
	// Derived memories follow the same presence: mo carries b2, b3, b4 (not b1);
	// lin carries b1, b2, b3 (not b4).
	memAt := func(character string) string {
		ctx, err := BuildPOVContext(doc, "sc2", character)
		if err != nil {
			t.Fatal(err)
		}
		ats := make([]string, 0, len(ctx.Memories))
		for _, m := range ctx.Memories {
			ats = append(ats, m.At)
		}
		return strings.Join(ats, ",")
	}
	if got := memAt("mo"); got != "b2,b3,b4" {
		t.Fatalf("mo derived memories = %s", got)
	}
	if got := memAt("lin"); got != "b1,b2,b3" {
		t.Fatalf("lin derived memories = %s", got)
	}
	// beat.characters round-trips through XML.
	src := PrintXML(doc)
	if !strings.Contains(src, `characters="mo"`) {
		t.Fatalf("XML missing beat characters:\n%s", src)
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(parsed.Scenes[0].Beats[3].Characters, ","); got != "mo" {
		t.Fatalf("parsed beat characters = %q", got)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
	// An undeclared beat character is a structural error.
	bad := *doc
	bad.Scenes = append([]Scene(nil), doc.Scenes...)
	bad.Scenes[0].Beats = append([]Beat(nil), doc.Scenes[0].Beats...)
	bad.Scenes[0].Beats[0].Characters = []string{"ghost"}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "unknown character") {
		t.Fatalf("unknown beat character validation = %v", err)
	}
}

// Arc core fields inherit from the character core; an override that differs
// from a set character-core field is an arc_core_conflict warning. The POV
// packet carries the character's arcs with their effective core.
func TestArcCoreInheritance(t *testing.T) {
	doc := arcTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_arc", "id": "a-inherit", "character": "lin", "from": "闭", "to": "开", "turns": []any{"b1"}},
		Op{"op": "add_arc", "id": "a-override", "character": "lin", "from": "闭", "to": "开", "need": "学会求助", "turns": []any{"b2"}},
		Op{"op": "add_arc", "id": "a-align", "character": "lin", "from": "闭", "to": "开", "need": "学会信任别人", "turns": []any{"b3"}},
	)
	ctx, err := BuildPOVContext(doc, "sc1", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Arcs) != 3 {
		t.Fatalf("pov arcs = %+v", ctx.Arcs)
	}
	inherit := ctx.Arcs[0]
	if inherit.ID != "a-inherit" || inherit.Want != "查清家变真相" || inherit.Need != "学会信任别人" || inherit.Lie != "只能靠自己" || inherit.Truth != "有人值得托付" {
		t.Fatalf("inherited arc core = %+v", inherit)
	}
	override := ctx.Arcs[1]
	if override.Need != "学会求助" || override.Want != "查清家变真相" {
		t.Fatalf("overridden arc core = %+v", override)
	}
	if core := effectiveArcCore(doc, &doc.Arcs[2]); core.Need != "学会信任别人" {
		t.Fatalf("aligned arc core = %+v", core)
	}

	report := Check(doc, "x")
	if !report.OK || issueCodes(report)["arc_core_conflict"] != 1 {
		t.Fatalf("expected one arc_core_conflict warning: ok=%v issues=%+v", report.OK, report.Issues)
	}
	for _, issue := range report.Issues {
		if issue.Code == "arc_core_conflict" && (!strings.Contains(issue.Message, "a-override") || !strings.Contains(issue.Message, "need")) {
			t.Fatalf("arc_core_conflict message = %+v", issue)
		}
	}
}

// A state/relation cause is scoped to the character: a reveal in a beat they
// are not present for does not cause their change; present at the beat it does.
func TestCharacterScopedCauses(t *testing.T) {
	doc := New("归因", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:x", "text": "密信"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "活下去"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "INT", "location": "街", "timeOfDay": "DAY", "pov": "mo", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "develop", "summary": "莫读信", "characters": []any{"mo"}},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫拆开密信。", "reveals": []any{"fact:x"}},
		Op{"op": "add_state", "character": "lin", "at": "sc2", "goal": "开始怀疑"},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "kind": "对手"},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc2", "kind": "敌人"},
	)
	report := Check(doc, "x")
	if codes := issueCodes(report); codes["state_without_cause"] != 1 || codes["relation_without_cause"] != 1 {
		t.Fatalf("expected state_without_cause and relation_without_cause for lin, got %+v", report.Issues)
	}
	// With lin present at b2 the reveal counts as a cause for them.
	fixed := mustApply(t, doc, Op{"op": "update_beat", "beat": "b2", "characters": []any{"lin", "mo"}})
	if codes := issueCodes(Check(fixed, "x")); codes["state_without_cause"] != 0 || codes["relation_without_cause"] != 0 {
		t.Fatalf("reveal they witness should be a cause: %+v", Check(fixed, "x").Issues)
	}
}

// An arc turn's reveal only changes the character when they are present in the
// beat; a flag change on a beat they are not in does not either.
func TestArcTurnRevealRequiresPresence(t *testing.T) {
	doc := New("弧光在场", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:x", "text": "密信"},
		Op{"op": "add_flag", "id": "gate"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "别人的揭示", "characters": []any{"mo"}, "sets": []any{"gate"}},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "莫拆开密信。", "reveals": []any{"fact:x"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "turn", "summary": "林在场", "sets": []any{"gate"}},
		Op{"op": "add_arc", "id": "a1", "character": "lin", "from": "闭", "to": "开", "turns": []any{"b1", "b2"}},
	)
	report := Simulate(doc)
	if len(report.Arcs) != 1 || report.Arcs[0].Changed != 1 {
		t.Fatalf("arc replay = %+v", report.Arcs)
	}
	if report.Arcs[0].Turns[0].Changed || len(report.Arcs[0].Turns[0].Reasons) != 0 {
		t.Fatalf("b1 should be idle for lin (not present): %+v", report.Arcs[0].Turns[0])
	}
	if !report.Arcs[0].Turns[1].Changed || strings.Join(report.Arcs[0].Turns[1].Reasons, ",") != "flag" {
		t.Fatalf("b2 turn = %+v", report.Arcs[0].Turns[1])
	}
}

func moveTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("改稿", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:x", "text": "密信"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "伏笔", "device": "foreshadow", "payoff": "b3"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "甲"},
		Op{"op": "add_block", "beat": "b1", "id": "a2", "kind": "action", "text": "乙"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": "过场"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "payoff", "summary": "回收"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b4", "role": "turn", "summary": "转折"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "渡口", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b5", "role": "turn", "summary": "结尾"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:x", "at": "sc2", "via": "read"},
	)
}

func TestMoveOps(t *testing.T) {
	doc := moveTestDoc(t)

	// move_scene: after a sibling; index; ids, anchors and payoff links survive.
	moved := mustApply(t, doc, Op{"op": "move_scene", "scene": "sc3", "after": "sc1"})
	if got := []string{moved.Scenes[0].ID, moved.Scenes[1].ID, moved.Scenes[2].ID}; strings.Join(got, ",") != "sc1,sc3,sc2" {
		t.Fatalf("scene order = %v", got)
	}
	if moved.Revision != doc.Revision+1 || len(moved.Scenes[1].Beats) != 1 || moved.Scenes[1].Beats[0].ID != "b5" {
		t.Fatalf("moved scene content = %+v", moved.Scenes[1])
	}
	ctx, err := BuildPOVContext(moved, "sc2", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Knows) == 0 {
		t.Fatalf("knowledge anchor lost after move: %+v", ctx.Knows)
	}
	first := mustApply(t, doc, Op{"op": "move_scene", "scene": "sc3", "index": 0})
	if first.Scenes[0].ID != "sc3" || first.Scenes[2].ID != "sc2" {
		t.Fatalf("scene order after index move = %+v", first.Scenes)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_scene", "scene": "sc3"}}); err == nil || !strings.Contains(err.Error(), "after or index is required") {
		t.Fatalf("missing destination: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_scene", "scene": "sc3", "after": "nope"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown after: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_scene", "scene": "sc3", "index": 9}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Fatalf("index out of range: %v", err)
	}

	// move_beat within a scene (index) and across scenes (after).
	reordered := mustApply(t, doc, Op{"op": "move_beat", "beat": "b1", "index": 1})
	if got := beatIDs(&reordered.Scenes[0]); strings.Join(got, ",") != "b2,b1" {
		t.Fatalf("beat order = %v", got)
	}
	crossed := mustApply(t, doc, Op{"op": "move_beat", "beat": "b2", "scene": "sc2", "after": "b3"})
	if got := beatIDs(&crossed.Scenes[0]); strings.Join(got, ",") != "b1" {
		t.Fatalf("source beats = %v", got)
	}
	if got := beatIDs(&crossed.Scenes[1]); strings.Join(got, ",") != "b3,b2,b4" {
		t.Fatalf("target beats = %v", got)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_beat", "beat": "b1", "after": "b1"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("move after self: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_beat", "beat": "b1", "scene": "sc404", "index": 0}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene: %v", err)
	}

	// move_block within a beat and across beats.
	blocks := mustApply(t, doc, Op{"op": "move_block", "block": "a1", "index": 1})
	if got := blockIDs(&blocks.Scenes[0].Beats[0]); strings.Join(got, ",") != "a2,a1" {
		t.Fatalf("block order = %v", got)
	}
	toBeat := mustApply(t, doc, Op{"op": "move_block", "block": "a1", "beat": "b2", "index": 0})
	if len(toBeat.Scenes[0].Beats[0].Blocks) != 1 || toBeat.Scenes[0].Beats[0].Blocks[0].ID != "a2" {
		t.Fatalf("source blocks = %+v", toBeat.Scenes[0].Beats[0].Blocks)
	}
	if len(toBeat.Scenes[0].Beats[1].Blocks) != 1 || toBeat.Scenes[0].Beats[1].Blocks[0].ID != "a1" {
		t.Fatalf("target blocks = %+v", toBeat.Scenes[0].Beats[1].Blocks)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_block", "block": "a1", "beat": "b404", "index": 0}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown beat: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "move_block", "block": "a1"}}); err == nil || !strings.Contains(err.Error(), "after or index is required") {
		t.Fatalf("missing block destination: %v", err)
	}
	// The moved document still validates and checks (payoff ordering follows positions).
	if r := Check(moved, "x"); !r.OK {
		t.Fatalf("moved doc check = %+v", r.Issues)
	}
	if r := Check(crossed, "x"); !r.OK {
		t.Fatalf("crossed doc check = %+v", r.Issues)
	}
}
