package trace

import (
	"strings"
	"testing"
)

func TestSummarizeMediaModes(t *testing.T) {
	dataURL := "data:image/png;base64," + strings.Repeat("QUJD", 500)
	rawBase64 := strings.Repeat("QUJD", 400)

	t.Setenv("VIVAT_TRACE_MEDIA", "")
	if got, _ := SummarizeValue(dataURL, 0).(string); got != dataURL {
		t.Fatalf("default mode altered media: len=%d", len(got))
	}

	t.Setenv("VIVAT_TRACE_MEDIA", "summary")
	got, _ := SummarizeValue(dataURL, 0).(string)
	if !strings.HasPrefix(got, "<media image/png ") || len(got) > 100 || strings.Contains(got, "QUJDQUJD") {
		t.Fatalf("summary data URL = %q", got)
	}
	gotRaw, _ := SummarizeValue(rawBase64, 0).(string)
	if !strings.HasPrefix(gotRaw, "<media base64 ") || len(gotRaw) > 100 {
		t.Fatalf("summary raw base64 = %q", gotRaw)
	}

	t.Setenv("VIVAT_TRACE_MEDIA", "omit")
	if got, _ := SummarizeValue(dataURL, 0).(string); got != "<media omitted>" {
		t.Fatalf("omit = %q", got)
	}
	if got, _ := SummarizeValue(rawBase64, 0).(string); got != "<media omitted>" {
		t.Fatalf("omit raw = %q", got)
	}
}
