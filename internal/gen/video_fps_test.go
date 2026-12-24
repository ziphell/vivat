package gen

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestRequestContentKeyDistinguishesVideoFPS(t *testing.T) {
	base := Request{
		Capability: protocol.CapabilityText, ProviderID: "p", Model: "m", Prompt: "describe",
		Videos:   []protocol.MediaReference{{Kind: "video", URL: "https://example.test/a.mp4"}},
		VideoFPS: 1,
	}
	other := base
	other.VideoFPS = 2
	if k1, k2 := requestContentKey(base), requestContentKey(other); k1 == k2 {
		t.Fatalf("video fps must participate in request key: %s", k1)
	}
}
