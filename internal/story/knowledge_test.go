package story

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func knowledgeDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("雨夜", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林", "goal": "查清真相", "voice": "冷硬"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "林撞见密信"},
		Op{"op": "add_block", "beat": "b1", "id": "l1", "kind": "dialogue", "character": "lin", "text": "谁？"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"}},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "莫盘算"},
		Op{"op": "add_block", "beat": "b2", "id": "a2", "kind": "action", "text": "莫走进雨夜。", "mentions": []any{"fact:rain"}},
		Op{"op": "add_scene", "id": "sc3", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc3", "id": "b3", "role": "turn", "summary": "林试探莫"},
		Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1", "via": "witnessed"},
	)
}

func knowsIDs(ctx *POVContext) []string {
	ids := make([]string, 0, len(ctx.Knows))
	for _, kf := range ctx.Knows {
		ids = append(ids, kf.Fact)
	}
	return ids
}

func TestPOVContextFiltersUnknownFacts(t *testing.T) {
	doc := knowledgeDoc(t)

	// Lin knows the public fact and the secret from sc1 onward.
	lin, err := BuildPOVContext(doc, "sc1", "")
	if err != nil {
		t.Fatal(err)
	}
	if lin.Character != "lin" || lin.Name != "林" || lin.Goal != "查清真相" || lin.Voice != "冷硬" {
		t.Fatalf("lin sheet = %+v", lin)
	}
	if got := strings.Join(knowsIDs(lin), ","); got != "fact:rain,fact:betray" {
		t.Fatalf("lin knows = %s", got)
	}
	if len(lin.Present) != 2 {
		t.Fatalf("lin present = %v", lin.Present)
	}

	// Mo does not know the secret at sc2: it must not leak into the packet.
	mo, err := BuildPOVContext(doc, "sc2", "")
	if err != nil {
		t.Fatal(err)
	}
	if mo.Character != "mo" {
		t.Fatalf("mo character = %s", mo.Character)
	}
	if got := strings.Join(knowsIDs(mo), ","); got != "fact:rain" {
		t.Fatalf("mo knows = %s", got)
	}
	// The fact is not among what mo knows; it is listed only as a red line (secrets).
	for _, kf := range mo.Knows {
		if kf.Fact == "fact:betray" {
			t.Fatalf("unknown fact listed as known: %+v", mo.Knows)
		}
	}
	if len(mo.Secrets) != 1 || mo.Secrets[0].Fact != "fact:betray" || mo.Secrets[0].Text != "莫家已叛变" {
		t.Fatalf("mo secrets = %+v", mo.Secrets)
	}
	knowsRaw, _ := json.Marshal(mo.Knows)
	if strings.Contains(string(knowsRaw), "莫家已叛变") {
		t.Fatalf("unknown fact leaked into mo's knows: %s", knowsRaw)
	}

	// A beat id resolves to its containing scene; an explicit character works.
	byBeat, err := BuildPOVContext(doc, "b3", "")
	if err != nil {
		t.Fatal(err)
	}
	if byBeat.Scene != "sc3" || byBeat.Character != "lin" || len(byBeat.Knows) != 2 {
		t.Fatalf("beat lookup = %+v", byBeat)
	}
	linAtMoScene, err := BuildPOVContext(doc, "sc2", "lin")
	if err != nil {
		t.Fatal(err)
	}
	if linAtMoScene.Character != "lin" || len(linAtMoScene.Knows) != 2 {
		t.Fatalf("explicit character = %+v", linAtMoScene)
	}

	if _, err := BuildPOVContext(doc, "sc404", ""); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown scene error = %v", err)
	}
	noPOV := mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc9", "intExt": "INT", "location": "空房", "timeOfDay": "DAY"},
		Op{"op": "add_beat", "scene": "sc9", "id": "b9", "role": "turn", "summary": "空场"},
	)
	if _, err := BuildPOVContext(noPOV, "sc9", ""); err == nil || !strings.Contains(err.Error(), "has no pov") {
		t.Fatalf("no pov error = %v", err)
	}
}

