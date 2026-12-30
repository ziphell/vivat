package mcp

import (
	"strings"
	"testing"
)

func TestModelsActionFilterEmptyReturnsBundledProviders(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	for action, want := range map[string]string{
		"cutout":         "volcengine-mediakit-remove-image-background",
		"image-enhance":  "volcengine-mediakit-enhance-image",
		"video-matte":    "volcengine-mediakit-matte-video",
		"video-enhance":  "volcengine-mediakit-enhance-video",
		"voice-separate": "volcengine-mediakit-separate-voice",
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
