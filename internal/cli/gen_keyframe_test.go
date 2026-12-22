package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestGenKeyframeRoleFlagsDryRun(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-video", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"seedance-pro"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := run([]string{
		"gen", "video", "--provider", "ark", "--model", "seedance-pro", "--prompt", "a cat",
		"--first-frame", "https://example.test/first.png",
		"--last-frame", "https://example.test/last.png",
		"--ref", "https://example.test/ref.png",
		"--dry-run", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	text := out.String()
	for _, want := range []string{"first_frame", "last_frame", "reference_image"} {
		if !strings.Contains(text, want) {
			t.Fatalf("plan missing role %q: %s", want, text)
		}
	}
	// Inline --ref role prefix is accepted too.
	out.Reset()
	errb.Reset()
	code = run([]string{
		"gen", "video", "--provider", "ark", "--model", "seedance-pro", "--prompt", "a cat",
		"--ref", "last_frame:https://example.test/last.png",
		"--dry-run", "--json",
	}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), "last_frame") {
		t.Fatalf("inline role: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	// Canonical role= prefix form.
	out.Reset()
	errb.Reset()
	code = run([]string{
		"gen", "video", "--provider", "ark", "--model", "seedance-pro", "--prompt", "a cat",
		"--ref", "first_frame=https://example.test/first.png",
		"--ref", "last_frame=https://example.test/last.png",
		"--dry-run", "--json",
	}, &out, &errb)
	if code != ExitOK || !strings.Contains(out.String(), "first_frame") || !strings.Contains(out.String(), "last_frame") {
		t.Fatalf("role= refs: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
}
