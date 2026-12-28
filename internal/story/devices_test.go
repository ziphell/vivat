package story

import (
	"strings"
	"testing"
)

func TestDeviceCatalog(t *testing.T) {
	list := Devices()
	if len(list) < 8 {
		t.Fatalf("catalog has only %d devices", len(list))
	}
	seen := map[string]bool{}
	for _, d := range list {
		if !strings.HasPrefix(d.ID, "builtin/") || d.Version <= 0 || d.Category == "" || d.Label == "" || d.Guidance == "" {
			t.Fatalf("incomplete device manifest: %+v", d)
		}
		if seen[d.ID] {
			t.Fatalf("duplicate device id %s", d.ID)
		}
		seen[d.ID] = true
		paramKeys := map[string]bool{}
		for _, p := range d.Params {
			if p.Key == "" || paramKeys[p.Key] {
				t.Fatalf("device %s: bad param %+v", d.ID, p)
			}
			paramKeys[p.Key] = true
		}
		beatKeys := map[string]bool{}
		for _, b := range d.Beats {
			if b.Key == "" || beatKeys[b.Key] {
				t.Fatalf("device %s: bad beat %+v", d.ID, b)
			}
			if b.Role != "" && !KnownRoles[b.Role] {
				t.Fatalf("device %s: beat %s has unknown role %q", d.ID, b.Key, b.Role)
			}
			beatKeys[b.Key] = true
		}
		for _, b := range d.Beats {
			if b.PayoffKey != "" && !beatKeys[b.PayoffKey] {
				t.Fatalf("device %s: beat %s pays off unknown key %q", d.ID, b.Key, b.PayoffKey)
			}
		}
	}
	// Bare names resolve to builtin/ ids.
	dev, ok := DeviceByID("foreshadow")
	if !ok || dev.ID != "builtin/foreshadow" || dev.Label != "伏笔" {
		t.Fatalf("foreshadow lookup = %+v %v", dev, ok)
	}
	if _, ok := DeviceByID("builtin/quest-chain"); !ok {
		t.Fatal("quest-chain missing from catalog")
	}
	if _, ok := DeviceByID("nope"); ok {
		t.Fatal("unknown device should not resolve")
	}
}

func deviceScene(t *testing.T) *Document {
	t.Helper()
	doc := New("t", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "开场"},
	)
}

func TestDeviceOpsInstantiate(t *testing.T) {
	doc := deviceScene(t)
	ops, err := DeviceOps(doc, "sc1", "foreshadow", map[string]any{"subject": "密信"})
	if err != nil {
		t.Fatalf("device ops: %v", err)
	}
	if len(ops) != 2 {
		t.Fatalf("ops = %d", len(ops))
	}
	next, _, err := Apply(doc, ops)
	if err != nil {
		t.Fatalf("apply instantiate: %v", err)
	}
	beats := next.Scenes[0].Beats
	if len(beats) != 3 {
		t.Fatalf("beats = %+v", beats)
	}
	setup, payoff := beats[1], beats[2]
	if setup.ID != "foreshadow-1" || payoff.ID != "foreshadow-2" {
		t.Fatalf("generated ids = %s / %s", setup.ID, payoff.ID)
	}
	if setup.Role != RoleSetup || setup.Device != "builtin/foreshadow" || setup.Payoff != "foreshadow-2" {
		t.Fatalf("setup beat = %+v", setup)
	}
	if !strings.Contains(setup.Summary, "密信") || payoff.Role != RolePayoff || payoff.Device != "" {
		t.Fatalf("payoff/summary = %+v / %+v", setup.Summary, payoff)
	}
	if report := Check(next, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("instantiated foreshadow issues = %+v", report.Issues)
	}

	// A second instantiation in the same scene does not collide with existing ids.
	ops2, err := DeviceOps(next, "sc1", "builtin/foreshadow", nil)
	if err != nil {
		t.Fatal(err)
	}
	next2, _, err := Apply(next, ops2)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if got := next2.Scenes[0].Beats[len(next2.Scenes[0].Beats)-2].ID; got != "foreshadow-3" {
		t.Fatalf("second generated id = %s", got)
	}
	if report := Check(next2, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("second instantiation issues = %+v", report.Issues)
	}

	// Unknown device / param errors.
	if _, err := DeviceOps(doc, "sc1", "nope", nil); err == nil || !strings.Contains(err.Error(), "unknown device") {
		t.Fatalf("unknown device error = %v", err)
	}
	if _, err := DeviceOps(doc, "sc1", "foreshadow", map[string]any{"bad": "x"}); err == nil || !strings.Contains(err.Error(), "unknown param") {
		t.Fatalf("unknown param error = %v", err)
	}
	if _, err := DeviceOps(doc, "sc404", "reveal", nil); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene error = %v", err)
	}
}