func TestKnowledgeTimingAndBelief(t *testing.T) {
	doc := knowledgeDoc(t)
	// Mo learns the secret at sc3 — too late for sc2.
	doc = mustApply(t, doc, Op{"op": "add_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc3", "via": "toldBy:lin", "belief": "莫家还没叛变"})
	mo2, err := BuildPOVContext(doc, "sc2", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(mo2.Knows) != 1 {
		t.Fatalf("mo at sc2 should not know the secret yet: %+v", mo2.Knows)
	}
	mo3, err := BuildPOVContext(doc, "sc3", "mo")
	if err != nil {
		t.Fatal(err)
	}
	if len(mo3.Knows) != 2 {
		t.Fatalf("mo at sc3 knows = %+v", mo3.Knows)
	}
	kf := mo3.Knows[1]
	if kf.Fact != "fact:betray" || kf.Text != "莫家已叛变" || kf.Belief != "莫家还没叛变" || kf.Via != "toldBy:lin" || kf.LearnedAt != "sc3" {
		t.Fatalf("mo belief = %+v", kf)
	}
	// Updating the belief clears it when set to "".
	doc = mustApply(t, doc, Op{"op": "update_knowledge", "character": "mo", "fact": "fact:betray", "belief": ""})
	mo3b, _ := BuildPOVContext(doc, "sc3", "mo")
	if mo3b.Knows[1].Belief != "" {
		t.Fatalf("belief should be cleared: %+v", mo3b.Knows[1])
	}
}

func TestKnowledgeLeakRules(t *testing.T) {
	doc := knowledgeDoc(t)
	// Clean baseline.
	if report := Check(doc, "x"); !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("baseline issues = %+v", report.Issues)
	}

	// Mo's POV scene mentions the betrayal she does not know yet → error.
	leak := mustApply(t, doc, Op{"op": "update_block", "block": "a2", "mentions": []any{"fact:rain", "fact:betray"}})
	report := Check(leak, "x")
	codes := issueCodes(report)
	if report.OK || codes["knowledge_leak"] != 1 {
		t.Fatalf("expected knowledge_leak, got %+v", report.Issues)
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "knowledge_leak" && strings.Contains(issue.Message, "mo") && issue.Block == "a2" && issue.Scene == "sc2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("knowledge_leak message missing details: %+v", report.Issues)
	}

	// Learning it in sc3 is still too late for sc2.
	late := mustApply(t, leak, Op{"op": "add_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc3"})
	if issueCodes(Check(late, "x"))["knowledge_leak"] != 1 {
		t.Fatalf("sc3 knowledge must not clear a sc2 leak")
	}
	// Learning it at sc2 clears the leak (re-anchor: remove + add in one batch).
	inTime := mustApply(t, late,
		Op{"op": "remove_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc3"},
		Op{"op": "add_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc2"},
	)
	if report := Check(inTime, "x"); !report.OK || issueCodes(report)["knowledge_leak"] != 0 {
		t.Fatalf("in-time knowledge should clear the leak: %+v", report.Issues)
	}

	// A dialogue speaker is checked through their own knowledge, not the POV's.
	// In sc1 Lin (POV) knows the secret but Mo does not; Mo must not say it.
	speakerLeak := mustApply(t, doc,
		Op{"op": "add_block", "beat": "b1", "id": "l9", "kind": "dialogue", "character": "mo", "text": "你们家完了", "mentions": []any{"fact:betray"}},
	)
	report2 := Check(speakerLeak, "x")
	if report2.OK || issueCodes(report2)["knowledge_leak"] != 1 {
		t.Fatalf("expected speaker knowledge_leak: %+v", report2.Issues)
	}
	for _, issue := range report2.Issues {
		if issue.Code == "knowledge_leak" && !strings.Contains(issue.Message, "mo") {
			t.Fatalf("speaker leak should name mo: %+v", issue)
		}
	}
}

func TestRevealAndLedgerChecks(t *testing.T) {
	doc := knowledgeDoc(t)
	// Revealing the secret in sc1: Lin knows it, Mo doesn't → warning for Mo.
	revealed := mustApply(t, doc, Op{"op": "update_block", "block": "l1", "reveals": []any{"fact:betray"}})
	report := Check(revealed, "x")
	if !report.OK || issueCodes(report)["reveal_not_recorded"] != 1 {
		t.Fatalf("expected reveal_not_recorded warning: %+v", report.Issues)
	}
	// Recording Mo's learning at sc1 clears the warning.
	recorded := mustApply(t, revealed, Op{"op": "add_knowledge", "character": "mo", "fact": "fact:betray", "at": "sc1"})
	if report := Check(recorded, "x"); issueCodes(report)["reveal_not_recorded"] != 0 {
		t.Fatalf("recorded reveal should clear warning: %+v", report.Issues)
	}

	// A non-public fact nobody knows → fact_unestablished warning only.
	orphan := mustApply(t, doc, Op{"op": "add_fact", "id": "fact:orphan", "text": "没人知道的事"})
	report2 := Check(orphan, "x")
	if !report2.OK || issueCodes(report2)["fact_unestablished"] != 1 {
		t.Fatalf("expected fact_unestablished warning: %+v", report2.Issues)
	}

	// Undeclared cast member referenced by a scene → cast_unknown warning.
	unknownCast := mustApply(t, doc, Op{"op": "update_scene", "scene": "sc2", "characters": []any{"mo", "ghost"}})
	if issueCodes(Check(unknownCast, "x"))["cast_unknown"] != 1 {
		t.Fatalf("expected cast_unknown warning: %+v", Check(unknownCast, "x").Issues)
	}
}

