package asr

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// TestTranscribeLocalE2E drives the real render host page with the installed
// model. Skipped unless VIVAT_ASR_E2E=1 and VIVAT_ASR_AUDIO points at a wav.
func TestTranscribeLocalE2E(t *testing.T) {
	if os.Getenv("VIVAT_ASR_E2E") != "1" {
		t.Skip("set VIVAT_ASR_E2E=1 and VIVAT_ASR_AUDIO=<wav> to run the local ASR e2e test")
	}
	audio := os.Getenv("VIVAT_ASR_AUDIO")
	if audio == "" {
		t.Fatal("VIVAT_ASR_AUDIO is required with VIVAT_ASR_E2E=1")
	}
	host, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	defer host.Close()

	res, err := TranscribeLocal(context.Background(), host, audio, Options{
		Language: os.Getenv("VIVAT_ASR_LANG"),
		Timeout:  4 * time.Minute,
	})
	if err != nil {
		t.Fatalf("TranscribeLocal: %v", err)
	}
	t.Logf("text=%q lang=%q emotion=%q event=%q duration=%.2fs chunks=%v timings=%+v queuedMs=%d segments=%v",
		res.Text, res.Language, res.Emotion, res.Event, res.Duration, res.Chunks, res.Timings, res.QueuedMs, res.Segments)
	if os.Getenv("VIVAT_ASR_EXPECT_EMPTY") == "1" {
		if strings.TrimSpace(res.Text) != "" || len(res.Chunks) != 0 {
			t.Fatalf("expected empty transcript for non-speech, got text=%q chunks=%v", res.Text, res.Chunks)
		}
		return
	}
	if strings.TrimSpace(res.Text) == "" {
		t.Fatal("empty transcript")
	}
	if want := os.Getenv("VIVAT_ASR_EXPECT"); want != "" && !strings.Contains(res.Text, want) {
		t.Fatalf("transcript %q does not contain %q", res.Text, want)
	}
	if len(res.Segments) == 0 {
		t.Fatal("expected at least one segment")
	}
	for i, s := range res.Segments {
		if s.Text == "" || s.End < s.Start {
			t.Fatalf("bad segment[%d]: %+v", i, s)
		}
	}
}
