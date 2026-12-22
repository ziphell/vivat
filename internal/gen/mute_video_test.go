package gen

import (
	"context"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestMuteVideoRefsFlagHandling(t *testing.T) {
	// A URL video cannot be muted locally: fail with an actionable message and
	// still strip the host flag so it never leaks to providers.
	req := Request{
		Videos: []protocol.MediaReference{{Kind: "video", URL: "https://example.test/a.mp4"}},
		Extra:  map[string]any{"muteVideoRefs": true, "other": "keep"},
	}
	err := muteVideoRefs(context.Background(), &req)
	if err == nil || !strings.Contains(err.Error(), "cannot process a URL video reference") {
		t.Fatalf("URL video err = %v", err)
	}
	if _, exists := req.Extra["muteVideoRefs"]; exists || req.Extra["other"] != "keep" {
		t.Fatalf("extra after flag handling = %#v", req.Extra)
	}
	// Without the flag nothing is touched.
	plain := Request{Extra: map[string]any{"other": "keep"}}
	if err := muteVideoRefs(context.Background(), &plain); err != nil || plain.Extra["other"] != "keep" {
		t.Fatalf("plain request = %#v (%v)", plain.Extra, err)
	}
	// Dry-run only strips the flag (no Chromium / remux during planning).
	dry := Request{
		DryRun: true,
		Videos: []protocol.MediaReference{{Kind: "video", DataURL: "data:video/mp4;base64,AAAA"}},
		Extra:  map[string]any{"muteVideoRefs": true},
	}
	if err := muteVideoRefs(context.Background(), &dry); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if _, exists := dry.Extra["muteVideoRefs"]; exists {
		t.Fatalf("dry-run extra still has flag: %#v", dry.Extra)
	}
}

func TestRequestContentKeyIncludesMuteVideoRefs(t *testing.T) {
	base := Request{Capability: protocol.CapabilityAudio, ProviderID: "p", Model: "m", Prompt: "x"}
	withMute := base
	withMute.Extra = map[string]any{"muteVideoRefs": true}
	if requestContentKey(base) == requestContentKey(withMute) {
		t.Fatal("requestContentKey must differ when muteVideoRefs is set")
	}
}

func TestRequestContentKeyDistinguishesGenerateAudioTriState(t *testing.T) {
	base := Request{Capability: protocol.CapabilityVideo, ProviderID: "p", Model: "m", Prompt: "x"}
	falseVal := false
	trueVal := true
	falseReq := base
	falseReq.GenerateAudio = &falseVal
	trueReq := base
	trueReq.GenerateAudio = &trueVal
	k0, kf, kt := requestContentKey(base), requestContentKey(falseReq), requestContentKey(trueReq)
	if k0 == kf || k0 == kt || kf == kt {
		t.Fatalf("content keys collide: nil=%s false=%s true=%s", k0, kf, kt)
	}
}
