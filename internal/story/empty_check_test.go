package story

import (
	"path/filepath"
	"testing"
)

func TestEmptyStoryCheckReportsError(t *testing.T) {
	doc := New("empty", FormScript)
	report := Check(doc, "empty")
	if report.OK {
		t.Fatalf("empty story must not pass check: %+v", report)
	}
	errs, warns := report.IssueCounts()
	if errs != 1 || warns != 0 {
		t.Fatalf("empty story issue counts = errors %d warnings %d, issues %+v", errs, warns, report.Issues)
	}
	if len(report.Issues) != 1 || report.Issues[0].Code != "story_empty" || report.Issues[0].Severity != "error" {
		t.Fatalf("empty story issues = %+v", report.Issues)
	}
	if report.Beats != 0 || report.Scenes != 0 {
		t.Fatalf("empty story counts = scenes %d beats %d", report.Scenes, report.Beats)
	}
	// The same hole in the other document kinds.
	k := NewKernel("empty")
	if kr := CheckKernel(k, "ip.xml"); kr.OK || len(kr.Issues) != 1 || kr.Issues[0].Code != "kernel_empty" {
		t.Fatalf("empty kernel check = %+v", kr)
	}
	dir := t.TempDir()
	seriesFile := filepath.Join(dir, DefaultSeriesFile)
	if err := SaveSeriesFile(seriesFile, NewSeries("empty")); err != nil {
		t.Fatalf("save series: %v", err)
	}
	sr := CheckSeriesFile(dir)
	if sr.OK || len(sr.Issues) != 1 || sr.Issues[0].Code != "series_empty" || sr.Issues[0].Severity != "error" {
		t.Fatalf("empty series check = %+v", sr)
	}
}

func TestNonEmptyStoryHasNoStoryEmpty(t *testing.T) {
	doc := New("t", FormScript)
	doc = mustApply(t, doc,
		Op{"op": "add_scene", "id": "sc1", "intExt": "INT", "location": "茶楼", "timeOfDay": "NIGHT", "goal": "g", "conflict": "c", "outcome": "o"},
		Op{"op": "add_beat", "scene": "sc1", "id": "b1", "role": "turn", "summary": "转折"},
	)
	if codes := issueCodes(Check(doc, "x")); codes["story_empty"] != 0 {
		t.Fatalf("non-empty story flagged story_empty: %+v", codes)
	}
	// A kernel with any canon content is not empty either.
	k := NewKernel("k")
	k, _, err := ApplyKernel(k, []Op{{"op": "add_fact", "id": "f1", "text": "canon"}})
	if err != nil {
		t.Fatalf("apply kernel: %v", err)
	}
	if codes := kernelIssueCodes(CheckKernel(k, "ip.xml")); codes["kernel_empty"] != 0 {
		t.Fatalf("non-empty kernel flagged kernel_empty: %+v", codes)
	}
}

func kernelIssueCodes(r *KernelCheckReport) map[string]int {
	out := map[string]int{}
	for _, is := range r.Issues {
		out[is.Code]++
	}
	return out
}
