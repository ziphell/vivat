package story

import (
	"strings"
	"testing"
)

func arcTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("弧光", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林", "want": "查清家变真相", "need": "学会信任别人", "lie": "只能靠自己", "truth": "有人值得托付", "wound": "被父亲抛弃过"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林发现密信"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "林第一次求助"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "渡口", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b3", "role": "payoff", "summary": "林托付真相"},
	)
}

func TestStateAndArcOps(t *testing.T) {
	doc := arcTestDoc(t)
	ch, err := findCharacter(doc, "lin")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Want != "查清家变真相" || ch.Need != "学会信任别人" || ch.Lie != "只能靠自己" || ch.Truth != "有人值得托付" || ch.Wound != "被父亲抛弃过" {
		t.Fatalf("character core = %+v", ch)
	}
	next, _, err := Apply(doc, []Op{
		{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "mask": "公事公办", "tension": "嘴硬心软"},
		{"op": "add_state", "character": "lin", "at": "b2", "goal": "保住莫家", "mask": "失控的恨", "tension": "开始怀疑父亲"},
		{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "谁也不信", "to": "愿意托付", "want": "查清真相", "need": "学会信任", "lie": "只能靠自己", "truth": "有人可信", "turns": []any{"b1", "b2", "b3"}},
		{"op": "add_arc", "character": "mo", "from": "旁观", "to": "入局"},
	})
	if err != nil {
		t.Fatalf("add state/arc: %v", err)
	}
	if len(next.States) != 2 || len(next.Arcs) != 2 || next.Counts().States != 2 || next.Counts().Arcs != 2 {
		t.Fatalf("counts = %+v states=%d arcs=%d", next.Counts(), len(next.States), len(next.Arcs))
	}
	if next.Arcs[0].ID != "lin-growth" || strings.Join(next.Arcs[0].Turns, ",") != "b1,b2,b3" || next.Arcs[0].From != "谁也不信" || next.Arcs[0].Truth != "有人可信" {
		t.Fatalf("arc = %+v", next.Arcs[0])
	}
	if next.Arcs[1].ID != "arc1" {
		t.Fatalf("auto arc id = %q", next.Arcs[1].ID)
	}

	// Rejections.
	if _, _, err := Apply(next, []Op{{"op": "add_state", "character": "lin", "at": "sc1", "goal": "x"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate state: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_state", "character": "lin", "at": "sc3"}}); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("empty state: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "a", "to": "b"}}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate arc id: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_arc", "character": "nobody", "from": "a", "to": "b"}}); err == nil || !strings.Contains(err.Error(), "unknown character") {
		t.Fatalf("arc unknown character: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "update_arc", "arc": "lin-growth", "turns": []any{"b1", "b404"}}}); err == nil || !strings.Contains(err.Error(), "unknown beat") {
		t.Fatalf("arc unknown turn beat: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_state", "character": "lin", "at": "sc404", "goal": "x"}}); err == nil || !strings.Contains(err.Error(), "not a scene or beat id") {
		t.Fatalf("state bad at: %v", err)
	}

	// Update + remove.
	up, _, err := Apply(next, []Op{
		{"op": "update_state", "character": "lin", "at": "b2", "tension": "决定试探父亲"},
		{"op": "update_arc", "arc": "lin-growth", "to": "学会托付", "turns": []any{"b2", "b3"}},
		{"op": "update_character", "character": "lin", "want": "查清真相并活下去", "wound": ""},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if up.States[1].Tension != "决定试探父亲" || up.States[1].Goal != "保住莫家" || up.Arcs[0].To != "学会托付" || strings.Join(up.Arcs[0].Turns, ",") != "b2,b3" {
		t.Fatalf("updated = %+v / %+v", up.States[1], up.Arcs[0])
	}
	c, _ := findCharacter(up, "lin")
	if c.Want != "查清真相并活下去" || c.Wound != "" || c.Need != "学会信任别人" {
		t.Fatalf("updated character core = %+v", c)
	}
	removed, _, err := Apply(up, []Op{
		{"op": "remove_state", "character": "lin", "at": "sc1"},
		{"op": "remove_arc", "arc": "arc1"},
	})
	if err != nil || len(removed.States) != 1 || len(removed.Arcs) != 1 || removed.States[0].At != "b2" {
		t.Fatalf("remove = %+v %+v %v", removed.States, removed.Arcs, err)
	}
}

func TestCurrentStateAndPOV(t *testing.T) {
	doc := arcTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "mask": "公事公办", "tension": "嘴硬心软"},
		Op{"op": "add_state", "character": "lin", "at": "b2", "goal": "保住莫家", "mask": "失控的恨", "tension": "怀疑父亲"},
		Op{"op": "add_state", "character": "lin", "at": "sc3", "goal": "托付真相", "tension": "愿意信一次"},
	)
	sc1, err := BuildPOVContext(doc, "sc1", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if sc1.Want != "查清家变真相" || sc1.Need != "学会信任别人" || sc1.Lie != "只能靠自己" || sc1.Truth != "有人值得托付" || sc1.Wound != "被父亲抛弃过" {
		t.Fatalf("pov core = %+v", sc1)
	}
	if sc1.State == nil || sc1.State.At != "sc1" || sc1.State.Goal != "查清真相" || sc1.State.Mask != "公事公办" || sc1.State.Tension != "嘴硬心软" {
		t.Fatalf("pov state sc1 = %+v", sc1.State)
	}
	// sc2: the beat anchor at b2 (same scene) beats the sc1 anchor.
	sc2, _ := BuildPOVContext(doc, "sc2", "lin")
	if sc2.State == nil || sc2.State.At != "b2" || sc2.State.Goal != "保住莫家" {
		t.Fatalf("pov state sc2 = %+v", sc2.State)
	}
	// sc3: the sc3 anchor applies at sc3.
	sc3, _ := BuildPOVContext(doc, "sc3", "lin")
	if sc3.State == nil || sc3.State.At != "sc3" || sc3.State.Goal != "托付真相" {
		t.Fatalf("pov state sc3 = %+v", sc3.State)
	}
	// A character without state entries gets nil (mo), and earlier scenes never see later states.
	mo, _ := BuildPOVContext(doc, "sc1", "mo")
	if mo.State != nil || mo.Want != "" {
		t.Fatalf("mo state = %+v core want=%q", mo.State, mo.Want)
	}
	// Scene-anchor vs beat-anchor tie: a state at sc2 loses to a state at b2 at sc2.
	doc2 := mustApply(t, doc, Op{"op": "add_state", "character": "lin", "at": "sc2", "goal": "场景级状态"})
	s2, _ := BuildPOVContext(doc2, "sc2", "lin")
	if s2.State == nil || s2.State.Goal != "保住莫家" || s2.State.At != "b2" {
		t.Fatalf("beat anchor should win over scene anchor: %+v", s2.State)
	}
}

func TestArcAndStateChecks(t *testing.T) {
	doc := arcTestDoc(t)
	// No arcs / states: clean.
	if report := Check(doc, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("baseline issues = %+v", report.Issues)
	}
	// Arc without turns → warning.
	noTurns := mustApply(t, doc, Op{"op": "add_arc", "id": "a1", "character": "lin", "from": "a", "to": "b"})
	report := Check(noTurns, "x")
	if !report.OK || issueCodes(report)["arc_turn_missing"] != 1 || report.Arcs != 1 {
		t.Fatalf("arc_turn_missing: ok=%v issues=%+v arcs=%d", report.OK, report.Issues, report.Arcs)
	}
	withTurns := mustApply(t, doc, Op{"op": "add_arc", "id": "a1", "character": "lin", "from": "a", "to": "b", "turns": []any{"b1", "b3"}})
	if codes := issueCodes(Check(withTurns, "x")); codes["arc_turn_missing"] != 0 {
		t.Fatalf("turned arc flagged: %+v", Check(withTurns, "x").Issues)
	}

	// state_without_cause: first state is fine; a change in a scene with no turn-ish
	// beat / flag / knowledge / memory / arc turn is warned.
	plain := New("t", FormScript)
	plain = mustApply(t, plain,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "INT", "location": "街", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "develop", "summary": "闲逛"},
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "活下去", "tension": "麻木"},
	)
	if codes := issueCodes(Check(plain, "x")); codes["state_without_cause"] != 0 {
		t.Fatalf("opening state should not need a cause: %+v", Check(plain, "x").Issues)
	}
	changed := mustApply(t, plain, Op{"op": "add_state", "character": "lin", "at": "sc2", "goal": "开始怀疑", "tension": "不安"})
	r := Check(changed, "x")
	if !r.OK || issueCodes(r)["state_without_cause"] != 1 || r.States != 2 {
		t.Fatalf("expected state_without_cause warning: ok=%v issues=%+v", r.OK, r.Issues)
	}
	// Give the scene a cause (flag change on b2) → warning clears.
	fixed := mustApply(t, changed,
		Op{"op": "add_flag", "id": "saw_clue"},
		Op{"op": "update_beat", "beat": "b2", "sets": []any{"saw_clue"}},
	)
	if codes := issueCodes(Check(fixed, "x")); codes["state_without_cause"] != 0 {
		t.Fatalf("flag change should cause the state change: %+v", Check(fixed, "x").Issues)
	}
}

