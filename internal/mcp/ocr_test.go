package mcp

import (
	"strings"
	"testing"
)

func TestOCRToolRegisteredAndValidatesInput(t *testing.T) {
	if _, ok := BuildHandlers()["vivat_ocr"]; !ok {
		t.Fatal("vivat_ocr handler is not registered")
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_ocr", map[string]any{}); !isErr || !strings.Contains(text, "media") {
		t.Fatalf("vivat_ocr without media = %s (isErr=%v)", text, isErr)
	}
	if text, isErr := callTool(t, []string{"core"}, "vivat_ocr", map[string]any{"media": "C:/definitely/missing.mp4"}); !isErr || !strings.Contains(text, "error") {
		t.Fatalf("vivat_ocr missing file = %s (isErr=%v)", text, isErr)
	}
}

func TestModelsListsOCRAndRejectsUnknownOCRModel(t *testing.T) {
	text, isErr := callTool(t, []string{"core"}, "vivat_models", map[string]any{})
	if isErr || !strings.Contains(text, `"ocr"`) || !strings.Contains(text, "pp-ocrv6-small") {
		t.Fatalf("vivat_models should list local OCR models: %s", text)
	}
	text, isErr = callTool(t, []string{"core"}, "vivat_models", map[string]any{"action": "install", "target": "ocr", "id": "nope"})
	if !isErr || !strings.Contains(text, "unknown local OCR model") {
		t.Fatalf("vivat_models install ocr nope = %s (isErr=%v)", text, isErr)
	}
}
