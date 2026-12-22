package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenGenerateAudioTriStateDryRun(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	runPlan := func(extraArgs ...string) map[string]any {
		args := append([]string{"gen", "video", "--provider", "ark", "--model", "seedance", "--prompt", "x", "--dry-run", "--json"}, extraArgs...)
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		if code != ExitOK {
			t.Fatalf("args %v: code=%d out=%s err=%s", args, code, out.String(), errb.String())
		}
		var envelope struct {
			Plan struct {
				Body map[string]any `json:"body"`
			} `json:"plan"`
		}
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatalf("decode plan: %v\n%s", err, out.String())
		}
		return envelope.Plan.Body
	}
	body := runPlan()
	if _, exists := body["generate_audio"]; exists {
		t.Fatalf("omitted --generate-audio must leave generate_audio out: %#v", body)
	}
	body = runPlan("--generate-audio")
	if body["generate_audio"] != true {
		t.Fatalf("--generate-audio -> %#v", body["generate_audio"])
	}
	body = runPlan("--generate-audio=false")
	if body["generate_audio"] != false {
		t.Fatalf("--generate-audio=false -> %#v", body["generate_audio"])
	}
	body = runPlan("--no-generate-audio")
	if body["generate_audio"] != false {
		t.Fatalf("--no-generate-audio -> %#v", body["generate_audio"])
	}
}