func TestQuestChainInstantiate(t *testing.T) {
	doc := deviceScene(t)
	if _, err := DeviceOps(doc, "sc1", "quest-chain", map[string]any{"stages": "1"}); err == nil || !strings.Contains(err.Error(), "stages") {
		t.Fatalf("stages bound error = %v", err)
	}
	ops, err := DeviceOps(doc, "sc1", "quest-chain", map[string]any{"stages": "4", "subject": "寻药"})
	if err != nil {
		t.Fatalf("quest ops: %v", err)
	}
	if len(ops) != 4 {
		t.Fatalf("quest ops = %d", len(ops))
	}
	next, _, err := Apply(doc, ops)
	if err != nil {
		t.Fatalf("quest apply: %v", err)
	}
	beats := next.Scenes[0].Beats
	quest := beats[1:]
	if len(quest) != 4 {
		t.Fatalf("quest beats = %d", len(quest))
	}
	roles := []string{quest[0].Role, quest[1].Role, quest[2].Role, quest[3].Role}
	if strings.Join(roles, ",") != "setup,develop,develop,payoff" {
		t.Fatalf("quest roles = %v", roles)
	}
	for i, b := range quest {
		if b.ID != []string{"quest-chain-1", "quest-chain-2", "quest-chain-3", "quest-chain-4"}[i] {
			t.Fatalf("quest ids = %+v", quest)
		}
		if b.Device != "builtin/quest-chain" || len(b.Tags) == 0 || b.Tags[0] != "quest" || !strings.Contains(b.Summary, "寻药") {
			t.Fatalf("quest beat = %+v", quest[i])
		}
	}
	if report := Check(next, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("quest chain check issues = %+v", report.Issues)
	}
}

func TestDeviceChecks(t *testing.T) {
	t.Run("unknown device", func(t *testing.T) {
		doc := deviceScene(t)
		doc = mustApply(t, doc, Op{"op": "add_beat", "scene": "sc1", "id": "bx", "role": "develop", "summary": "x", "device": "mystery"})
		report := Check(doc, "x")
		if codes := issueCodes(report); codes["beat_unknown_device"] != 1 {
			t.Fatalf("expected beat_unknown_device warning: %+v", report.Issues)
		}
		if !report.OK {
			t.Fatal("unknown device is a warning only")
		}
	})

	t.Run("reveal device without recorded reveals", func(t *testing.T) {
		doc := deviceScene(t)
		ops, _ := DeviceOps(doc, "sc1", "reveal", map[string]any{"fact": "真凶"})
		doc = mustApply(t, doc, ops...)
		report := Check(doc, "x")
		if codes := issueCodes(report); codes["device_reveal_unrecorded"] != 1 {
			t.Fatalf("expected device_reveal_unrecorded warning: %+v", report.Issues)
		}
		// Recording the revealed fact clears the warning.
		doc = mustApply(t, doc,
			Op{"op": "add_fact", "id": "fact:culprit", "text": "真凶是莫", "public": true},
			Op{"op": "add_block", "beat": "reveal-1", "id": "rb1", "kind": "action", "text": "真相大白。", "reveals": []any{"fact:culprit"}},
		)
		if report := Check(doc, "x"); issueCodes(report)["device_reveal_unrecorded"] != 0 {
			t.Fatalf("recorded reveals should clear the warning: %+v", report.Issues)
		}
	})

	t.Run("quest chain completeness", func(t *testing.T) {
		doc := deviceScene(t)
		one := mustApply(t, doc, Op{"op": "add_beat", "scene": "sc1", "id": "q1", "role": "setup", "summary": "接取", "device": "builtin/quest-chain"})
		if issueCodes(Check(one, "x"))["quest_chain_incomplete"] != 1 {
			t.Fatalf("expected quest_chain_incomplete: %+v", Check(one, "x").Issues)
		}
		two := mustApply(t, one, Op{"op": "add_beat", "scene": "sc1", "id": "q2", "role": "develop", "summary": "推进", "device": "builtin/quest-chain"})
		if issueCodes(Check(two, "x"))["quest_chain_unresolved"] != 1 {
			t.Fatalf("expected quest_chain_unresolved: %+v", Check(two, "x").Issues)
		}
		settled := mustApply(t, two, Op{"op": "add_beat", "scene": "sc1", "id": "q3", "role": "payoff", "summary": "结算", "device": "builtin/quest-chain"})
		codes := issueCodes(Check(settled, "x"))
		if codes["quest_chain_incomplete"] != 0 || codes["quest_chain_unresolved"] != 0 {
			t.Fatalf("settled quest chain flagged: %+v", Check(settled, "x").Issues)
		}
	})
}
