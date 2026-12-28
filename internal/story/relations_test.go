package story

import (
	"strings"
	"testing"
)

func relationTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("关系", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "初遇"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "共患难"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "渡口", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b3", "role": "payoff", "summary": "托付"},
	)
}

func TestRelationOpsAndPOV(t *testing.T) {
	doc := relationTestDoc(t)
	next, _, err := Apply(doc, []Op{
		{"op": "add_relation", "from": "lin", "to": "mo", "kind": "对手", "stance": "不信任"},
		{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc2", "stance": "戒备但开始依赖"},
		{"op": "add_relation", "from": "lin", "to": "mo", "at": "b3", "stance": "托付"},
		{"op": "add_relation", "from": "mo", "to": "lin", "at": "sc1", "kind": "利用", "stance": "提防"},
	})
	if err != nil {
		t.Fatalf("add relations: %v", err)
	}
	if len(next.Relations) != 4 || next.Counts().Relations != 4 {
		t.Fatalf("relations = %+v counts=%+v", next.Relations, next.Counts())
	}
	// sc1: only the start-anchored entry applies.
	sc1, _ := BuildPOVContext(next, "sc1", "lin")
	if len(sc1.Relations) != 1 || sc1.Relations[0].To != "mo" || sc1.Relations[0].Kind != "对手" || sc1.Relations[0].Stance != "不信任" || sc1.Relations[0].At != "" {
		t.Fatalf("sc1 relations = %+v", sc1.Relations)
	}
	// sc2: the sc2 anchor wins.
	sc2, _ := BuildPOVContext(next, "sc2", "lin")
	if len(sc2.Relations) != 1 || sc2.Relations[0].Stance != "戒备但开始依赖" || sc2.Relations[0].At != "sc2" || sc2.Relations[0].Name != "莫" {
		t.Fatalf("sc2 relations = %+v", sc2.Relations)
	}
	// sc3: the beat anchor b3 wins (inclusive at the current scene).
	sc3, _ := BuildPOVContext(next, "sc3", "lin")
	if len(sc3.Relations) != 1 || sc3.Relations[0].Stance != "托付" || sc3.Relations[0].At != "b3" {
		t.Fatalf("sc3 relations = %+v", sc3.Relations)
	}
	// Reverse direction is a separate ledger.
	mo1, _ := BuildPOVContext(next, "sc1", "mo")
	if len(mo1.Relations) != 1 || mo1.Relations[0].To != "lin" || mo1.Relations[0].Kind != "利用" {
		t.Fatalf("mo relations = %+v", mo1.Relations)
	}

	// Rejections & validation.
	if _, _, err := Apply(next, []Op{{"op": "add_relation", "from": "lin", "to": "mo", "kind": "x"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate relation: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_relation", "from": "lin", "to": "lin", "kind": "x"}}); err == nil || !strings.Contains(err.Error(), "themselves") {
		t.Fatalf("self relation: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc9", "kind": "x"}}); err == nil || !strings.Contains(err.Error(), "not a scene or beat id") {
		t.Fatalf("bad at: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_relation", "from": "ghost", "to": "mo", "kind": "x"}}); err == nil || !strings.Contains(err.Error(), "unknown character") {
		t.Fatalf("unknown character: %v", err)
	}
	if _, _, err := Apply(next, []Op{{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc3"}}); err == nil || !strings.Contains(err.Error(), "needs kind or stance") {
		t.Fatalf("empty relation: %v", err)
	}

	// Update (clear stance, keep kind) and remove.
	up, _, err := Apply(next, []Op{
		{"op": "update_relation", "from": "lin", "to": "mo", "at": "sc2", "stance": "", "kind": "盟友"},
		{"op": "remove_relation", "from": "mo", "to": "lin", "at": "sc1"},
	})
	if err != nil {
		t.Fatalf("update/remove: %v", err)
	}
	if len(up.Relations) != 3 {
		t.Fatalf("relations after remove = %d", len(up.Relations))
	}
	sc2u, _ := BuildPOVContext(up, "sc2", "lin")
	if sc2u.Relations[0].Stance != "" || sc2u.Relations[0].Kind != "盟友" {
		t.Fatalf("updated relation = %+v", sc2u.Relations[0])
	}
	// Removing the start-anchored entry uses at="" (omitted).
	if _, _, err := Apply(next, []Op{{"op": "remove_relation", "from": "lin", "to": "mo"}}); err != nil {
		t.Fatalf("remove start relation: %v", err)
	}
}

func TestRelationChecks(t *testing.T) {
	doc := relationTestDoc(t)
	// Opening relation anchored later than the start is fine; a later change needs a cause.
	plain := New("t", FormScript)
	plain = mustApply(t, plain,
		Op{"op": "add_character", "id": "lin"},
		Op{"op": "add_character", "id": "mo"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "初遇"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "街", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "develop", "summary": "闲逛"},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "kind": "对手", "stance": "提防"},
	)
	if codes := issueCodes(Check(plain, "x")); codes["relation_without_cause"] != 0 {
		t.Fatalf("opening relation wrongly flagged: %+v", Check(plain, "x").Issues)
	}
	changed := mustApply(t, plain, Op{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc2", "kind": "盟友", "stance": "信任"})
	r := Check(changed, "x")
	if !r.OK || issueCodes(r)["relation_without_cause"] != 1 || r.Relations != 2 {
		t.Fatalf("expected relation_without_cause: ok=%v issues=%+v rel=%d", r.OK, r.Issues, r.Relations)
	}
	// A turn beat in the scene is a cause and clears the warning.
	fixed := mustApply(t, changed, Op{"op": "update_beat", "beat": "b2", "role": "turn"})
	if codes := issueCodes(Check(fixed, "x")); codes["relation_without_cause"] != 0 {
		t.Fatalf("turn beat should cause the relation change: %+v", Check(fixed, "x").Issues)
	}
	_ = doc
}

func TestRelationXMLRoundTrip(t *testing.T) {
	doc := relationTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_relation", "from": "lin", "to": "mo", "at": "sc2", "kind": "盟友 & <搭档>", "stance": "戒备但开始依赖"},
	)
	src := PrintXML(doc)
	want := `<relation from="lin" to="mo" at="sc2" kind="盟友 &amp; &lt;搭档&gt;" stance="戒备但开始依赖"/>`
	if !strings.Contains(src, want) {
		t.Fatalf("XML missing relation:\n%s", src)
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.Relations) != 1 {
		t.Fatalf("relations = %+v", parsed.Relations)
	}
	r := parsed.Relations[0]
	if r.From != "lin" || r.To != "mo" || r.At != "sc2" || r.Kind != "盟友 & <搭档>" || r.Stance != "戒备但开始依赖" {
		t.Fatalf("parsed relation = %+v", r)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
}

func TestSimulateArcTurns(t *testing.T) {
	doc := New("弧光重放", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_flag", "id": "gate"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "空转的转折"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "街", "timeOfDay": "DAY", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "payoff", "summary": "状态改变", "sets": []any{"gate"}},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "at": "b2", "kind": "盟友"},
		Op{"op": "add_state", "character": "lin", "at": "b2", "goal": "开始信任"},
		Op{"op": "add_scene", "id": "sc3", "intExt": "EXT", "location": "渡口", "timeOfDay": "DAWN", "pov": "lin", "characters": []any{"lin"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b3", "role": "turn", "summary": "记忆落点"},
		Op{"op": "add_memory", "character": "lin", "at": "b3", "text": "林记得那天的渡口"},
		Op{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "谁也不信", "to": "愿意托付", "turns": []any{"b1", "b2", "b3"}},
	)
	report := Simulate(doc)
	if len(report.Arcs) != 1 {
		t.Fatalf("arcs = %+v", report.Arcs)
	}
	arc := report.Arcs[0]
	if arc.ID != "lin-growth" || arc.Character != "lin" || arc.Total != 3 || arc.Changed != 2 || len(arc.Turns) != 3 {
		t.Fatalf("arc replay = %+v", arc)
	}
	if arc.Turns[0].Beat != "b1" || arc.Turns[0].Changed || len(arc.Turns[0].Reasons) != 0 {
		t.Fatalf("b1 turn = %+v", arc.Turns[0])
	}
	if !arc.Turns[1].Changed || strings.Join(arc.Turns[1].Reasons, ",") != "flag,state,relation" {
		t.Fatalf("b2 turn = %+v", arc.Turns[1])
	}
	if !arc.Turns[2].Changed || strings.Join(arc.Turns[2].Reasons, ",") != "memory" {
		t.Fatalf("b3 turn = %+v", arc.Turns[2])
	}
	// b1 is idle → warning in simulate and (via merge) in check.
	if simCodes(report)["arc_turn_idle"] != 1 || report.OK {
		// warnings don't fail OK; check separately
	}
	if simCodes(report)["arc_turn_idle"] != 1 {
		t.Fatalf("expected arc_turn_idle warning: %+v", report.Issues)
	}
	if !report.OK {
		t.Fatalf("arc_turn_idle should be a warning only: %+v", report.Issues)
	}
	cr := Check(doc, "x")
	if issueCodes(cr)["arc_turn_idle"] != 1 || !cr.OK {
		t.Fatalf("check merge of arc_turn_idle: ok=%v issues=%+v", cr.OK, cr.Issues)
	}
	for _, issue := range report.Issues {
		if issue.Code == "arc_turn_idle" && (issue.Beat != "b1" || issue.Scene != "sc1") {
			t.Fatalf("arc_turn_idle location = %+v", issue)
		}
	}
}
