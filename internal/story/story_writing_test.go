package story

import (
	"strings"
	"testing"
)

// writingDoc builds a two-scene document with scene cards, a dialogue with
// intent, a reveal and a knowledge anchor — the shape the writing loop uses.
func writingDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("闭环", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林", "goal": "查清真相", "voice": "冷硬"},
		Op{"op": "add_character", "id": "mo", "name": "莫", "voice": "圆滑"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:letter", "text": "信在莫手里"},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"lin", "mo"},
			"goal": "莫把信送到", "conflict": "林起疑", "outcome": "信被看到", "valueShift": "安全 → 暴露"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "hook", "summary": "信落在地上", "characters": []any{"lin", "mo"}},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "信从袖口滑落。", "reveals": []any{"fact:letter"}},
		Op{"op": "add_knowledge", "character": "mo", "fact": "fact:letter", "at": "b1", "via": "witnessed"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "storyTime": "片刻后", "pov": "lin", "characters": []any{"lin", "mo"},
			"goal": "林逼问真相", "conflict": "莫撒谎", "outcome": "林决定跟踪", "valueShift": "怀疑 → 确认", "notes": "雨声压住对白",
			"targetSeconds": 30},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "obstacle", "summary": "莫守口如瓶"},
		Op{"op": "add_block", "beat": "b2", "id": "l2", "kind": "dialogue", "character": "mo", "text": "我没什么好说的。", "intent": "把话题岔开，试探林知道多少"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:letter", "at": "b2", "via": "read"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "decision", "summary": "林决定跟上去"},
	)
}

