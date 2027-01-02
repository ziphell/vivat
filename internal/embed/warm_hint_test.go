package embed

import (
	"strings"
	"testing"
)

func TestWebGPUUnavailableHint(t *testing.T) {
	for _, msg := range []string{
		"Error: WebGPU is not available in this Chromium: the q4 embedding model requires the WebGPU execution provider",
		"Error: WebGPU adapter unavailable in this Chromium: the q4 embedding model cannot run on the WASM execution provider",
	} {
		got := webgpuUnavailableHint(msg)
		if !strings.Contains(got, "vivat browser install") || !strings.Contains(got, "vivat browser status") {
			t.Fatalf("hint for %q = %q", msg, got)
		}
	}
	if got := webgpuUnavailableHint("some other failure"); got != "" {
		t.Fatalf("unexpected hint for unrelated error: %q", got)
	}
}