func TestKnowledgeOpsValidation(t *testing.T) {
	doc := knowledgeDoc(t)
	// Unknown fact reference is rejected structurally.
	if _, _, err := Apply(doc, []Op{{"op": "add_fact", "id": "f9", "text": "x"}, {"op": "update_block", "block": "l1", "mentions": []any{"f404"}}}); err == nil || !strings.Contains(err.Error(), "mentions unknown fact") {
		t.Fatalf("expected mentions unknown fact, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_knowledge", "character": "lin", "fact": "f404"}}); err == nil || !strings.Contains(err.Error(), "unknown fact") {
		t.Fatalf("expected unknown fact, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc1"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected duplicate knowledge error, got %v", err)
	}
	// The same fact at a different anchor is a new entry (belief evolution / correction).
	evolved := mustApply(t, doc, Op{"op": "add_knowledge", "character": "lin", "fact": "fact:betray", "at": "sc3", "belief": "改了主意"})
	if len(evolved.Knowledge) != 2 {
		t.Fatalf("expected two knowledge entries for lin/fact:betray, got %+v", evolved.Knowledge)
	}
	// With two entries an update/remove without at is ambiguous.
	if _, _, err := Apply(evolved, []Op{{"op": "remove_knowledge", "character": "lin", "fact": "fact:betray"}}); err == nil || !strings.Contains(err.Error(), "give at") {
		t.Fatalf("expected ambiguous knowledge error, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_knowledge", "character": "nobody", "fact": "fact:betray"}}); err == nil || !strings.Contains(err.Error(), "unknown character") {
		t.Fatalf("expected unknown character error, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "add_fact", "id": "f8", "text": "x"}, {"op": "add_knowledge", "character": "lin", "fact": "f8", "at": "sc404"}}); err == nil || !strings.Contains(err.Error(), "not a scene or beat id") {
		t.Fatalf("expected bad at error, got %v", err)
	}
	// Referenced fact / character removals are refused until references clear.
	if _, _, err := Apply(doc, []Op{{"op": "remove_fact", "fact": "fact:betray"}}); err == nil || !strings.Contains(err.Error(), "referenced by knowledge") {
		t.Fatalf("expected remove_fact refusal, got %v", err)
	}
	if _, _, err := Apply(doc, []Op{{"op": "remove_character", "character": "lin"}}); err == nil || !strings.Contains(err.Error(), "referenced") {
		t.Fatalf("expected remove_character refusal, got %v", err)
	}
	// Removing knowledge first, then fact, then character succeeds.
	step := mustApply(t, doc, Op{"op": "remove_knowledge", "character": "lin", "fact": "fact:betray"})
	step = mustApply(t, step, Op{"op": "remove_fact", "fact": "fact:betray"})
	if len(step.Facts) != 1 {
		t.Fatalf("facts after remove = %+v", step.Facts)
	}
}

func TestPOVSecretsCapAndRanking(t *testing.T) {
	ops := []Op{
		{"op": "add_character", "id": "lin", "name": "林"},
		{"op": "add_character", "id": "mo", "name": "莫"},
	}
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("f%02d", i)
		ops = append(ops, Op{"op": "add_fact", "id": id, "text": "秘密 " + id})
	}
	ops = append(ops,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "对峙"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "信落在桌上。", "mentions": []any{"f39"}},
		Op{"op": "add_knowledge", "character": "mo", "fact": "f30", "at": "b1", "via": "witnessed"},
	)
	doc := New("密信", FormScript)
	doc = mustApply(t, doc, ops...)

	// Default: every secret, in fact order, no total.
	full, err := BuildPOVContext(doc, "sc1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Secrets) != 40 || full.SecretsTotal != 0 || full.Secrets[0].Fact != "f00" {
		t.Fatalf("full secrets = %d total=%d first=%v", len(full.Secrets), full.SecretsTotal, full.Secrets[0].Fact)
	}

	// Capped: most relevant first — mentioned in this scene (f39), known by
	// another present character (f30), then the rest in fact order — with the
	// full count in SecretsTotal.
	ctx, err := BuildPOVContextWithOptions(doc, "sc1", "", POVOptions{SecretsLimit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Secrets) != 5 || ctx.SecretsTotal != 40 {
		t.Fatalf("capped secrets = %d total=%d", len(ctx.Secrets), ctx.SecretsTotal)
	}
	ids := make([]string, 0, len(ctx.Secrets))
	for _, kf := range ctx.Secrets {
		ids = append(ids, kf.Fact)
	}
	if got := strings.Join(ids, ","); got != "f39,f30,f00,f01,f02" {
		t.Fatalf("ranked secrets = %s", got)
	}
}
