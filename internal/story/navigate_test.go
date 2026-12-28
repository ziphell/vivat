package story

import (
	"strings"
	"testing"
)

func TestOutline(t *testing.T) {
	doc := writingDoc(t)
	res, err := BuildOutline(doc, OutlineOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalScenes != 2 || res.Returned != 2 || res.Truncated || res.From != 1 || res.Counts.Scenes != 2 {
		t.Fatalf("outline = %+v", res)
	}
	if len(res.Characters) != 2 || res.Characters[0].ID != "lin" || res.Characters[0].Name != "林" {
		t.Fatalf("characters = %+v", res.Characters)
	}
	s1 := res.Scenes[0]
	if s1.Index != 1 || s1.ID != "sc1" || s1.POV != "mo" || s1.Goal != "莫把信送到" || s1.ValueShift != "安全 → 暴露" || s1.Beats != 1 || s1.Blocks != 1 || len(s1.BeatList) != 0 {
		t.Fatalf("scene 1 = %+v", s1)
	}
	if !strings.Contains(s1.Heading, "茶楼") {
		t.Fatalf("heading = %q", s1.Heading)
	}
	// depth=beat lists beats with id/role/summary/block count
	beats, err := BuildOutline(doc, OutlineOptions{Depth: "beat"})
	if err != nil {
		t.Fatal(err)
	}
	sc2 := beats.Scenes[1]
	if len(sc2.BeatList) != 2 || sc2.BeatList[0].ID != "b2" || sc2.BeatList[0].Role != "obstacle" || sc2.BeatList[0].Blocks != 1 || sc2.BeatList[1].ID != "b3" {
		t.Fatalf("sc2 beats = %+v", sc2.BeatList)
	}
	// scene filter accepts a scene id or a beat id
	one, err := BuildOutline(doc, OutlineOptions{Scene: "b2"})
	if err != nil || one.Returned != 1 || one.Scenes[0].ID != "sc2" || one.Truncated {
		t.Fatalf("scene filter = %+v %v", one, err)
	}
	// windowing: from/limit with nextFrom
	win, err := BuildOutline(doc, OutlineOptions{From: 1, Limit: 1})
	if err != nil || win.Returned != 1 || !win.Truncated || win.NextFrom != 2 {
		t.Fatalf("window = %+v %v", win, err)
	}
	tail, err := BuildOutline(doc, OutlineOptions{From: 2, Limit: 1})
	if err != nil || tail.Returned != 1 || tail.Scenes[0].ID != "sc2" || tail.Truncated {
		t.Fatalf("tail = %+v %v", tail, err)
	}
	past, err := BuildOutline(doc, OutlineOptions{From: 99})
	if err != nil || past.Returned != 0 || past.Truncated {
		t.Fatalf("past end = %+v %v", past, err)
	}
	if _, err := BuildOutline(doc, OutlineOptions{Depth: "nope"}); err == nil || !strings.Contains(err.Error(), "depth") {
		t.Fatalf("bad depth: %v", err)
	}
	if _, err := BuildOutline(doc, OutlineOptions{Scene: "nope"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene: %v", err)
	}
}

func TestRead(t *testing.T) {
	doc := writingDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "id": "has_key", "desc": "拿到钥匙", "initial": true},
		Op{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "闭", "to": "开", "need": "学会信任", "turns": []any{"b2"}},
	)
	sc, err := Read(doc, "sc2")
	if err != nil || sc.Kind != "scene" || sc.Scene == nil || len(sc.Scene.Beats) != 2 || sc.Scene.Goal != "林逼问真相" {
		t.Fatalf("read scene = %+v %v", sc, err)
	}
	beat, err := Read(doc, "b3")
	if err != nil || beat.Kind != "beat" || beat.Beat == nil || beat.SceneCard == nil || beat.SceneCard.ID != "sc2" || beat.PrevBeat != "b2" || beat.NextBeat != "" {
		t.Fatalf("read beat = %+v %v", beat, err)
	}
	blk, err := Read(doc, "l2")
	if err != nil || blk.Kind != "block" || blk.Block == nil || blk.Block.Intent == "" || blk.Beat == nil || blk.Beat.ID != "b2" || blk.SceneCard == nil || blk.SceneCard.ID != "sc2" || blk.PrevBlock != "" || blk.NextBlock != "" {
		t.Fatalf("read block = %+v %v", blk, err)
	}
	ch, err := Read(doc, "lin")
	if err != nil || ch.Kind != "character" || ch.Character == nil || ch.Character.Name != "林" || ch.Character.Voice != "冷硬" {
		t.Fatalf("read character = %+v %v", ch, err)
	}
	fact, err := Read(doc, "fact:betray")
	if err != nil || fact.Kind != "fact" || fact.Fact == nil || fact.Fact.Text != "莫家已叛变" {
		t.Fatalf("read fact = %+v %v", fact, err)
	}
	flag, err := Read(doc, "has_key")
	if err != nil || flag.Kind != "flag" || flag.Flag == nil || !flag.Flag.Initial {
		t.Fatalf("read flag = %+v %v", flag, err)
	}
	arc, err := Read(doc, "lin-growth")
	if err != nil || arc.Kind != "arc" || arc.Arc == nil || strings.Join(arc.Arc.Turns, ",") != "b2" {
		t.Fatalf("read arc = %+v %v", arc, err)
	}
	if _, err := Read(doc, "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestGrep(t *testing.T) {
	doc := writingDoc(t)
	// block intent
	res, err := Grep(doc, GrepOptions{Pattern: "岔开"})
	if err != nil || res.Total != 1 || res.Matches[0].Kind != "block" || res.Matches[0].Field != "intent" || res.Matches[0].Block != "l2" || res.Matches[0].Scene != "sc2" || res.Matches[0].Beat != "b2" {
		t.Fatalf("intent grep = %+v %v", res, err)
	}
	// scene field + fact + character field matches
	if r, _ := Grep(doc, GrepOptions{Pattern: "茶楼"}); r.Total != 1 || r.Matches[0].Kind != "scene" || r.Matches[0].Field != "location" {
		t.Fatalf("location grep = %+v", r)
	}
	if r, _ := Grep(doc, GrepOptions{Pattern: "莫家已叛变"}); r.Total != 1 || r.Matches[0].Kind != "fact" {
		t.Fatalf("fact grep = %+v", r)
	}
	if r, _ := Grep(doc, GrepOptions{Pattern: "圆滑"}); r.Total != 1 || r.Matches[0].Kind != "character" || r.Matches[0].Field != "voice" {
		t.Fatalf("character grep = %+v", r)
	}
	// scene filter restricts to that scene's scene/beat/block text
	inSc1, err := Grep(doc, GrepOptions{Pattern: "林", Scene: "sc1"})
	if err != nil || inSc1.Total == 0 {
		t.Fatalf("scene grep = %+v %v", inSc1, err)
	}
	for _, m := range inSc1.Matches {
		if m.Scene != "sc1" {
			t.Fatalf("scene filter leaked: %+v", m)
		}
	}
	// limit + truncated, snippet keeps the match
	lim, err := Grep(doc, GrepOptions{Pattern: "信", Limit: 1})
	if err != nil || lim.Returned != 1 || lim.Total <= 1 || !lim.Truncated {
		t.Fatalf("limit grep = %+v %v", lim, err)
	}
	if _, err := Grep(doc, GrepOptions{Pattern: "   "}); err == nil {
		t.Fatal("empty pattern should fail")
	}
	// case sensitivity
	d2 := New("case", FormScript)
	d2 = mustApply(t, d2, Op{"op": "add_character", "id": "alice", "name": "Alice"})
	ci, _ := Grep(d2, GrepOptions{Pattern: "alice"})
	cs, _ := Grep(d2, GrepOptions{Pattern: "alice", CaseSensitive: true})
	cs2, _ := Grep(d2, GrepOptions{Pattern: "Alice", CaseSensitive: true})
	if ci.Total != 1 || cs.Total != 0 || cs2.Total != 1 {
		t.Fatalf("case grep = %+v / %+v / %+v", ci, cs, cs2)
	}
	// what filter restricts to one kind
	blk, err := Grep(doc, GrepOptions{Pattern: "林", What: "block"})
	if err != nil || blk.Total == 0 {
		t.Fatalf("what grep = %+v %v", blk, err)
	}
	for _, m := range blk.Matches {
		if m.Kind != "block" {
			t.Fatalf("what filter leaked: %+v", m)
		}
	}
	if _, err := Grep(doc, GrepOptions{Pattern: "林", What: "nope"}); err == nil || !strings.Contains(err.Error(), "unknown what") {
		t.Fatalf("unknown what: %v", err)
	}
}

// Refs list ledger entries in discourse order (scene, beat), not in the order
// they happen to sit in the ledger lists.
func TestBuildRefsDiscourseOrder(t *testing.T) {
	doc := New("序", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_fact", "id": "f1", "text": "一"},
		Op{"op": "add_fact", "id": "f2", "text": "二"},
		Op{"op": "add_fact", "id": "f3", "text": "三"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "a"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "街", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "b"},
		// ledger order: sc2, sc1, b1 — discourse order: sc1 (scene anchor), b1, sc2.
		Op{"op": "add_knowledge", "character": "lin", "fact": "f1", "at": "sc2", "via": "told"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "f2", "at": "sc1", "via": "told"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "f3", "at": "b1", "via": "told"},
		Op{"op": "add_memory", "character": "lin", "at": "sc2", "text": "后来的记忆"},
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "早先的记忆"},
	)
	ch, err := BuildRefs(doc, "lin")
	if err != nil {
		t.Fatal(err)
	}
	var know, mem []string
	for _, r := range ch.Refs {
		switch r.Kind {
		case "knowledge":
			know = append(know, r.Detail)
		case "memory":
			mem = append(mem, r.Detail)
		}
	}
	if got := strings.Join(know, " | "); got != "f2 · told | f3 · told | f1 · told" {
		t.Fatalf("knowledge order = %s", got)
	}
	if got := strings.Join(mem, " | "); got != "早先的记忆 | 后来的记忆" {
		t.Fatalf("memory order = %s", got)
	}
}

