package story

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
)

func shotsTestDoc(t *testing.T) *Document {
	t.Helper()
	doc := New("雨夜", FormScript)
	return mustApply(t, doc,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"},
			"goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "对峙"},
		Op{"op": "add_block", "beat": "b1", "id": "s1", "kind": "shot", "framing": "特写", "movement": "缓推", "durationSec": 2.5, "text": "林低头看纸条"},
		Op{"op": "add_block", "beat": "b1", "id": "s2", "kind": "shot", "framing": "全景", "text": "茶楼外雨夜"},
		Op{"op": "add_block", "beat": "b1", "id": "a1", "kind": "action", "text": "林倚窗。"},
		Op{"op": "add_scene", "id": "sc2", "intExt": "EXT", "location": "雨巷", "timeOfDay": "NIGHT", "pov": "mo", "characters": []any{"mo"},
			"goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc2", "id": "b2", "role": "turn", "summary": "跟踪"},
		Op{"op": "add_block", "beat": "b2", "id": "s3", "kind": "shot", "framing": "远景", "text": "雨巷尽头"},
	)
}

func TestShotsXMLRoundTripAndStrictParse(t *testing.T) {
	s := NewShots("雨夜")
	s = mustApplyShots(t, s, nil,
		Op{"op": "set_meta", "stylePrompt": "冷色雨夜、低照度", "styleRefs": []any{"asset:style1", "asset:style2"}, "provider": "comfy", "model": "m1"},
		Op{"op": "add_shot", "block": "s1", "selected": "asset:take1", "approved": true, "prompt": "茶楼内，林低头看纸条", "refs": []any{"asset:look_lin"}, "durationSec": 3.0, "note": "定稿"},
		Op{"op": "add_shot", "block": "s2", "note": "待生成"},
		Op{"op": "add_take", "block": "s1", "asset": "asset:uploaded1", "note": "实拍"},
	)
	xml := PrintShotsXML(s)
	parsed, err := ParseShotsXML([]byte(xml))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, xml)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if PrintShotsXML(parsed) != xml {
		t.Fatalf("round trip differs:\n%s\n---\n%s", xml, PrintShotsXML(parsed))
	}
	raw1, _ := json.Marshal(s)
	raw2, _ := json.Marshal(parsed)
	if string(raw1) != string(raw2) {
		t.Fatalf("JSON differs after round trip:\n%s\n%s", raw1, raw2)
	}
	e := parsed.entry("s1")
	if e == nil || !e.Approved || e.Selected != "asset:take1" || e.DurationSec != 3 || len(e.Takes) != 1 || e.Takes[0].Asset != "asset:uploaded1" || len(e.Refs) != 1 {
		t.Fatalf("entry s1 = %+v", e)
	}
	if parsed.StylePrompt != "冷色雨夜、低照度" || len(parsed.StyleRefs) != 2 || parsed.Provider != "comfy" || parsed.Model != "m1" {
		t.Fatalf("header = %+v", parsed)
	}

	bad := []struct{ name, in string }{
		{"wrong root", `<script version="1"/>`},
		{"unknown attr", `<shots version="1" bogus="1"/>`},
		{"unknown child", `<shots version="1"><bogus/></shots>`},
		{"stray text", `<shots version="1">text</shots>`},
		{"bad version", `<shots version="2"/>`},
		{"bad bool", `<shots version="1"><shot block="s1" approved="maybe"/></shots>`},
		{"bad number", `<shots version="1"><shot block="s1" durationSec="abc"/></shots>`},
		{"unknown shot attr", `<shots version="1"><shot block="s1" ref="x"/></shots>`},
		{"unknown take child", `<shots version="1"><shot block="s1"><frame/></shot></shots>`},
		{"text in shot", `<shots version="1"><shot block="s1">oops</shot></shots>`},
	}
	for _, c := range bad {
		if _, err := ParseShotsXML([]byte(c.in)); err == nil {
			t.Errorf("%s: expected parse error for %s", c.name, c.in)
		}
	}
	// Validate rejects approved without selected, duplicate blocks, empty take.
	invalid := []*Shots{
		{Version: 1, Entries: []ShotEntry{{Block: "s1", Approved: true}}},
		{Version: 1, Entries: []ShotEntry{{Block: "s1"}, {Block: "s1"}}},
		{Version: 1, Entries: []ShotEntry{{Block: "s1", Takes: []ExplicitTake{{}}}}},
		{Version: 1, Entries: []ShotEntry{{Block: "s1", DurationSec: -1}}},
	}
	for i, s := range invalid {
		if err := s.Validate(); err == nil {
			t.Errorf("invalid ledger %d validated", i)
		}
	}
}

