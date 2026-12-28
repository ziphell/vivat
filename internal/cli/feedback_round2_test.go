package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenHelpAndMountTargets(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"gen", "--help"}, &out, &errb); code != ExitOK {
		t.Fatalf("gen --help exit=%d err=%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "Examples:") || !strings.Contains(out.String(), "gen image|video|audio|transcription|text") {
		t.Fatalf("gen --help output unexpected:\n%s", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "video", "--help"}, &out, &errb); code != ExitOK {
		t.Fatalf("gen video --help exit=%d err=%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "--first-frame work/img/00a.png") || !strings.Contains(out.String(), "--prompt-file") {
		t.Fatalf("gen video --help lacks examples:\n%s", out.String())
	}
}

func TestModelsListBrief(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	t.Setenv("BRIEF_TEST_KEY", "dummy")
	var out, errb bytes.Buffer
	if code := run([]string{"provider", "add", "p1", "--protocol", "openai-images", "--key-env", "BRIEF_TEST_KEY", "--model", "gpt-image-1"}, &out, &errb); code != ExitOK {
		t.Fatalf("provider add exit=%d err=%s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"models", "list", "--brief", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("models --brief exit=%d err=%s", code, errb.String())
	}
	var payload struct {
		Brief  bool `json:"brief"`
		Models []struct {
			ID           string   `json:"id"`
			Capabilities []string `json:"capabilities"`
		} `json:"models"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || !payload.Brief || len(payload.Models) != 1 {
		t.Fatalf("models --brief payload = %s (%v)", out.String(), err)
	}
	if strings.Contains(out.String(), "protocolParams") {
		t.Fatalf("brief output must not carry protocolParams: %s", out.String())
	}
	// The default view is compact too (no protocolParams); --full brings the metadata back.
	out.Reset()
	if code := run([]string{"models", "list", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("models list exit=%d err=%s", code, errb.String())
	}
	var compact struct {
		Compact bool   `json:"compact"`
		Raw     string `json:"-"`
	}
	if err := json.Unmarshal(out.Bytes(), &compact); err != nil || !compact.Compact {
		t.Fatalf("default models list should be compact: %s (%v)", out.String(), err)
	}
	if strings.Contains(out.String(), "protocolParams") {
		t.Fatalf("default models list must not carry protocolParams: %s", out.String())
	}
	out.Reset()
	if code := run([]string{"models", "list", "--full", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("models list --full exit=%d err=%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "\"full\": true") && !strings.Contains(out.String(), "\"full\":true") {
		t.Fatalf("models --full should mark full: %s", out.String())
	}
}

func TestTimelineVocabularyReferenceAndComponentsAddressing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	var out, errb bytes.Buffer
	if code := run([]string{"timeline", "vocabulary", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("vocabulary exit=%d err=%s", code, errb.String())
	}
	var vocab struct {
		Reference string `json:"reference"`
		Catalog   []struct {
			Op     string         `json:"op"`
			Fields map[string]any `json:"fields"`
			Notes  []string       `json:"notes"`
		} `json:"commandCatalog"`
	}
	if err := json.Unmarshal(out.Bytes(), &vocab); err != nil {
		t.Fatalf("vocabulary json: %v", err)
	}
	if !strings.Contains(vocab.Reference, "set_transition") || !strings.Contains(vocab.Reference, "chroma") || !strings.Contains(vocab.Reference, "set_mask") {
		t.Fatalf("reference missing key sections (len %d)", len(vocab.Reference))
	}
	foundUpdate, foundTransition := false, false
	for _, c := range vocab.Catalog {
		switch c.Op {
		case "update_overlay":
			foundUpdate = c.Fields["change"] != nil && len(c.Notes) > 0
		case "set_transition":
			foundTransition = len(c.Notes) > 0
		}
	}
	if !foundUpdate || !foundTransition {
		t.Fatalf("catalog missing notes/change: update=%v transition=%v", foundUpdate, foundTransition)
	}

	// timeline components accepts a project name like timeline state does.
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "create", "色卡变装", "--width", "320", "--height", "240", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("create exit=%d err=%s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"timeline", "components", "色卡变装", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("components by project name exit=%d err=%s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	// timeline analyze given a media file points at recording analyze.
	media := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(media, []byte("not a timeline"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"timeline", "analyze", media}, &out, &errb); code == ExitOK {
		t.Fatal("timeline analyze on an mp4 should fail")
	}
	if msg := errb.String(); !strings.Contains(msg, "recording analyze") {
		t.Fatalf("analyze mp4 error should point at recording analyze: %s", msg)
	}
}
