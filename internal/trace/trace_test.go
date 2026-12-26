package trace

import (
	"strings"
	"testing"
)

func TestSummarizeBodyKeepsMediaBase64AndRedactsCredentials(t *testing.T) {
	b64 := strings.Repeat("A", 400)
	body := `{"api_key":"secret","image":{"data":"` + b64 + `"},"url":"data:image/jpeg;base64,` + b64 + `","note":"` + strings.Repeat("prose ", 200) + `"}`
	summary, ok := SummarizeBody([]byte(body), "application/json").(map[string]any)
	if !ok {
		t.Fatalf("summary type = %T", SummarizeBody([]byte(body), "application/json"))
	}
	if summary["api_key"] != "<redacted>" {
		t.Fatalf("api_key = %v, want <redacted>", summary["api_key"])
	}
	if image, ok := summary["image"].(map[string]any); !ok || image["data"] != b64 {
		t.Fatalf("raw base64 image = %#v", summary["image"])
	}
	if url, _ := summary["url"].(string); !strings.HasPrefix(url, "data:image/jpeg;base64,") || !strings.HasSuffix(url, b64) {
		t.Fatalf("data URL image = %q", summary["url"])
	}
	if note, _ := summary["note"].(string); !strings.Contains(note, "chars)") {
		t.Fatalf("long non-media text was not truncated: %q", summary["note"])
	}
}

func TestSummarizeBodySummarizesBinaryResponse(t *testing.T) {
	summary := SummarizeBody([]byte{0x89, 'P', 'N', 'G', 0x00, 0x01}, "image/png")
	if summary != "<binary 6 bytes>" {
		t.Fatalf("binary summary = %#v", summary)
	}
}
