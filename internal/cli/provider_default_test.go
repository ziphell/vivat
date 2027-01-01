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

func TestProviderAddFixedToolAutoModelAndActionDiscovery(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())

	// Before configuring anything, models list --action exposes bundled providers.
	code, out, errOut := runCLI(t, "models", "list", "--action", "video-enhance", "--json")
	if code != ExitOK || !strings.Contains(out, "bundledProviders") || !strings.Contains(out, "vivat-api-toolkit-video-enhance") {
		t.Fatalf("empty action discovery exit=%d out=%s err=%s", code, out, errOut)
	}

	// A fixed tool without a model parameter gets an implicit model entry.
	code, out, errOut = runCLI(t, "provider", "add", "toolkit-enhance-video", "--protocol", "vivat-api-toolkit-video-enhance", "--key", "k", "--json")
	if code != ExitOK {
		t.Fatalf("provider add exit=%d out=%s err=%s", code, out, errOut)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Providers["toolkit-enhance-video"]
	if len(p.Models) != 1 || p.Models[0] != "vivat-api-toolkit-video-enhance" {
		t.Fatalf("fixed tool models = %v", p.Models)
	}

	// The implicit model is discoverable and action-resolvable.
	code, out, errOut = runCLI(t, "models", "list", "--action", "video-enhance", "--json")
	if code != ExitOK || !strings.Contains(out, "toolkit-enhance-video://vivat-api-toolkit-video-enhance") {
		t.Fatalf("configured action discovery exit=%d out=%s err=%s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "gen", "video", "--action", "video-enhance", "--video-ref", "https://cdn.example/a.mp4", "--dry-run", "--json")
	if code != ExitOK || !strings.Contains(out, "/v1/tools/invoke") || !strings.Contains(out, "vivat/toolkit-video-enhance") {
		t.Fatalf("fixed tool action dry-run exit=%d out=%s err=%s", code, out, errOut)
	}
}