func TestBuildRefs(t *testing.T) {
	doc := writingDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "id": "has_key", "desc": "拿到钥匙"},
		Op{"op": "add_state", "character": "lin", "at": "sc1", "goal": "查清真相"},
		Op{"op": "add_relation", "from": "lin", "to": "mo", "kind": "盟友"},
		Op{"op": "add_memory", "character": "lin", "at": "b1", "text": "林记得那封信"},
		Op{"op": "add_arc", "id": "lin-growth", "character": "lin", "from": "闭", "to": "开", "turns": []any{"b2"}},
		Op{"op": "update_beat", "beat": "b3", "sets": []any{"has_key"}, "when": []any{"has_key"}},
		Op{"op": "update_beat", "beat": "b1", "payoff": "b3"},
	)
	fact, err := BuildRefs(doc, "fact:letter")
	if err != nil || fact.Kind != "fact" {
		t.Fatalf("fact refs = %+v %v", fact, err)
	}
	if fact.Counts["knowledge"] != 2 || fact.Counts["reveals"] != 1 {
		t.Fatalf("fact ref counts = %+v (%+v)", fact.Counts, fact.Refs)
	}
	ch, err := BuildRefs(doc, "lin")
	if err != nil || ch.Kind != "character" {
		t.Fatalf("character refs = %+v %v", ch, err)
	}
	for _, want := range []string{"cast", "pov", "beatCast", "knowledge", "state", "relation", "memory", "arc"} {
		if ch.Counts[want] == 0 {
			t.Errorf("character refs missing kind %q: %+v", want, ch.Counts)
		}
	}
	flag, err := BuildRefs(doc, "has_key")
	if err != nil || flag.Kind != "flag" || flag.Counts["sets"] != 1 || flag.Counts["when"] != 1 {
		t.Fatalf("flag refs = %+v %v", flag, err)
	}
	beat, err := BuildRefs(doc, "b3")
	if err != nil || beat.Kind != "beat" || beat.Counts["payoffBy"] != 1 {
		t.Fatalf("beat refs = %+v %v", beat, err)
	}
	b2, err := BuildRefs(doc, "b2")
	if err != nil || b2.Counts["arcTurn"] != 1 || b2.Counts["knowledge"] != 1 {
		t.Fatalf("b2 refs = %+v %v", b2, err)
	}
	sc, err := BuildRefs(doc, "sc1")
	if err != nil || sc.Kind != "scene" || sc.Counts["state"] != 1 {
		t.Fatalf("scene refs = %+v %v", sc, err)
	}
	if _, err := BuildRefs(doc, "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown refs: %v", err)
	}
}
