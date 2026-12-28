package story

import (
	"strings"
	"testing"
)

func simCodes(report *SimulationReport) map[string]int {
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
	}
	return codes
}

func simulationTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("门", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_flag", "id": "intro", "desc": "开场", "initial": true},
		Op{"op": "add_flag", "id": "has_key", "desc": "拿到了钥匙"},
		Op{"op": "add_flag", "id": "door_open", "desc": "门已打开"},
		Op{"op": "add_flag", "id": "never", "desc": "没人设置的标志"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "门厅", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "setup", "summary": "找到钥匙", "sets": []any{"has_key"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b2", "role": "turn", "summary": "开门", "when": []any{"has_key"}, "sets": []any{"door_open"}},
		Op{"op": "add_scene", "id": "sc2", "intExt": "INT", "location": "门外", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b3", "role": "payoff", "summary": "门关上", "when": []any{"door_open"}, "clears": []any{"door_open"}},
	)
}

func TestSimulateBasic(t *testing.T) {
	doc := simulationTestDoc(t)
	report := Simulate(doc)
	if !report.OK || report.Flags != 4 || report.Beats != 3 || report.Reachable != 3 || report.Unreachable != 0 {
		t.Fatalf("report = %+v", report)
	}
	if strings.Join(report.Initial, ",") != "intro" {
		t.Fatalf("initial = %v", report.Initial)
	}
	if strings.Join(report.Final, ",") != "has_key,intro" {
		t.Fatalf("final = %v", report.Final)
	}
	if len(report.Steps) != 3 || !report.Steps[0].Met || strings.Join(report.Steps[0].Applied, ",") != "+has_key" ||
		strings.Join(report.Steps[1].Applied, ",") != "+door_open" || strings.Join(report.Steps[2].Applied, ",") != "-door_open" {
		t.Fatalf("steps = %+v", report.Steps)
	}
	// The unused flag is a warning only.
	if codes := simCodes(report); codes["flag_never_set"] != 1 {
		t.Fatalf("expected flag_never_set warning: %+v", report.Issues)
	}
	// story check carries the same simulation findings.
	check := Check(doc, "x")
	if !check.OK || issueCodes(check)["flag_never_set"] != 1 || check.Flags != 4 {
		t.Fatalf("check flags=%d ok=%v issues=%+v", check.Flags, check.OK, check.Issues)
	}
}

func TestSimulatePreconditionAndSkippedEffects(t *testing.T) {
	doc := simulationTestDoc(t)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "id": "ghost", "desc": "永假"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b4", "role": "develop", "summary": "打不开的节拍", "when": []any{"ghost"}, "sets": []any{"door_open"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b5", "role": "payoff", "summary": "依赖未生效效果", "when": []any{"door_open"}},
	)
	report := Simulate(doc)
	if report.OK || report.Beats != 5 || report.Reachable != 3 || report.Unreachable != 2 {
		t.Fatalf("report = %+v", report)
	}
	if codes := simCodes(report); codes["precondition_unmet"] != 2 {
		t.Fatalf("expected 2 precondition_unmet errors (b4 unmet, b5 depends on b4's skipped effect): %+v", report.Issues)
	}
	// b4's sets are not applied when its precondition fails: door_open stays cleared.
	if strings.Join(report.Final, ",") != "has_key,intro" {
		t.Fatalf("final = %v", report.Final)
	}
	steps := report.Steps
	if steps[3].Met || strings.Join(steps[3].Unmet, ",") != "ghost" || len(steps[3].Applied) != 0 {
		t.Fatalf("b4 step = %+v", steps[3])
	}
	if steps[4].Met || strings.Join(steps[4].Unmet, ",") != "door_open" {
		t.Fatalf("b5 step = %+v", steps[4])
	}
	check := Check(doc, "x")
	if check.OK || issueCodes(check)["precondition_unmet"] != 2 {
		t.Fatalf("check should report precondition_unmet: %+v", check.Issues)
	}
}