func TestStateArcXMLRoundTrip(t *testing.T) {
	doc := arcTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相", "mask": "公事公办", "tension": "嘴硬心软"},
		Op{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "谁也不信", "to": "愿意托付", "want": "查清真相", "need": "学会信任", "lie": "只能靠自己", "truth": "有人可信", "turns": []any{"b1", "b3"}},
	)
	src := PrintXML(doc)
	for _, want := range []string{
		`<character id="lin" name="林" want="查清家变真相" need="学会信任别人" lie="只能靠自己" truth="有人值得托付" wound="被父亲抛弃过"/>`,
		`<state character="lin" at="sc1" goal="查清真相" mask="公事公办" tension="嘴硬心软"/>`,
		`<arc id="lin-growth" character="lin" from="谁也不信" to="愿意托付" want="查清真相" need="学会信任" lie="只能靠自己" truth="有人可信" turns="b1,b3"/>`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("XML missing %q\n%s", want, src)
		}
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.States) != 1 || parsed.States[0].Mask != "公事公办" || len(parsed.Arcs) != 1 || strings.Join(parsed.Arcs[0].Turns, ",") != "b1,b3" {
		t.Fatalf("parsed states/arcs = %+v / %+v", parsed.States, parsed.Arcs)
	}
	ch, _ := findCharacter(parsed, "lin")
	if ch.Want != "查清家变真相" || ch.Wound != "被父亲抛弃过" {
		t.Fatalf("parsed character core = %+v", ch)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
}