func mustApplyShots(t *testing.T, s *Shots, script *Document, ops ...Op) *Shots {
	t.Helper()
	next, _, err := ApplyShots(s, script, ops)
	if err != nil {
		t.Fatalf("apply shots: %v", err)
	}
	return next
}

func TestApplyShotsOpsAndCAS(t *testing.T) {
	doc := shotsTestDoc(t)
	base := NewShots("雨夜")
	next, notes, err := ApplyShots(base, doc, []Op{
		{"op": "set_meta", "stylePrompt": "冷调", "provider": "p1", "model": "m1"},
		{"op": "add_shot", "block": "s1", "selected": "asset:take1", "approved": true, "durationSec": 2},
		{"op": "add_shot", "block": "s2"},
		{"op": "add_take", "block": "s1", "asset": "asset:up1", "note": "实拍"},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if next.Revision != 1 || len(notes) != 4 || len(next.Entries) != 2 {
		t.Fatalf("next = %+v notes=%v", next, notes)
	}
	// Input untouched.
	if base.Revision != 0 || len(base.Entries) != 0 {
		t.Fatalf("input mutated: %+v", base)
	}
	// Errors: unknown block, non-shot block, duplicate, approved without selected.
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "add_shot", "block": "nope"}}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown block: %v", err)
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "add_shot", "block": "a1"}}); err == nil || !strings.Contains(err.Error(), "not a shot block") {
		t.Fatalf("non-shot block: %v", err)
	}
	withA1 := next.clone()
	withA1.Entries = append(withA1.Entries, ShotEntry{Block: "a1"})
	if _, _, err := ApplyShots(withA1, doc, []Op{{"op": "update_shot", "block": "a1", "note": "x"}}); err == nil || !strings.Contains(err.Error(), "not a shot block") {
		t.Fatalf("update to non-shot block: %v", err)
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "add_shot", "block": "s1"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate: %v", err)
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "add_shot", "block": "s3", "approved": true}}); err == nil || !strings.Contains(err.Error(), "approved requires selected") {
		t.Fatalf("approved without selected: %v", err)
	}
	// Clearing selected clears approval unless approved is set explicitly.
	cleared := mustApplyShots(t, next, doc, Op{"op": "update_shot", "block": "s1", "selected": ""})
	if e := cleared.entry("s1"); e == nil || e.Selected != "" || e.Approved {
		t.Fatalf("cleared entry = %+v", e)
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "update_shot", "block": "s1", "selected": "", "approved": true}}); err == nil || !strings.Contains(err.Error(), "approved requires selected") {
		t.Fatalf("explicit approved without selected should fail: %v", err)
	}
	// Update overrides + explicit clears.
	upd := mustApplyShots(t, next, doc,
		Op{"op": "update_shot", "block": "s1", "prompt": "推近纸条", "refs": []any{"asset:r1", "asset:r2"}, "provider": "p2", "model": "m2", "durationSec": 4, "note": "改"},
	)
	e := upd.entry("s1")
	if e.Prompt != "推近纸条" || len(e.Refs) != 2 || e.Provider != "p2" || e.Model != "m2" || e.DurationSec != 4 || e.Note != "改" {
		t.Fatalf("updated entry = %+v", e)
	}
	upd2 := mustApplyShots(t, upd, doc, Op{"op": "update_shot", "block": "s1", "prompt": "", "refs": []any{}, "durationSec": 0})
	e = upd2.entry("s1")
	if e.Prompt != "" || len(e.Refs) != 0 || e.DurationSec != 0 {
		t.Fatalf("cleared overrides = %+v", e)
	}
	// remove_take + remove_shot.
	rt := mustApplyShots(t, next, doc, Op{"op": "remove_take", "block": "s1", "asset": "asset:up1"})
	if len(rt.entry("s1").Takes) != 0 {
		t.Fatalf("remove_take = %+v", rt.entry("s1"))
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "remove_take", "block": "s1", "asset": "asset:none"}}); err == nil {
		t.Fatal("removing unknown take should fail")
	}
	rm := mustApplyShots(t, next, doc, Op{"op": "remove_shot", "block": "s2"})
	if rm.entry("s2") != nil || len(rm.Entries) != 1 {
		t.Fatalf("remove_shot = %+v", rm.Entries)
	}
	// Empty batch / unknown op / too many ops.
	if _, _, err := ApplyShots(next, doc, nil); err == nil {
		t.Fatal("empty batch should fail")
	}
	if _, _, err := ApplyShots(next, doc, []Op{{"op": "frobnicate"}}); err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Fatalf("unknown op: %v", err)
	}
	// A dangling entry (block missing from script) can still be updated.
	withDangling := next.clone()
	withDangling.Entries = append(withDangling.Entries, ShotEntry{Block: "s9"})
	dangling := mustApplyShots(t, withDangling, doc, Op{"op": "update_shot", "block": "s9", "note": "old"})
	if dangling.entry("s9") == nil || dangling.entry("s9").Note != "old" {
		t.Fatalf("dangling update = %+v", dangling.entry("s9"))
	}
}

