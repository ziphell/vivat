package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenVideoDubbingDryRunCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"dub": {Protocol: "volcengine-ark-video-dubbing", APIKey: "k", BaseURL: "http://127.0.0.1:1", Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	srtPath := filepath.Join(t.TempDir(), "subs.srt")
	if err := os.WriteFile(srtPath, []byte("1\n00:00:00,000 --> 00:00:01,000\nこんにちは\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := run([]string{
		"gen", "video", "--provider", "dub", "--model", "doubao-seed-audio-1-5-261128",
		"--video-ref", "https://cdn.example.test/clip.mp4",
		"--srt-ref", srtPath,
		"--opt", "volcengine-ark-video-dubbing.target_language=ja",
		"--dry-run", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("dry-run: code=%d stderr=%s", code, errb.String())
	}
	var payload struct {
		Format string `json:"format"`
		Plan   struct {
			Protocol        string            `json:"protocol"`
			MediaTransports map[string]string `json:"mediaTransports"`
			Notes           []string          `json:"notes"`
			Body            map[string]any    `json:"body"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-gen-plan@1" || payload.Plan.Protocol != "volcengine-ark-video-dubbing" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Plan.MediaTransports["video"] != "url" || payload.Plan.MediaTransports["subtitle"] != "url" {
		t.Fatalf("mediaTransports = %v", payload.Plan.MediaTransports)
	}
	dc, _ := payload.Plan.Body["dubbing_config"].(map[string]any)
	custom, _ := dc["custom_subtitle"].(map[string]any)
	if dc["target_language"] != "ja" || custom["format"] != "srt" || !strings.HasPrefix(custom["url"].(string), "data:application/x-subrip;base64,") {
		t.Fatalf("dubbing_config = %v", dc)
	}
	noted := false
	for _, n := range payload.Plan.Notes {
		if strings.Contains(n, "would be uploaded to object storage on demand") {
			noted = true
		}
	}
	if !noted {
		t.Fatalf("notes = %v", payload.Plan.Notes)
	}

	// missing target_language is rejected locally with a hint
	out.Reset()
	errb.Reset()
	code = run([]string{
		"gen", "video", "--provider", "dub", "--model", "doubao-seed-audio-1-5-261128",
		"--video-ref", "https://cdn.example.test/clip.mp4", "--dry-run",
	}, &out, &errb)
	if code != ExitError || !strings.Contains(errb.String(), "target_language") {
		t.Fatalf("missing target_language: code=%d err=%s", code, errb.String())
	}
}