func TestSceneSpineAndPacingFields(t *testing.T) {
	doc := writingDoc(t)
	// Spine is present on both scenes → no scene_spine_missing.
	report := Check(doc, "x")
	if codes := issueCodes(report); codes["scene_spine_missing"] != 0 {
		t.Fatalf("spine should be complete: %+v", report.Issues)
	}
	if report.Runtime == nil {
		t.Fatal("check report carries no runtime estimate")
	}
	// A scene without a scene card is warned (and check stays OK: warning only).
	bare := mustApply(t, doc, Op{"op": "update_scene", "scene": "sc2", "goal": "", "conflict": ""})
	r := Check(bare, "x")
	if !r.OK || issueCodes(r)["scene_spine_missing"] != 1 {
		t.Fatalf("expected one scene_spine_missing warning: ok=%v issues=%+v", r.OK, r.Issues)
	}
	for _, is := range r.Issues {
		if is.Code == "scene_spine_missing" && (is.Scene != "sc2" || !strings.Contains(is.Message, "missing goal, conflict") || strings.Contains(is.Message, "missing goal, conflict, outcome")) {
			t.Fatalf("spine issue = %+v", is)
		}
	}
	// update_scene completes the card again.
	fixed := mustApply(t, bare, Op{"op": "update_scene", "scene": "sc2", "goal": "林逼问真相", "conflict": "莫撒谎"})
	if codes := issueCodes(Check(fixed, "x")); codes["scene_spine_missing"] != 0 {
		t.Fatalf("scene card should be complete: %+v", Check(fixed, "x").Issues)
	}
	// Document-level targetSeconds goes through set_meta.
	targeted := mustApply(t, doc, Op{"op": "set_meta", "targetSeconds": 30})
	if targeted.TargetSeconds != 30 {
		t.Fatalf("targetSeconds = %v", targeted.TargetSeconds)
	}
	if _, _, err := Apply(doc, []Op{{"op": "set_meta", "targetSeconds": -1}}); err == nil || !strings.Contains(err.Error(), "targetSeconds") {
		t.Fatalf("negative targetSeconds: %v", err)
	}

	// XML round trip: scene card, targets and dialogue intent.
	src := PrintXML(targeted)
	for _, want := range []string{
		`<script version="1" name="闭环" form="script" revision="2" targetSeconds="30">`,
		`goal="莫把信送到" conflict="林起疑" outcome="信被看到" valueShift="安全 → 暴露"`,
		`targetSeconds="30"`,
		`intent="把话题岔开，试探林知道多少"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("XML missing %q\n%s", want, src)
		}
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.TargetSeconds != 30 || parsed.Scenes[1].TargetSeconds != 30 || parsed.Scenes[0].Goal != "莫把信送到" || parsed.Scenes[0].ValueShift != "安全 → 暴露" || parsed.Scenes[1].Notes != "雨声压住对白" {
		t.Fatalf("parsed spine = %+v / %+v", parsed.Scenes[0], parsed.Scenes[1])
	}
	if got := parsed.Scenes[1].Beats[0].Blocks[0].Intent; got != "把话题岔开，试探林知道多少" {
		t.Fatalf("parsed intent = %q", got)
	}
	if PrintXML(parsed) != src {
		t.Fatal("round trip differs")
	}
	// intent only applies to dialogue blocks.
	if _, _, err := Apply(doc, []Op{{"op": "add_block", "beat": "b2", "kind": "action", "text": "x", "intent": "nope"}}); err == nil || !strings.Contains(err.Error(), "intent applies only to kind=dialogue") {
		t.Fatalf("intent on action: %v", err)
	}
	badDoc := mustApply(t, doc, Op{"op": "add_block", "beat": "b3", "id": "bad", "kind": "action", "text": "t"})
	badDoc.Scenes[1].Beats[1].Blocks[0].Intent = "x"
	if err := badDoc.Validate(); err == nil || !strings.Contains(err.Error(), "intent only applies") {
		t.Fatalf("validation of intent on action block: %v", err)
	}
	// Changing a dialogue block's kind clears its intent.
	changed := mustApply(t, doc, Op{"op": "update_block", "block": "l2", "kind": "action"})
	if changed.Scenes[1].Beats[0].Blocks[0].Intent != "" {
		t.Fatalf("intent should clear when the block stops being dialogue: %+v", changed.Scenes[1].Beats[0].Blocks[0])
	}
}

func TestNewBeatRoles(t *testing.T) {
	doc := New("角色", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT",
			"goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "obstacle", "summary": "受阻"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "complication", "summary": "节外生枝"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b3", "role": "decision", "summary": "做出选择"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b4", "role": "reversal", "summary": "反转"},
	)
	report := Check(doc, "x")
	codes := issueCodes(report)
	if codes["beat_unknown_role"] != 0 {
		t.Fatalf("new roles should be known: %+v", report.Issues)
	}
	// reversal counts as a scene turn function: a scene whose only turn-like beat
	// is a reversal does not get scene_no_turn.
	revOnly := mustApply(t, doc,
		Op{"op": "update_beat", "beat": "b3", "role": "develop"},
		Op{"op": "update_beat", "beat": "b2", "role": "develop"},
		Op{"op": "update_beat", "beat": "b1", "role": "develop"},
	)
	if codes := issueCodes(Check(revOnly, "x")); codes["scene_no_turn"] != 0 {
		// b1/b2/b3 changed to develop, b4 is reversal: the scene has a turn function.
		t.Fatalf("reversal should count as a scene turn function: %+v", Check(revOnly, "x").Issues)
	}
	// An unknown role message lists the full vocabulary.
	bad := mustApply(t, doc, Op{"op": "update_beat", "beat": "b1", "role": "nope"})
	found := false
	for _, is := range Check(bad, "x").Issues {
		if is.Code == "beat_unknown_role" && strings.Contains(is.Message, "obstacle") && strings.Contains(is.Message, "reversal") && strings.Contains(is.Message, "decision") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unknown-role message should list the roles: %+v", Check(bad, "x").Issues)
	}
}

func TestPOVSceneCardCastAndLearns(t *testing.T) {
	doc := writingDoc(t)
	// Lin at sc2: the scene card, the cast with names, what is learned here and
	// what the audience already knows.
	ctx, err := BuildPOVContext(doc, "sc2", "")
	if err != nil {
		t.Fatal(err)
	}
	card := ctx.SceneCard
	if card == nil || card.ID != "sc2" || card.Location != "雨巷" || card.StoryTime != "片刻后" || card.Goal != "林逼问真相" || card.Conflict != "莫撒谎" || card.Outcome != "林决定跟踪" || card.ValueShift != "怀疑 → 确认" || card.Notes != "雨声压住对白" {
		t.Fatalf("scene card = %+v", card)
	}
	if len(card.Beats) != 2 || card.Beats[0].ID != "b2" || card.Beats[0].Role != "obstacle" || card.Beats[1].ID != "b3" {
		t.Fatalf("beats = %+v", card.Beats)
	}
	if len(ctx.Cast) != 1 || ctx.Cast[0].ID != "mo" || ctx.Cast[0].Name != "莫" || ctx.Cast[0].Voice != "圆滑" {
		t.Fatalf("cast = %+v", ctx.Cast)
	}
	// Lin learns fact:letter at b2 of this scene.
	if len(ctx.Learns) != 1 || ctx.Learns[0].Fact != "fact:letter" || ctx.Learns[0].LearnedAt != "b2" {
		t.Fatalf("learns = %+v", ctx.Learns)
	}
	// fact:betray is not known by the end of sc2 → red line.
	if len(ctx.Secrets) != 1 || ctx.Secrets[0].Fact != "fact:betray" || ctx.Secrets[0].Text != "莫家已叛变" {
		t.Fatalf("secrets = %+v", ctx.Secrets)
	}
	// Audience at sc2 opens with the public fact and the fact revealed at sc1/b1.
	if len(ctx.Audience) != 2 || ctx.Audience[0].Fact != "fact:rain" || ctx.Audience[0].At != "" || ctx.Audience[1].Fact != "fact:letter" || ctx.Audience[1].At != "b1" {
		t.Fatalf("audience = %+v", ctx.Audience)
	}
	// Irony: the audience knows fact:letter; lin does not know it at scene start (learns it at b2).
	if len(ctx.Irony) != 1 || ctx.Irony[0].Fact != "fact:letter" || ctx.Irony[0].At != "b1" {
		t.Fatalf("irony = %+v", ctx.Irony)
	}
	// Mo at sc1 (the scene that reveals it): nothing is in the audience yet and mo learns nothing here.
	mo1, err := BuildPOVContext(doc, "sc1", "mo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mo1.Audience) != 1 || mo1.Audience[0].Fact != "fact:rain" {
		t.Fatalf("sc1 audience = %+v", mo1.Audience)
	}
	if len(mo1.Irony) != 0 {
		t.Fatalf("sc1 irony should be empty: %+v", mo1.Irony)
	}
	if len(mo1.Learns) != 1 || mo1.Learns[0].Fact != "fact:letter" {
		t.Fatalf("mo learns = %+v", mo1.Learns)
	}
	if len(mo1.Cast) != 1 || mo1.Cast[0].ID != "lin" || mo1.Cast[0].Name != "林" {
		t.Fatalf("mo cast = %+v", mo1.Cast)
	}
	// The audience ledger follows reveals in discourse order.
	order := discourseOrder(doc)
	if got := audienceFactsAt(doc, [2]int{0, -1}); len(got) != 1 || got[0].Fact != "fact:rain" {
		t.Fatalf("audience at sc1 start = %+v", got)
	}
	if got := audienceFactsAt(doc, [2]int{0, 0}); len(got) != 2 || got[1].Fact != "fact:letter" {
		t.Fatalf("audience at b1 = %+v", got)
	}
	_ = order
}

func TestPacingReport(t *testing.T) {
	long := strings.Repeat("一", 60) // 60 chars of dialogue → 15 s (default 4 cps)
	doc := New("节奏", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "NIGHT",
			"goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "hook", "summary": "钩子"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": long},
	)
	// No targetSeconds → estimate only, no pacing issues.
	r0 := EstimateRuntime(doc)
	if r0.TotalSeconds != 15 || r0.Pages != 0.25 || len(r0.Issues) != 0 || r0.Scenes[0].Seconds != 15 {
		t.Fatalf("un-targeted runtime = %+v", r0)
	}
	// Target 15 s, deviation 0 → clean; opening and ending hook present (same scene).
	onTarget := mustApply(t, doc, Op{"op": "set_meta", "targetSeconds": 15})
	r1 := EstimateRuntime(onTarget)
	if len(r1.Issues) != 0 {
		t.Fatalf("on-target issues = %+v", r1.Issues)
	}
	// Target 10 s → 15 s is 50% over → episode_runtime.
	over := mustApply(t, doc, Op{"op": "set_meta", "targetSeconds": 10})
	codes := simCodes(&SimulationReport{Issues: EstimateRuntime(over).Issues})
	if codes["episode_runtime"] != 1 {
		t.Fatalf("expected episode_runtime: %+v", EstimateRuntime(over).Issues)
	}
	// A scene target of 5 s → 15 s > 5*1.25 → scene_over_target.
	sceneTarget := mustApply(t, onTarget, Op{"op": "update_scene", "scene": "sc1", "targetSeconds": 5})
	rt := EstimateRuntime(sceneTarget)
	codes = simCodes(&SimulationReport{Issues: rt.Issues})
	if codes["scene_over_target"] != 1 {
		t.Fatalf("expected scene_over_target: %+v", rt.Issues)
	}
	// Opening / ending hook checks: a second scene that is not a hook beat ends the episode flat.
	twoScenes := mustApply(t, onTarget,
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "街", "timeOfDay": "DAY", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "收尾"},
	)
	rt = EstimateRuntime(twoScenes)
	codes = simCodes(&SimulationReport{Issues: rt.Issues})
	if codes["ending_hook_missing"] != 1 || codes["opening_hook_missing"] != 0 {
		t.Fatalf("expected ending_hook_missing only: %+v", rt.Issues)
	}
	// Opening hook missing: first scene has no hook beat (and the last one is a hook).
	noOpen := mustApply(t, twoScenes,
		Op{"op": "update_beat", "beat": "b1", "role": "turn"},
		Op{"op": "update_beat", "beat": "b2", "role": "cliffhanger"},
	)
	rt = EstimateRuntime(noOpen)
	codes = simCodes(&SimulationReport{Issues: rt.Issues})
	if codes["opening_hook_missing"] != 1 || codes["ending_hook_missing"] != 0 {
		t.Fatalf("expected opening_hook_missing only: %+v", rt.Issues)
	}
	// Check merges the pacing issues and exposes the runtime report.
	cr := Check(noOpen, "x")
	if cr.Runtime == nil || issueCodes(cr)["opening_hook_missing"] != 1 || !cr.OK {
		t.Fatalf("check should carry the runtime report and the pacing issue: ok=%v issues=%+v", cr.OK, cr.Issues)
	}
	// Shot durations count as written; prose/action use the reading speed.
	shotDoc := mustApply(t, doc,
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "develop", "summary": "镜头"},
		Op{"op": "add_block", "beat": "b2", "id": "s1", "kind": "shot", "text": "雨落在瓦上。", "framing": "特写", "durationSec": 3.5},
	)
	if rt := EstimateRuntime(shotDoc); rt.TotalSeconds <= 15+3.5-0.001 {
		t.Fatalf("shot duration should add to the estimate: %+v", rt)
	}
}