func TestShotsRequirementFingerprint(t *testing.T) {
	doc := shotsTestDoc(t)
	shots := NewShots("雨夜")
	shots = mustApplyShots(t, shots, doc,
		Op{"op": "set_meta", "stylePrompt": "冷色雨夜", "styleRefs": []any{"asset:styleB", "asset:styleA"}, "provider": "p1", "model": "m1"},
		Op{"op": "add_shot", "block": "s1", "prompt": "特写纸条", "refs": []any{"asset:look_lin"}, "durationSec": 3.0, "provider": "p2"},
	)
	detail, err := BuildShotDetail(doc, shots, nil, "s1")
	if err != nil {
		t.Fatal(err)
	}
	req := detail.Requirement
	if req.Template != shotsRequirementTemplate || req.Block != "s1" || req.Text != "林低头看纸条" || req.Framing != "特写" || req.Movement != "缓推" {
		t.Fatalf("requirement = %+v", req)
	}
	if req.DurationSec != 3.0 || req.Provider != "p2" || req.Model != "m1" || req.Prompt != "特写纸条" {
		t.Fatalf("overrides = %+v", req)
	}
	if got := strings.Join(req.StyleRefs, ","); got != "asset:styleA,asset:styleB" {
		t.Fatalf("styleRefs = %s", got)
	}
	if got := strings.Join(req.Cast, ","); got != "lin,mo" {
		t.Fatalf("cast = %s", got)
	}
	fp := req.Fingerprint()
	if len(fp) != 16 || detail.State.Fingerprint != fp {
		t.Fatalf("fingerprint = %q state=%q", fp, detail.State.Fingerprint)
	}
	fpOf := func(d *Document, s *Shots) string {
		d2, err := BuildShotDetail(d, s, BuildShotsBoard(d, s, ShotsBoardOptions{}), "s1")
		if err != nil {
			t.Fatal(err)
		}
		return d2.Requirement.Fingerprint()
	}
	// Unrelated edit (a different block / scene) keeps the fingerprint.
	unrelated := mustApply(t, doc, Op{"op": "update_block", "block": "s3", "text": "镜头换了"})
	if fpOf(unrelated, shots) != fp {
		t.Fatal("unrelated edit changed the fingerprint")
	}
	// The shot's own text / framing / duration change it.
	for _, op := range []Op{
		{"op": "update_block", "block": "s1", "text": "林撕碎纸条"},
		{"op": "update_block", "block": "s1", "framing": "大特写"},
		{"op": "update_block", "block": "s1", "movement": "推近"},
	} {
		changed := mustApply(t, doc, op)
		if fpOf(changed, shots) == fp {
			t.Fatalf("script edit %v did not change the fingerprint", op)
		}
	}
	// shot.ref is an explicit media pointer, not a requirement: it does not
	// change the fingerprint.
	if fpOf(mustApply(t, doc, Op{"op": "update_block", "block": "s1", "ref": "x.mp4"}), shots) != fp {
		t.Fatal("shot.ref must not change the requirement fingerprint")
	}
	// Header style and entry overrides change it too.
	if fpOf(doc, mustApplyShots(t, shots, doc, Op{"op": "set_meta", "stylePrompt": "暖色"})) == fp {
		t.Fatal("stylePrompt change did not change the fingerprint")
	}
	if fpOf(doc, mustApplyShots(t, shots, doc, Op{"op": "update_shot", "block": "s1", "durationSec": 4})) == fp {
		t.Fatal("durationSec override did not change the fingerprint")
	}
	if fpOf(doc, mustApplyShots(t, shots, doc, Op{"op": "update_shot", "block": "s1", "prompt": "别的"})) == fp {
		t.Fatal("prompt override did not change the fingerprint")
	}
}

