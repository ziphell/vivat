package cli

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestProviderAddDefaultSetsGlobalDefault(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	code, out, errOut := runCLI(t, "provider", "add", "deepseek", "--protocol", "deepseek-chat", "--key", "sk-test", "--model", "deepseek-chat", "--default", "text=deepseek-chat", "--json")
	if code != ExitOK {
		t.Fatalf("provider add exit=%d out=%s err=%s", code, out, errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Models.Defaults["text"] != "deepseek/deepseek-chat" {
		t.Fatalf("models.defaults.text = %q", cfg.Models.Defaults["text"])
	}
	// A pre-qualified value is kept as written; the text output names the default.
	code, out, errOut = runCLI(t, "provider", "add", "ark", "--protocol", "volcengine-ark-video", "--key", "k", "--model", "seedream-5-lite", "--default", "image=ark/seedream-5-lite")
	if code != ExitOK {
		t.Fatalf("provider add ark exit=%d out=%s err=%s", code, out, errOut)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Models.Defaults["image"] != "ark/seedream-5-lite" {
		t.Fatalf("models.defaults.image = %q", cfg.Models.Defaults["image"])
	}
	if !strings.Contains(out, "defaults: image=ark/seedream-5-lite") {
		t.Fatalf("text output missing defaults line: %s", out)
	}
}
