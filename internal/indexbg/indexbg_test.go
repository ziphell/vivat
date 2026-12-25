package indexbg

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestTriggerDisabledByDefaultAndWithoutModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if Enabled(home) || TriggerIfEnabled(home) {
		t.Fatal("autoIndex must be off by default")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Embed.AutoIndex = true
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	// Opted in, but the embedding model/runtime is not installed: no helper.
	if Enabled(home) || TriggerIfEnabled(home) {
		t.Fatal("autoIndex must wait for the embedding model + runtime to be installed")
	}
}