func TestShotsBoardDerivesTakesAndStaleness(t *testing.T) {
	doc := shotsTestDoc(t)
	scriptPath := filepath.Join(t.TempDir(), "script.xml")
	shots := NewShots("雨夜")
	shots = mustApplyShots(t, shots, doc,
		Op{"op": "add_shot", "block": "s1", "selected": "asset:asset_take1", "approved": true},
	)
	// Dangling entries (block missing / not a shot block) are written straight
	// into the fixture: add_shot validates against the script.
	shots.Entries = append(shots.Entries, ShotEntry{Block: "s9"}, ShotEntry{Block: "a1", Note: "not a shot"})
	doc2 := doc
	ref, _ := findShotBlock(doc2, "s1")
	fp1 := deriveShotRequirement(doc2, ref, shots, shots.entry("s1")).Fingerprint()
	t0 := time.Now().UTC().Add(-time.Hour)
	j := func(id, block, script, reqFP, status string, assets []string, at time.Time) jobs.Job {
		meta := map[string]string{"shot": block}
		if script != "" {
			meta["script"] = script
		}
		if reqFP != "" {
			meta["requirement"] = reqFP
		}
		return jobs.Job{
			ID: id, Kind: "generate", Status: status, Provider: "p", Model: "m", Prompt: "prompt " + id,
			Assets: assets, CreatedAt: at, Meta: meta,
		}
	}
	jobList := []jobs.Job{
		j("job_fresh", "s1", scriptPath, fp1, jobs.StatusSucceeded, []string{"asset_take1"}, t0),
		j("job_old", "s1", scriptPath, "deadbeefdeadbeef", jobs.StatusSucceeded, []string{"asset_take2"}, t0.Add(time.Minute)),
		j("job_run", "s1", scriptPath, "", jobs.StatusRunning, nil, t0.Add(2*time.Minute)),
		j("job_other", "s1", filepath.Join(t.TempDir(), "other.xml"), fp1, jobs.StatusSucceeded, []string{"asset_takeX"}, t0),
		j("job_untagged", "", scriptPath, "", jobs.StatusSucceeded, []string{"asset_takeY"}, t0),
		j("job_stale2", "s2", scriptPath, "deadbeefdeadbeef", jobs.StatusSucceeded, []string{"asset_take3"}, t0),
		j("job_fail", "s2", scriptPath, "", jobs.StatusFailed, nil, t0),
	}
	exists := map[string]bool{"asset:asset_take1": true, "asset:asset_take2": true, "asset:asset_take3": true, "asset:asset_stock1": true}
	board := BuildShotsBoard(doc, shots, ShotsBoardOptions{
		ScriptFile:  scriptPath,
		Jobs:        jobList,
		AssetExists: func(ref string) bool { return exists[ref] },
	})
	if len(board.Shots) != 3 {
		t.Fatalf("board shots = %d: %+v", len(board.Shots), board.Shots)
	}
	s1, s2, s3 := board.Shots[0], board.Shots[1], board.Shots[2]
	if s1.Status != ShotStatusApproved || s1.Stale || s1.Selected != "asset:asset_take1" || len(s1.Takes) != 2 || s1.Inflight != 1 {
		t.Fatalf("s1 state = %+v", s1)
	}
	if s1.Takes[0].Job != "job_fresh" || s1.Takes[0].Stale || s1.Takes[1].Job != "job_old" || !s1.Takes[1].Stale {
		t.Fatalf("s1 takes = %+v", s1.Takes)
	}
	if s2.Status != ShotStatusAvailable || !s2.Stale || len(s2.Takes) != 1 || s2.Takes[0].Job != "job_stale2" || !s2.Takes[0].Stale || s2.Failed != 1 {
		t.Fatalf("s2 state = %+v", s2)
	}
	if s3.Status != ShotStatusUnproduced || len(s3.Takes) != 0 {
		t.Fatalf("s3 state = %+v", s3)
	}
	c := board.Counts
	if c.Total != 3 || c.Produced != 2 || c.Selected != 1 || c.Approved != 1 || c.Unproduced != 1 || c.Dangling != 2 {
		t.Fatalf("counts = %+v", c)
	}
	if len(board.Dangling) != 2 || board.Dangling[0].Block != "s9" || board.Dangling[0].Reason != "block_missing" || board.Dangling[1].Block != "a1" || board.Dangling[1].Reason != "not_shot_block" {
		t.Fatalf("dangling = %+v", board.Dangling)
	}
	// Issues: s3 unproduced; s2 stale (all takes stale); dangling codes; no stale for s1.
	codes := map[string]int{}
	for _, is := range ShotsIssues(board) {
		codes[is.Code]++
	}
	if codes["shot_unproduced"] != 1 || codes["shot_stale"] != 1 || codes["shot_block_missing"] != 1 || codes["shot_not_shot_block"] != 1 {
		t.Fatalf("issues = %+v", codes)
	}
	// A script edit changes s1's requirement: its selected take becomes stale.
	edited := mustApply(t, doc, Op{"op": "update_block", "block": "s1", "text": "林把纸条烧了"})
	board2 := BuildShotsBoard(edited, shots, ShotsBoardOptions{ScriptFile: scriptPath, Jobs: jobList, AssetExists: func(ref string) bool { return exists[ref] }})
	if !board2.Shots[0].Stale {
		t.Fatalf("edited s1 should be stale: %+v", board2.Shots[0])
	}
	// A missing selected asset / explicit take is flagged.
	shotsMissing := mustApplyShots(t, shots, doc,
		Op{"op": "add_shot", "block": "s2"},
		Op{"op": "add_shot", "block": "s3", "selected": "asset:asset_gone"},
		Op{"op": "add_take", "block": "s2", "asset": "asset:asset_stock1", "note": "库存"},
		Op{"op": "add_take", "block": "s2", "asset": "asset:asset_gone_take"},
	)
	board3 := BuildShotsBoard(doc, shotsMissing, ShotsBoardOptions{ScriptFile: scriptPath, Jobs: jobList, AssetExists: func(ref string) bool { return exists[ref] }})
	missingCount := 0
	for _, is := range ShotsIssues(board3) {
		if is.Code == "shot_asset_missing" {
			missingCount++
		}
	}
	if !board3.Shots[2].SelectedMissing || missingCount != 2 {
		t.Fatalf("missing selected/take: state=%+v issues=%d", board3.Shots[2], missingCount)
	}
	// Explicit takes: one good (stock1) and one missing (gone_take) on s2.
	s2m := board3.Shots[1]
	if len(s2m.Takes) != 3 || !s2m.Takes[1].Explicit || s2m.Takes[1].Missing || !s2m.Takes[2].Explicit || !s2m.Takes[2].Missing {
		t.Fatalf("explicit takes = %+v", s2m.Takes)
	}
}

