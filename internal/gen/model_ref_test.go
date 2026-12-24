package gen

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSplitModelScheme(t *testing.T) {
	p, m, ok := SplitModelScheme("maas-chat://dashscope/qwen3.8-flash")
	if !ok || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("split = %q %q %v", p, m, ok)
	}
	if _, _, ok := SplitModelScheme("maas-chat/dashscope/qwen3.8-flash"); ok {
		t.Fatal("legacy slash form must not parse as a scheme")
	}
	if _, _, ok := SplitModelScheme("://x"); ok {
		t.Fatal("empty provider must not parse")
	}
}

func TestResolveTargetAcceptsProviderScheme(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"maas-chat": {Protocol: "maas-chat", Models: []string{"dashscope/qwen3.8-flash"}},
		},
	}
	ref := "maas-chat://dashscope/qwen3.8-flash"
	p, m, err := ResolveTarget(cfg, protocol.CapabilityText, "", ref)
	if err != nil || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("scheme target = %q %q (%v)", p, m, err)
	}
	p, m, err = ResolveTarget(cfg, protocol.CapabilityText, "maas-chat", ref)
	if err != nil || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("explicit provider + scheme = %q %q (%v)", p, m, err)
	}
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityText, "other", ref); err == nil || !strings.Contains(err.Error(), "does not match --provider") {
		t.Fatalf("mismatched provider err = %v", err)
	}
	// Legacy <provider>/<model> stays accepted.
	p, m, err = ResolveTarget(cfg, protocol.CapabilityText, "", "maas-chat/dashscope/qwen3.8-flash")
	if err != nil || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("legacy target = %q %q (%v)", p, m, err)
	}
	// defaults may use either form.
	cfg.Models.Defaults = map[string]string{"text": ref}
	p, m, err = ResolveTarget(cfg, protocol.CapabilityText, "", "")
	if err != nil || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("default scheme target = %q %q (%v)", p, m, err)
	}
	cfg.Models.Defaults = map[string]string{"text": "maas-chat/dashscope/qwen3.8-flash"}
	p, m, err = ResolveTarget(cfg, protocol.CapabilityText, "", "")
	if err != nil || p != "maas-chat" || m != "dashscope/qwen3.8-flash" {
		t.Fatalf("default legacy target = %q %q (%v)", p, m, err)
	}
}
