package mcp

import (
	"strings"
	"testing"
)

func TestModelsActionFilterEmptyReturnsBundledProviders(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	for action, want := range map[string]string{
		"cutout":         "vivat-api-cloud-cutout",
		"image-enhance":  "vivat-api-cloud-image-enhance",
		"video-matte":    "vivat-api-cloud-video-matte",
		"video-enhance":  "vivat-api-cloud-video-enhance",
		"voice-separate": "vivat-api-cloud-separate-voice",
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
