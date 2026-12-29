package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoryPlausibilityScanCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "epP")
	if code, _, errOut := runCLI(t, "story", "create", dir, "--name", "别关机", "--expression", "删除一个东西，和失去一个人不是一回事。", "--json"); code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	ops := `[
	  {"op":"add_character","id":"lin","name":"林"},
	  {"op":"add_fact","id":"fact:phone","text":"老人机是 2005 年款"},
	  {"op":"add_scene","id":"sc1","intExt":"INT","location":"老楼","timeOfDay":"NIGHT","storyTime":"2005 年冬","pov":"lin","characters":["lin"]},
	  {"op":"add_beat","scene":"sc1","id":"b1","role":"turn","summary":"老人机响起"},
	  {"op":"add_block","beat":"b1","id":"a1","kind":"action","text":"她把语音存进 SIM 卡。"}
	]`
	if code, out, errOut := runCLI(t, "story", "apply", dir, "--ops", ops, "--expected-revision", "0", "--json"); code != ExitOK {
		t.Fatalf("apply exit = %d out = %s stderr = %s", code, out, errOut)
	}

	oldAsk := storyPlausibilityAsk
	t.Cleanup(func() { storyPlausibilityAsk = oldAsk })
	var gotProvider, gotModel, gotPrompt string
	var gotTemp float64
	storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		gotProvider, gotModel, gotPrompt, gotTemp = provider, model, prompt, temperature
		return `{"findings":[{"block":"a1","issue":"physics","quote":"语音存进 SIM 卡","reason":"SIM 卡不能存储录音","confidence":0.9}]}`, nil
	}
	code, out, errOut := runCLI(t, "story", "plausibilityscan", dir, "--provider", "p1", "--model", "m1", "--temperature", "0.2", "--json")
	if code != ExitError {
		t.Fatalf("plausibilityscan exit = %d out = %s stderr = %s", code, out, errOut)
	}
	var payload struct {
		Ok       bool     `json:"ok"`
		Name     string   `json:"name"`
		Units    int      `json:"units"`
		Scenes   []string `json:"scenes"`
		Findings []struct {
			Scene      string  `json:"scene"`
			Block      string  `json:"block"`
			Issue      string  `json:"issue"`
			Confidence float64 `json:"confidence"`
		} `json:"findings"`
		Issues []struct {
			Code     string `json:"code"`
			Severity string `json:"severity"`
		} `json:"issues"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Ok || payload.Name != "别关机" || payload.Units != 1 || len(payload.Findings) != 1 || len(payload.Issues) != 1 {
		t.Fatalf("plausibilityscan payload = %s (%v)", out, err)
	}
	f := payload.Findings[0]
	if f.Scene != "sc1" || f.Block != "a1" || f.Issue != "physics" || f.Confidence != 0.9 {
		t.Fatalf("finding = %+v", f)
	}
	if payload.Issues[0].Code != "plausibility_llm" || payload.Issues[0].Severity != "warning" {
		t.Fatalf("issues = %+v", payload.Issues)
	}
	if gotProvider != "p1" || gotModel != "m1" || gotTemp != 0.2 || !strings.Contains(gotPrompt, "Premise (expression):") || !strings.Contains(gotPrompt, "fact:phone") || !strings.Contains(gotPrompt, "2005 年冬") || !strings.Contains(gotPrompt, "[a1] action") {
		t.Fatalf("ask args provider=%q model=%q temp=%v prompt:\n%s", gotProvider, gotModel, gotTemp, gotPrompt)
	}
	// Threshold filter drops the 0.9 finding.
	if code, out, _ := runCLI(t, "story", "plausibilityscan", dir, "--min-confidence", "0.95", "--json"); code != ExitOK || !strings.Contains(out, `"ok": true`) || strings.Contains(out, `"block": "a1"`) {
		t.Fatalf("threshold plausibilityscan exit = %d out = %s", code, out)
	}
	// Clean answer + cache + refresh behave like the other scans.
	askCalls := 0
	storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		askCalls++
		gotTemp = temperature
		return `{"findings":[]}`, nil
	}
	code, out, _ = runCLI(t, "story", "plausibilityscan", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"ok": true`) || strings.Contains(out, `"cached": true`) {
		t.Fatalf("clean plausibilityscan exit = %d out = %s", code, out)
	}
	if gotTemp != 0 {
		t.Fatalf("default temperature = %v, want 0", gotTemp)
	}
	if code, out, _ := runCLI(t, "story", "plausibilityscan", dir, "--scene", "sc404", "--json"); code != ExitError || !strings.Contains(out, "not found") {
		t.Fatalf("unknown scene exit = %d out = %s", code, out)
	}
	callsBefore := askCalls
	storyPlausibilityAsk = func(ctx context.Context, system, prompt, provider, model string, temperature float64) (string, error) {
		askCalls++
		return "", fmt.Errorf("model offline")
	}
	code, out, _ = runCLI(t, "story", "plausibilityscan", dir, "--json")
	if code != ExitOK || !strings.Contains(out, `"cached": true`) || !strings.Contains(out, `"ok": true`) || askCalls != callsBefore {
		t.Fatalf("cached plausibilityscan exit = %d out = %s calls=%d", code, out, askCalls)
	}
	if code, out, _ := runCLI(t, "story", "plausibilityscan", dir, "--json", "--refresh"); code != ExitError || !strings.Contains(out, "model offline") || askCalls != callsBefore+1 {
		t.Fatalf("refresh plausibilityscan exit = %d out = %s", code, out)
	}
}