func TestSimulateQuestChainDeadlock(t *testing.T) {
	doc := New("任务", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "id": "step2", "desc": "第二阶段完成"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "EXT", "location": "客栈", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "q1", "role": "setup", "summary": "接取任务", "device": "builtin/quest-chain", "sets": []any{"step2"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "q2", "role": "payoff", "summary": "结算", "device": "builtin/quest-chain", "when": []any{"step2"}, "clears": []any{"step2"}},
	)
	// Simulate the deadlock by making the settlement depend on a flag that is
	// cleared before it (or never set): remove step2 from q1's sets.
	deadlock := mustApply(t, doc, Op{"op": "update_beat", "beat": "q1", "sets": []any{}})
	report := Simulate(deadlock)
	if report.OK {
		t.Fatalf("deadlock should fail: %+v", report)
	}
	codes := simCodes(report)
	if codes["quest_chain_deadlock"] != 1 || codes["precondition_unmet"] != 0 {
		t.Fatalf("expected quest_chain_deadlock (quest settlement beat): %+v", report.Issues)
	}
	check := Check(deadlock, "x")
	if check.OK || issueCodes(check)["quest_chain_deadlock"] != 1 {
		t.Fatalf("check should include quest_chain_deadlock: %+v", check.Issues)
	}
	// The healthy doc runs to completion.
	if healthy := Simulate(doc); !healthy.OK || healthy.Unreachable != 0 || strings.Join(healthy.Final, ",") != "" {
		t.Fatalf("healthy quest = %+v", healthy)
	}
}

func TestFlagOpsAndValidation(t *testing.T) {
	doc := New("t", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "desc": "自动 id"},
		Op{"op": "add_flag", "id": "k", "desc": "钥匙", "initial": false},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "屋", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "x", "sets": []any{"k"}},
	)
	if doc.Flags[0].ID != "fl1" {
		t.Fatalf("auto flag id = %q", doc.Flags[0].ID)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_flag", "id": "k"}}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate flag: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "update_beat", "beat": "b1", "when": []any{"nope"}}}); err == nil || !strings.Contains(err.Error(), "when references unknown flag") {
		t.Fatalf("unknown when flag: %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "remove_flag", "flag": "k"}}); err == nil || !strings.Contains(err.Error(), "referenced by beat") {
		t.Fatalf("remove referenced flag: %v", err)
	}
	step := mustApply(t, doc, Op{"op": "update_beat", "beat": "b1", "sets": []any{}})
	step = mustApply(t, step, Op{"op": "remove_flag", "flag": "k"})
	if len(step.Flags) != 1 {
		t.Fatalf("flags after remove = %+v", step.Flags)
	}
	updated := mustApply(t, step, Op{"op": "update_flag", "flag": "fl1", "desc": "改名", "initial": true})
	if updated.Flags[0].Desc != "改名" || !updated.Flags[0].Initial {
		t.Fatalf("updated flag = %+v", updated.Flags[0])
	}
}

func TestFlagsXMLRoundTrip(t *testing.T) {
	doc := New("门", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_flag", "id": "intro", "desc": "开场 & <开始>", "initial": true},
		Op{"op": "add_flag", "id": "has_key", "desc": "拿到钥匙"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "门厅", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开门", "when": []any{"intro"}, "sets": []any{"has_key"}, "clears": []any{"intro"}},
	)
	src := PrintXML(doc)
	for _, want := range []string{
		`<flag id="intro" desc="开场 &amp; &lt;开始&gt;" initial="true"/>`,
		`<flag id="has_key" desc="拿到钥匙"/>`,
		`<beat id="b1" role="turn" summary="开门" when="intro" sets="has_key" clears="intro"/>`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("XML missing %q\n%s", want, src)
		}
	}
	parsed, err := ParseDocumentXML([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.Flags) != 2 || parsed.Flags[0].Desc != "开场 & <开始>" || !parsed.Flags[0].Initial || parsed.Flags[1].Initial {
		t.Fatalf("flags = %+v", parsed.Flags)
	}
	b := parsed.Scenes[0].Beats[0]
	if strings.Join(b.When, ",") != "intro" || strings.Join(b.Sets, ",") != "has_key" || strings.Join(b.Clears, ",") != "intro" {
		t.Fatalf("beat flags = %+v", b)
	}
	if PrintXML(parsed) != src {
		t.Fatalf("round trip differs")
	}
	if report := Simulate(parsed); !report.OK || strings.Join(report.Final, ",") != "has_key" {
		t.Fatalf("simulate parsed = %+v", report)
	}
}
