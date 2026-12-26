package vindex

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// orthogonalEmbedder maps query texts to [0,1] and documents to [1,0] (OCR
// cue) or [0,0,1] (everything else), so only hybrid keyword matching can
// surface the OCR cue in the test below.
func orthogonalEmbedder(dim int) EmbedFunc {
	return func(_ context.Context, job embed.Job, opts embed.Options) (*embed.Result, error) {
		d := opts.Dim
		if d <= 0 {
			d = dim
		}
		res := &embed.Result{Engine: "local", Model: embed.DefaultModel, Dim: d}
		for _, text := range job.Texts {
			v := make([]float32, d)
			switch {
			case strings.HasPrefix(text, embed.QueryPrefix):
				v[1] = 1
			case strings.Contains(text, "画面暗号"):
				v[0] = 1
			default:
				v[2] = 1
			}
			res.Vectors = append(res.Vectors, v)
		}
		return res, nil
	}
}

func TestOCRAndASRTranscriptsCoexistAndIndex(t *testing.T) {
	home := t.TempDir()
	store := assets.NewStore(home)
	video, err := store.PutBytes([]byte("video-bytes"), "video/mp4", assets.Source{Kind: "upload", Name: "drama.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	// OCR job + saved SRT subtitle asset tied to the same video.
	ocrSRT, err := store.PutBytes([]byte("1\n00:00:25,250 --> 00:00:26,400\n画面暗号出现\n"), assets.MimeSRT,
		assets.Source{Kind: "ocr", Name: "drama.ocr.srt", Parent: video.ID, JobID: "job_ocr1", Model: "pp-ocrv6-small"})
	if err != nil {
		t.Fatal(err)
	}
	ocrTr := protocol.TranscriptionResult{Segments: []protocol.TranscriptionSegment{
		{StartMs: 25250, EndMs: 26400, Text: "画面暗号出现"},
	}}
	ocrRaw, _ := json.Marshal(map[string]any{"status": "succeeded", "text": "画面暗号出现", "transcription": ocrTr})
	if err := jobs.NewStore(home).Save(jobs.Job{
		ID: "job_ocr1", Kind: "generate", Capability: "ocr", Status: jobs.StatusSucceeded,
		Provider: "local", Protocol: "local-ocr", Model: "pp-ocrv6-small",
		Result: ocrRaw, Assets: []string{ocrSRT.ID}, InputAssets: []string{video.ID},
	}); err != nil {
		t.Fatal(err)
	}
	// ASR transcription job for the same source video; its timed segment coexists.
	asrText, err := store.PutBytes([]byte("声音线索不同"), "text/plain",
		assets.Source{Kind: "generate", Name: "drama.asr.txt", JobID: "job_asr1", Model: "sensevoice-small"})
	if err != nil {
		t.Fatal(err)
	}
	asrTr := protocol.TranscriptionResult{Segments: []protocol.TranscriptionSegment{
		{StartMs: 25300, EndMs: 26500, Text: "声音线索不同"},
	}}
	asrRaw, _ := json.Marshal(map[string]any{"status": "succeeded", "text": "声音线索不同", "transcription": asrTr})
	if err := jobs.NewStore(home).Save(jobs.Job{
		ID: "job_asr1", Kind: "generate", Capability: "transcription", Status: jobs.StatusSucceeded,
		Provider: "local", Protocol: "local-sensevoice", Model: "sensevoice-small",
		Result: asrRaw, Assets: []string{asrText.ID}, InputAssets: []string{video.ID},
	}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	fn := orthogonalEmbedder(128)
	ix, stats, err := Sync(ctx, home, fn, SyncOptions{Dim: 128})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	// Only the two timed segment records belong in the index: the OCR SRT and
	// ASR text assets are skipped as plain text chunks.
	if stats.Records != 2 || len(ix.Records) != 2 {
		t.Fatalf("records = %d (%+v), want 2: %+v", len(ix.Records), stats, ix.Records)
	}
	engines := map[string]string{}
	for _, r := range ix.Records {
		if r.Kind != KindTranscript {
			t.Fatalf("unexpected non-transcript record: %+v", r)
		}
		if r.AssetID != video.ID {
			t.Fatalf("record %s asset = %q, want source video %q", r.ID, r.AssetID, video.ID)
		}
		if !strings.HasPrefix(r.ID, "job:job_ocr1:") && !strings.HasPrefix(r.ID, "job:job_asr1:") {
			t.Fatalf("unexpected record id %q", r.ID)
		}
		engines[r.ID] = r.Engine
	}
	if engines["job:job_ocr1:seg:0"] != "ocr" || engines["job:job_asr1:seg:0"] != "asr" {
		t.Fatalf("engines = %v, want both ocr and asr", engines)
	}
	info, err := Inspect(home)
	if err != nil {
		t.Fatal(err)
	}
	if info.Records != 2 || info.Kinds[KindTranscript] != 2 || info.Pending != 0 || info.Orphaned != 0 {
		t.Fatalf("inspect = %+v", info)
	}

	// Hybrid keyword search finds the OCR cue by its snippet even when the
	// vector similarity is orthogonal; the hit carries engine=ocr and atSec.
	hits, err := Search(ctx, home, fn, "画面暗号", SearchOptions{Limit: 5, Hybrid: true, MinScore: 0.4})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	foundOCR := false
	for _, h := range hits {
		if h.Kind == KindTranscript && h.Engine == "ocr" {
			foundOCR = true
			if !h.Keyword || h.AssetID != video.ID || h.AtSec != 25.25 || h.Text != "画面暗号出现" || h.Asset == nil {
				t.Fatalf("OCR hybrid hit = %+v", h)
			}
		}
	}
	if !foundOCR {
		t.Fatalf("hybrid search did not return OCR cue: %+v", hits)
	}
}
