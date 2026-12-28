package story

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustApplyKernel(t *testing.T, k *Kernel, ops ...Op) *Kernel {
	t.Helper()
	next, _, err := ApplyKernel(k, ops)
	if err != nil {
		t.Fatalf("kernel apply: %v", err)
	}
	return next
}

func sampleKernel(t *testing.T) *Kernel {
	t.Helper()
	k := NewKernel("雨夜 IP")
	return mustApplyKernel(t, k,
		Op{"op": "add_character", "id": "lin", "name": "林"},
		Op{"op": "add_character", "id": "mo", "name": "莫"},
		Op{"op": "add_fact", "id": "fact:rain", "text": "今夜大雨", "public": true},
		Op{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		Op{"op": "add_event", "id": "e1", "title": "雨夜结盟", "storyTime": "十年前", "characters": []any{"lin"}},
		Op{"op": "add_event", "id": "e2", "title": "莫家背叛", "requires": []any{"e1"}, "characters": []any{"lin", "mo"}},
		Op{"op": "add_event", "id": "e3", "title": "另一条路：莫家救场", "variant": true},
	)
}

func TestKernelLifecycle(t *testing.T) {
	k := NewKernel("雨夜 IP")
	next, notes, err := ApplyKernel(k, []Op{
		{"op": "add_character", "id": "lin", "name": "林"},
		{"op": "add_fact", "id": "fact:betray", "text": "莫家已叛变"},
		{"op": "add_event", "id": "e1", "title": "雨夜结盟", "characters": []any{"lin"}},
		{"op": "add_event", "id": "e2", "title": "莫家背叛", "requires": []any{"e1"}},
		{"op": "add_event", "title": "无 id 事件"}, // auto id e3
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if k.Revision != 0 || len(k.Events) != 0 {
		t.Fatalf("input kernel mutated: %+v", k)
	}
	if next.Revision != 1 || len(notes) != 5 {
		t.Fatalf("revision=%d notes=%v", next.Revision, notes)
	}
	counts := next.Counts()
	if counts != (KernelCounts{Characters: 1, Facts: 1, Events: 3, Variants: 0}) {
		t.Fatalf("counts = %+v", counts)
	}
	if next.Events[2].ID != "e3" {
		t.Fatalf("auto event id = %s", next.Events[2].ID)
	}
	created := CreatedKernelIDsBetween(k, next)
	if strings.Join(created.Events, ",") != "e1,e2,e3" || strings.Join(created.Characters, ",") != "lin" || strings.Join(created.Facts, ",") != "fact:betray" {
		t.Fatalf("created = %+v", created)
	}

	// Rejections: duplicate id, unknown requires, referenced removals.
	if _, _, err := ApplyKernel(k, []Op{{"op": "add_event", "id": "e1"}, {"op": "add_event", "id": "e1"}}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("duplicate event: %v", err)
	}
	if _, _, err := ApplyKernel(k, []Op{{"op": "add_event", "id": "e1", "requires": []any{"e404"}}}); err == nil || !strings.Contains(err.Error(), "requires unknown event") {
		t.Fatalf("unknown requires: %v", err)
	}
	if _, _, err := ApplyKernel(next, []Op{{"op": "remove_event", "event": "e1"}}); err == nil || !strings.Contains(err.Error(), "required by event") {
		t.Fatalf("remove required event: %v", err)
	}
	if _, _, err := ApplyKernel(next, []Op{{"op": "remove_character", "character": "lin"}}); err == nil || !strings.Contains(err.Error(), "participates in event") {
		t.Fatalf("remove participating character: %v", err)
	}
}

func TestKernelCheck(t *testing.T) {
	k := sampleKernel(t)
	report := CheckKernel(k, "ip.xml")
	if !report.OK || len(report.Issues) != 0 {
		t.Fatalf("clean kernel issues = %+v", report.Issues)
	}
	if report.Events != 3 || report.Variants != 1 || report.Characters != 2 || report.Facts != 2 {
		t.Fatalf("report = %+v", report)
	}
	untitled := mustApplyKernel(t, k, Op{"op": "add_event", "id": "e4"})
	if codes := kernelCodes(CheckKernel(untitled, "x")); codes["event_untitled"] != 1 {
		t.Fatalf("expected event_untitled warning: %+v", codes)
	}
	cycle := mustApplyKernel(t, k,
		Op{"op": "add_event", "id": "e4", "title": "A", "requires": []any{"e5"}},
		Op{"op": "add_event", "id": "e5", "title": "B", "requires": []any{"e4"}},
	)
	report2 := CheckKernel(cycle, "x")
	if report2.OK || kernelCodes(report2)["event_cycle"] != 1 {
		t.Fatalf("expected event_cycle error: %+v", report2.Issues)
	}
}

func kernelCodes(report *KernelCheckReport) map[string]int {
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
	}
	return codes
}

func TestAdaptationAnchoringChecks(t *testing.T) {
	dir := t.TempDir()
	k := sampleKernel(t)
	if err := SaveKernelFile(filepath.Join(dir, DefaultKernelFile), k); err != nil {
		t.Fatal(err)
	}

	// Build a script doc in the same directory: check finds the sibling ip.xml.
	doc := New("雨夜 剧本", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "pov": "lin", "characters": []any{"lin", "mo"}},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "雨夜结盟"},
	)
	scriptFile := filepath.Join(dir, DefaultSourceFile)
	if err := SaveFile(scriptFile, doc); err != nil {
		t.Fatal(err)
	}
	// No anchors yet → uncovered canon events + no-anchor warning (variant skipped).
	report := CheckFile(dir)
	if !report.OK {
		t.Fatalf("uncovered is warnings only: %+v", report.Issues)
	}
	if report.Kernel != DefaultKernelFile {
		t.Fatalf("report.Kernel = %q", report.Kernel)
	}
	codes := issueCodes(report)
	if codes["kernel_uncovered"] != 2 || codes["kernel_no_anchor"] != 1 {
		t.Fatalf("expected 2 uncovered (e1,e2; e3 variant skipped) + no_anchor: %+v", codes)
	}

	// Cover e1, omit e2 → clean.
	covered := mustApply(t, doc,
		Op{"op": "update_beat", "beat": "b1", "covers": []any{"e1"}},
		Op{"op": "set_meta", "omits": []any{"e2"}},
	)
	if err := SaveFile(scriptFile, covered); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(dir)
	if !report.OK || len(dropCode(report.Issues, "scene_spine_missing")) != 0 {
		t.Fatalf("clean anchoring issues = %+v", report.Issues)
	}

	// Unknown event ids (covers and omits) are errors.
	bad := mustApply(t, covered,
		Op{"op": "update_beat", "beat": "b1", "covers": []any{"e1", "e404"}},
		Op{"op": "set_meta", "omits": []any{"e2", "e405"}},
	)
	if err := SaveFile(scriptFile, bad); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(dir)
	if report.OK || issueCodes(report)["kernel_unknown_event"] != 2 {
		t.Fatalf("expected 2 kernel_unknown_event errors: %+v", report.Issues)
	}

	// Participant missing: e2 needs lin+mo, scene cast only has lin.
	missingCast := mustApply(t, covered,
		Op{"op": "update_beat", "beat": "b1", "covers": []any{"e1", "e2"}},
		Op{"op": "set_meta", "omits": []any{}},
		Op{"op": "update_scene", "scene": "sc1", "characters": []any{"lin"}},
		Op{"op": "update_scene", "scene": "sc1", "pov": "lin"},
	)
	if err := SaveFile(scriptFile, missingCast); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(dir)
	if codes := issueCodes(report); codes["kernel_participant_missing"] != 1 {
		t.Fatalf("expected kernel_participant_missing warning: %+v", report.Issues)
	}

	// Kernel cast is used when the script declares no cast of its own; fact drift warns.
	drift := mustApply(t, covered,
		Op{"op": "update_scene", "scene": "sc1", "characters": []any{"lin", "mo", "ghost"}},
		Op{"op": "add_fact", "id": "fact:extra", "text": "剧本新增事实"},
	)
	if err := SaveFile(scriptFile, drift); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(dir)
	codes = issueCodes(report)
	if codes["cast_unknown"] != 1 || codes["kernel_fact_unknown"] != 1 {
		t.Fatalf("expected cast_unknown + kernel_fact_unknown: %+v", report.Issues)
	}

	// Explicit ip path that does not exist is an error.
	missing := mustApply(t, covered, Op{"op": "set_meta", "ip": "nope.json"})
	if err := SaveFile(scriptFile, missing); err != nil {
		t.Fatal(err)
	}
	report = CheckFile(dir)
	if report.OK || issueCodes(report)["kernel_missing"] != 1 {
		t.Fatalf("expected kernel_missing error: %+v", report.Issues)
	}
}

func TestKernelResolve(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ip")
	file, err := ResolveKernelCreatePath(dir)
	if err != nil || filepath.Base(file) != DefaultKernelFile {
		t.Fatalf("create path = %s %v", file, err)
	}
	k := sampleKernel(t)
	if err := SaveKernelFile(file, k); err != nil {
		t.Fatal(err)
	}
	if got, gotDir, err := ResolveKernelSource(dir); err != nil || got != file || gotDir != dir {
		t.Fatalf("resolve = %s %s %v", got, gotDir, err)
	}
	loaded, err := LoadKernelFile(file)
	if err != nil || loaded.Counts() != k.Counts() || loaded.Revision != k.Revision {
		t.Fatalf("round trip = %+v %v", loaded, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