func TestShotsProjectionPrecedenceAndCheckHook(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	doc := shotsTestDoc(t)
	// Script with shot.ref on s1/s2 pointing at existing files.
	refA := filepath.Join(dir, "ref.mp4")
	libSel := filepath.Join(dir, "ledger.mp4")
	for _, f := range []string{refA, libSel} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc = mustApply(t, doc,
		Op{"op": "update_block", "block": "s1", "ref": "ref.mp4"}, // ledger selected must win
		Op{"op": "update_block", "block": "s2", "ref": "ref.mp4"}, // no ledger selection → shot.ref
	)
	scriptFile := filepath.Join(dir, DefaultSourceFile)
	if err := SaveFile(scriptFile, doc); err != nil {
		t.Fatal(err)
	}
	shots := NewShots("雨夜")
	shots = mustApplyShots(t, shots, doc,
		Op{"op": "add_shot", "block": "s1", "selected": "ledger.mp4", "durationSec": 2.5},
	)
	if err := SaveShotsFile(filepath.Join(dir, DefaultShotsFile), shots); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "cut")
	res, err := ProjectToTimeline(doc, outDir, ToTimelineOptions{BaseDir: dir, Refs: "auto"})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if res.FromLedger != 1 || res.FromRef != 1 || res.RefSource["s1"] != "ledger" || res.RefSource["s2"] != "ref" {
		t.Fatalf("ref sources = ledger:%d ref:%d map=%v", res.FromLedger, res.FromRef, res.RefSource)
	}
	// --refs off ignores the ledger and shot.ref (all shot cards).
	resOff, err := ProjectToTimeline(doc, filepath.Join(dir, "cut-off"), ToTimelineOptions{BaseDir: dir, Refs: "off"})
	if err != nil {
		t.Fatal(err)
	}
	if resOff.FromLedger != 0 || resOff.FromRef != 0 || len(resOff.RefSource) != 0 {
		t.Fatalf("refs off = %+v", resOff)
	}
	// story check folds the ledger in.
	report := CheckFile(scriptFile)
	if report.ShotsCoverage == nil || report.ShotsCoverage.Total != 3 || report.ShotsCoverage.Selected != 1 || report.ShotsCoverage.Unproduced != 2 {
		t.Fatalf("check coverage = %+v", report.ShotsCoverage)
	}
	hasUnproduced := false
	for _, is := range report.Issues {
		if is.Code == "shot_unproduced" {
			hasUnproduced = true
		}
	}
	if !hasUnproduced {
		t.Fatalf("check issues missing shot_unproduced: %+v", report.Issues)
	}
	// No ledger → no coverage field and no shot issues.
	if err := os.Remove(filepath.Join(dir, DefaultShotsFile)); err != nil {
		t.Fatal(err)
	}
	plain := CheckFile(scriptFile)
	if plain.ShotsCoverage != nil {
		t.Fatalf("coverage without ledger = %+v", plain.ShotsCoverage)
	}
	// An invalid ledger is a shots_invalid error.
	if err := os.WriteFile(filepath.Join(dir, DefaultShotsFile), []byte("<shots version=\"1\"><bogus/></shots>"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := CheckFile(scriptFile)
	if broken.OK {
		t.Fatalf("invalid ledger must fail the check: %+v", broken.Issues)
	}
	foundInvalid := false
	for _, is := range broken.Issues {
		if is.Code == "shots_invalid" && is.Severity == "error" {
			foundInvalid = true
		}
	}
	if !foundInvalid {
		t.Fatalf("missing shots_invalid: %+v", broken.Issues)
	}
}

// BuildShotGenerationSpec derives the generation inputs: deterministic prompt
// (block text, entry prompt, intent, camera, scene + cast, style), refs = entry
// refs + style refs, provider/model/duration from the requirement, and the job
// meta that makes a finished job a take of that shot.
func TestShotGenerationSpecAndPrompt(t *testing.T) {
	doc := shotsTestDoc(t)
	shots := NewShots("雨夜")
	shots = mustApplyShots(t, shots, doc,
		Op{"op": "set_meta", "stylePrompt": "冷色雨夜、低照度", "styleRefs": []any{"asset:style_b", "asset:style_a"}, "provider": "p1", "model": "m1"},
		Op{"op": "add_shot", "block": "s1", "prompt": "特写纸条内容", "refs": []any{"asset:look_lin", "asset:style_a"}, "durationSec": 3.0, "provider": "p2"},
	)
	scriptFile := filepath.Join(t.TempDir(), "script.xml")
	spec, err := BuildShotGenerationSpec(doc, shots, scriptFile, "s1")
	if err != nil {
		t.Fatal(err)
	}
	wantPrompt := "林低头看纸条\n特写纸条内容\nCamera: framing 特写, movement 缓推, about 3s\nScene: INT · 茶楼 · NIGHT · POV lin · cast lin, mo\nStyle: 冷色雨夜、低照度"
	if spec.Prompt != wantPrompt {
		t.Fatalf("prompt =\n%s\nwant:\n%s", spec.Prompt, wantPrompt)
	}
	// refs = entry refs + style refs, deduped and sorted
	if got := strings.Join(spec.Refs, ","); got != "asset:look_lin,asset:style_a,asset:style_b" {
		t.Fatalf("refs = %s", got)
	}
	if spec.Provider != "p2" || spec.Model != "m1" || spec.DurationSec != 3.0 || len(spec.Fingerprint) != 16 {
		t.Fatalf("spec = %+v", spec)
	}
	abs, _ := filepath.Abs(scriptFile)
	if spec.Meta["shot"] != "s1" || spec.Meta["script"] != abs || spec.Meta["requirement"] != spec.Fingerprint {
		t.Fatalf("meta = %+v (abs %s)", spec.Meta, abs)
	}
	// The detail carries the same prompt.
	detail, err := BuildShotDetail(doc, shots, nil, "s1")
	if err != nil || detail.GenPrompt != wantPrompt {
		t.Fatalf("detail genPrompt = %q err=%v", detail.GenPrompt, err)
	}
	// No overrides: block-only prompt (no prompt / style / intent lines) and
	// requirement-level provider/model from the header.
	s2, err := BuildShotGenerationSpec(doc, shots, scriptFile, "s2")
	if err != nil {
		t.Fatal(err)
	}
	want2 := "茶楼外雨夜\nCamera: framing 全景\nScene: INT · 茶楼 · NIGHT · POV lin · cast lin, mo\nStyle: 冷色雨夜、低照度"
	if s2.Prompt != want2 {
		t.Fatalf("s2 prompt =\n%s\nwant:\n%s", s2.Prompt, want2)
	}
	if s2.Provider != "p1" || s2.Model != "m1" || strings.Join(s2.Refs, ",") != "asset:style_a,asset:style_b" {
		t.Fatalf("s2 spec = %+v", s2)
	}
	if _, err := BuildShotGenerationSpec(doc, shots, scriptFile, "nope"); err == nil {
		t.Fatal("unknown block should fail")
	}
}

// Ordinary generations (no meta) can be linked to a shot after the fact as a
// take: provenance comes from the job record, the requirement fingerprint is
// recorded at attach time so a later script edit marks it stale, jobs that
// already carry matching meta are not duplicated, and a missing job/asset is
// reported.
func TestShotsLinkedJobTake(t *testing.T) {
	doc := shotsTestDoc(t)
	scriptPath := filepath.Join(t.TempDir(), "script.xml")
	shots := NewShots("雨夜")
	shots = mustApplyShots(t, shots, doc, Op{"op": "add_shot", "block": "s1"})
	fp1 := deriveShotRequirement(doc, shotRefOf(t, doc, "s1"), shots, shots.entry("s1")).Fingerprint()

	// Attach an ordinary job (no meta) — the requirement fingerprints at attach time.
	linked := mustApplyShots(t, shots, doc, Op{"op": "add_take", "block": "s1", "job": "job_plain", "note": "普通生成"})
	tk := linked.entry("s1").Takes[0]
	if tk.Job != "job_plain" || tk.Asset != "" || tk.Requirement != fp1 || tk.Note != "普通生成" {
		t.Fatalf("attached take = %+v (want fp %s)", tk, fp1)
	}
	// XML round trip keeps the job take.
	xml := PrintShotsXML(linked)
	parsed, err := ParseShotsXML([]byte(xml))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, xml)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if PrintShotsXML(parsed) != xml {
		t.Fatalf("round trip differs:\n%s\n%s", xml, PrintShotsXML(parsed))
	}
	// Validation: a take needs exactly one of asset / job.
	if err := (&Shots{Version: 1, Entries: []ShotEntry{{Block: "s1", Takes: []ExplicitTake{{Asset: "asset:x", Job: "job_y"}}}}}).Validate(); err == nil {
		t.Fatal("take with both asset and job should be invalid")
	}
	// add_take rejects both / neither.
	if _, _, err := ApplyShots(shots, doc, []Op{{"op": "add_take", "block": "s1", "asset": "asset:x", "job": "job_y"}}); err == nil {
		t.Fatal("add_take with both asset and job should fail")
	}
	if _, _, err := ApplyShots(shots, doc, []Op{{"op": "add_take", "block": "s1"}}); err == nil || !strings.Contains(err.Error(), "asset or job") {
		t.Fatalf("add_take without asset/job: %v", err)
	}

	t0 := time.Now().UTC().Add(-time.Hour)
	plainJob := jobs.Job{ID: "job_plain", Kind: "generate", Status: jobs.StatusSucceeded, Provider: "p", Model: "m",
		Prompt: "林低头看纸条", Assets: []string{"asset_plain1"}, CreatedAt: t0}
	runningJob := jobs.Job{ID: "job_run", Kind: "generate", Status: jobs.StatusRunning, CreatedAt: t0}
	taggedJob := jobs.Job{ID: "job_tagged", Kind: "generate", Status: jobs.StatusSucceeded, Provider: "p", Model: "m",
		Assets: []string{"asset_tagged1"}, CreatedAt: t0,
		Meta: map[string]string{"shot": "s1", "script": scriptPath, "requirement": fp1}}
	// also link a running job and a job that already has matching meta
	linkedBoth := mustApplyShots(t, linked, doc,
		Op{"op": "add_take", "block": "s1", "job": "job_run"},
		Op{"op": "add_take", "block": "s1", "job": "job_tagged"},
	)
	board := BuildShotsBoard(doc, linkedBoth, ShotsBoardOptions{
		ScriptFile: scriptPath, Jobs: []jobs.Job{plainJob, runningJob, taggedJob},
		AssetExists: func(ref string) bool {
			return ref == "asset:asset_plain1" || ref == "asset:asset_tagged1" || ref == "asset_plain1"
		},
	})
	st := board.Shots[0]
	if len(st.Takes) != 2 {
		t.Fatalf("takes = %+v (want plain + tagged, no duplicate, running not a take)", st.Takes)
	}
	var plainTake *ShotTake
	for i := range st.Takes {
		if st.Takes[i].Job == "job_plain" {
			plainTake = &st.Takes[i]
		}
		if st.Takes[i].Job == "job_tagged" && st.Takes[i].Linked {
			t.Fatalf("meta-tagged job duplicated as linked take: %+v", st.Takes[i])
		}
	}
	if plainTake == nil || !plainTake.Linked || plainTake.Stale || len(plainTake.Assets) != 1 || plainTake.Assets[0] != "asset_plain1" || plainTake.Provider != "p" || plainTake.Requirement != fp1 || plainTake.Note != "普通生成" {
		t.Fatalf("plain take = %+v", plainTake)
	}
	if st.Inflight != 1 {
		t.Fatalf("inflight = %d", st.Inflight)
	}
	// Selecting the linked take's asset works and is not stale.
	withSel := mustApplyShots(t, linkedBoth, doc, Op{"op": "update_shot", "block": "s1", "selected": "asset:asset_plain1"})
	boardSel := BuildShotsBoard(doc, withSel, ShotsBoardOptions{ScriptFile: scriptPath, Jobs: []jobs.Job{plainJob, taggedJob}})
	if boardSel.Shots[0].Status != ShotStatusSelected || boardSel.Shots[0].Stale {
		t.Fatalf("selected linked take = %+v", boardSel.Shots[0])
	}
	// Editing the script changes the requirement: the linked take is stale now.
	edited := mustApply(t, doc, Op{"op": "update_block", "block": "s1", "text": "林撕碎纸条"})
	boardEdited := BuildShotsBoard(edited, withSel, ShotsBoardOptions{ScriptFile: scriptPath, Jobs: []jobs.Job{plainJob, taggedJob}})
	if !boardEdited.Shots[0].Stale {
		t.Fatalf("edited shot should mark the linked take stale: %+v", boardEdited.Shots[0])
	}
	codes := map[string]int{}
	for _, is := range ShotsIssues(boardEdited) {
		codes[is.Code]++
	}
	if codes["shot_stale"] != 1 {
		t.Fatalf("issues = %v", codes)
	}
	// A linked job missing from the job store stays visible as missing.
	boardMissing := BuildShotsBoard(doc, linked, ShotsBoardOptions{ScriptFile: scriptPath, Jobs: []jobs.Job{taggedJob}})
	missing := false
	for _, tk := range boardMissing.Shots[0].Takes {
		if tk.Job == "job_plain" && tk.Missing && tk.Linked {
			missing = true
		}
	}
	if !missing {
		t.Fatalf("missing linked job not flagged: %+v", boardMissing.Shots[0].Takes)
	}
	missingIssue := false
	for _, is := range ShotsIssues(boardMissing) {
		if is.Code == "shot_asset_missing" && strings.Contains(is.Message, "job_plain") {
			missingIssue = true
		}
	}
	if !missingIssue {
		t.Fatalf("missing linked job issue absent: %+v", ShotsIssues(boardMissing))
	}
	// remove_take by job detaches it; remove_take by asset still works for asset takes.
	detached := mustApplyShots(t, linkedBoth, doc, Op{"op": "remove_take", "block": "s1", "job": "job_plain"})
	for _, tk := range detached.entry("s1").Takes {
		if tk.Job == "job_plain" {
			t.Fatal("remove_take by job did not detach")
		}
	}
	assetShots := mustApplyShots(t, shots, doc, Op{"op": "add_take", "block": "s1", "asset": "asset:up1"})
	if _, _, err := ApplyShots(assetShots, doc, []Op{{"op": "remove_take", "block": "s1", "asset": "asset:up1"}}); err != nil {
		t.Fatalf("remove_take by asset: %v", err)
	}
}

func shotRefOf(t *testing.T, doc *Document, block string) shotBlockRef {
	t.Helper()
	ref, ok := findShotBlock(doc, block)
	if !ok {
		t.Fatalf("shot block %q not found", block)
	}
	return ref
}
