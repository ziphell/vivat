package mcp

import (
	"strings"
	"testing"
)

func TestModelsActionFilterEmptyReturnsBundledProviders(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	for action, want := range map[string]string{
		"cutout":         "vivat-api-toolkit-cutout",
		"image-enhance":  "vivat-api-toolkit-image-enhance",
		"video-matte":    "vivat-api-toolkit-video-matte",
		"video-enhance":  "vivat-api-toolkit-video-enhance",
		"voice-separate": "vivat-api-toolkit-separate-voice",
	} {
		out, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{"action": action})
		if isErr {
			t.Fatalf("%s: unexpected tool error: %s", action, out)
		}
		if !strings.Contains(out, "bundledProviders") || !strings.Contains(out, want) {
			t.Fatalf("%s: missing bundled provider %s in %s", action, want, out)
		}
	}
}
