package gen

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSelectorContextExposesInputVideoResolutionAndFPS(t *testing.T) {
	req := Request{
		Capability: protocol.CapabilityVideo,
		Videos: []protocol.MediaReference{{
			URL: "https://cdn.example/in.mp4",
			Metadata: map[string]any{
				protocol.MediaWidthKey:  1920.0,
				protocol.MediaHeightKey: 1080.0,
				protocol.MediaFPSKey:    30.0,
			},
		}},
	}
	ctx := selectorContext(req, "", nil, pricing.Usage{})
	if ctx["input_resolution"] != "1080p" || ctx["fps"] != "30" {
		t.Fatalf("selector ctx = %#v", ctx)
	}
	// Explicit provider fps overrides the probed input fps.
	req.ProviderOptions = map[string]map[string]any{"p": {"fps": 60.0}}
	ctx = selectorContext(req, "", nil, pricing.Usage{})
	if ctx["fps"] != "60" {
		t.Fatalf("fps override = %#v", ctx)
	}
}
