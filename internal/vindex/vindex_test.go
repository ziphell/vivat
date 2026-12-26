package vindex

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/vector"
)

// mockEmbedder returns deterministic unit vectors: keywords select a basis
// dimension (猫→0, 车→1, 天气→2, 狗→3); images get the last dimension.
type mockEmbedder struct{ calls int }

func (m *mockEmbedder) fn(_ context.Context, job embed.Job, opts embed.Options) (*embed.Result, error) {
	m.calls++
	dim := opts.Dim
	vec := func(text string) []float32 {
		v := make([]float32, dim)
		for i, k := range []string{"猫", "车", "天气", "狗"} {
			if strings.Contains(text, k) {
				v[i] = 1
			}
		}
		var s float32
		for _, x := range v {
			s += x * x
		}
		if s == 0 {
			v[dim-1] = 1
			return v
		}
		for i := range v {
			v[i] /= sqrt32(s)
		}
		return v
	}
	res := &embed.Result{Engine: "local", Model: embed.DefaultModel, Dim: dim}
	for _, t := range job.Texts {
		res.Vectors = append(res.Vectors, vec(t))
	}
	for range job.Images {
		v := make([]float32, dim)
		v[dim-1] = 1
		res.Vectors = append(res.Vectors, v)
	}
	return res, nil
}

func sqrt32(x float32) float32 {
	if x <= 0 {
		return 1
	}
	z := x
	for i := 0; i < 20; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}

func seedLibrary(t *testing.T, home string) map[string]assets.Asset {
	t.Helper()
	store := assets.NewStore(home)
	out := map[string]assets.Asset{}
	put := func(key string, data []byte, mime string, src assets.Source) {
		t.Helper()
		a, err := store.PutBytes(data, mime, src)
		if err != nil {
			t.Fatal(err)
		}
		out[key] = a
	}
	put("photo", []byte("img-upload-photo"), "image/png", assets.Source{Kind: "upload", Name: "photo.png"})
	put("cat", []byte("img-gen-cat"), "image/png", assets.Source{Kind: "generate", Model: "seedream", JobID: "job_p1", Prompt: "一只可爱的猫咪在窗边晒太阳"})
	put("car", []byte("汽车保养记录：更换机油和轮胎"), "text/plain", assets.Source{Kind: "upload", Name: "car-notes.txt"})

	// transcription job with two timed segments + its text asset (should be indexed from the job segments, not chunked as a text asset).
	tr := protocol.TranscriptionResult{
		Language: "zh",
		Segments: []protocol.TranscriptionSegment{
			{StartMs: 0, EndMs: 1200, Text: "今天的天气很好"},
			{StartMs: 1200, EndMs: 2400, Text: "我们去散步吧"},
		},
	}
	raw, _ := json.Marshal(map[string]any{"status": "succeeded", "text": "今天的天气很好\n我们去散步吧", "transcription": tr})
	put("audio", []byte("audio-source-bytes"), "audio/mpeg", assets.Source{Kind: "upload", Name: "talk.mp3"})
	put("transcriptText", []byte("今天的天气很好\n我们去散步吧"), "text/plain", assets.Source{Kind: "generate", JobID: "job_t1", Provider: "local", Protocol: "local-sensevoice", Model: "sensevoice-small"})
	if err := jobs.NewStore(home).Save(jobs.Job{
		ID: "job_t1", Kind: "generate", Capability: "transcription", Status: jobs.StatusSucceeded,
		Provider: "local", Protocol: "local-sensevoice", Model: "sensevoice-small", Result: raw,
		Assets: []string{out["transcriptText"].ID}, InputAssets: []string{out["audio"].ID},
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSyncIncrementalAndSearch(t *testing.T) {
	home := t.TempDir()
	ids := seedLibrary(t, home)
	m := &mockEmbedder{}
	ctx := context.Background()

	// First sync: 2 images + 1 prompt + 1 text chunk + 2 transcript segments.
	ix, stats, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil {
		t.Fatalf("Sync 1: %v", err)
	}
	if stats.Desired != 6 || stats.Added != 6 || stats.EmbeddedTexts != 4 || stats.EmbeddedImages != 2 || stats.Records != 6 {
		t.Fatalf("stats1 = %+v", stats)
	}
	if len(ix.Records) != 6 {
		t.Fatalf("index records = %d, want 6", len(ix.Records))
	}
	info, err := Inspect(home)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Exists || info.Records != 6 || info.Dim != 128 || info.Model != embed.DefaultModel {
		t.Fatalf("inspect = %+v", info)
	}
	if info.Pending != 0 || info.Orphaned != 0 {
		t.Fatalf("fresh index should have no pending/orphaned records: %+v", info)
	}
	wantKinds := map[string]int{KindImage: 2, KindPrompt: 1, KindText: 1, KindTranscript: 2}
	for k, n := range wantKinds {
		if info.Kinds[k] != n {
			t.Fatalf("kinds = %v, want %v", info.Kinds, wantKinds)
		}
	}
	firstCalls := m.calls

	// Second sync with no library change: no embedding calls, everything skipped.
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil {
		t.Fatalf("Sync 2: %v", err)
	}
	if m.calls != firstCalls || stats.Added != 0 || stats.Skipped != 6 || stats.EmbeddedTexts != 0 || stats.EmbeddedImages != 0 {
		t.Fatalf("stats2 = %+v calls=%d→%d", stats, firstCalls, m.calls)
	}

	// Add a new text asset: only that record is embedded.
	store := assets.NewStore(home)
	dog, err := store.PutBytes([]byte("狗的饲养方法：每天遛狗两次"), "text/plain", assets.Source{Kind: "upload", Name: "dog.txt"})
	if err != nil {
		t.Fatal(err)
	}
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil {
		t.Fatalf("Sync 3: %v", err)
	}
	if stats.Desired != 7 || stats.Added != 1 || stats.EmbeddedTexts != 1 || stats.Removed != 0 {
		t.Fatalf("stats3 = %+v", stats)
	}

	// Delete the car notes asset: its record is pruned without embedding.
	if err := store.Delete(ids["car"].ID); err != nil {
		t.Fatal(err)
	}
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil {
		t.Fatalf("Sync 4: %v", err)
	}
	if stats.Desired != 6 || stats.Removed != 1 || stats.Records != 6 || stats.EmbeddedTexts != 0 {
		t.Fatalf("stats4 = %+v", stats)
	}
	_ = dog

	// Search: "猫咪" → prompt record of the generated cat image.
	hits, err := Search(ctx, home, m.fn, "可爱的猫咪", SearchOptions{Limit: 5})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) == 0 {
		t.Fatal("no hits")
	}
	top := hits[0]
	if top.Kind != KindPrompt || top.JobID != "job_p1" || top.AssetID != ids["cat"].ID || !strings.Contains(top.Text, "猫咪") {
		t.Fatalf("cat hit = %+v", top)
	}
	if top.Asset == nil || top.Asset.ID != ids["cat"].ID {
		t.Fatalf("hit asset not enriched: %+v", top.Asset)
	}
	if top.Rank != 1 || top.Score < 0.99 {
		t.Fatalf("rank/score = %d %v", top.Rank, top.Score)
	}

	// Transcript search: "天气" → first segment with atSec 0, kind filter works.
	hits, err = Search(ctx, home, m.fn, "今天天气如何", SearchOptions{Limit: 3, Kinds: []string{KindTranscript}})
	if err != nil {
		t.Fatalf("Search transcript: %v", err)
	}
	if len(hits) == 0 || hits[0].Kind != KindTranscript || hits[0].AtSec != 0 || hits[0].JobID != "job_t1" || hits[0].Text != "今天的天气很好" {
		t.Fatalf("transcript hits = %+v", hits)
	}
	if hits[0].AssetID != ids["audio"].ID || hits[0].Asset == nil || hits[0].Asset.ID != ids["audio"].ID {
		t.Fatalf("transcript hit should point at the source audio asset, got %+v", hits[0])
	}
	for _, h := range hits {
		if h.Kind != KindTranscript {
			t.Fatalf("kind filter leaked: %+v", h)
		}
	}

	// Limit respected.
	hits, _ = Search(ctx, home, m.fn, "宠物", SearchOptions{Limit: 2})
	if len(hits) != 2 {
		t.Fatalf("limit 2 returned %d hits", len(hits))
	}

	// Force re-embeds everything.
	before := m.calls
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128, Force: true})
	if err != nil {
		t.Fatalf("Sync force: %v", err)
	}
	if stats.EmbeddedTexts+stats.EmbeddedImages != 6 || m.calls == before {
		t.Fatalf("force stats = %+v calls %d→%d", stats, before, m.calls)
	}

	// Kinds filter: adding a new image + new text with Kinds=[text] embeds only the text.
	if _, err := store.PutBytes([]byte("img-new-pic"), "image/png", assets.Source{Kind: "upload", Name: "new.png"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutBytes([]byte("新车提车注意事项"), "text/plain", assets.Source{Kind: "upload", Name: "newcar.txt"}); err != nil {
		t.Fatal(err)
	}
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128, Kinds: []string{KindText}})
	if err != nil {
		t.Fatalf("Sync kinds: %v", err)
	}
	if stats.EmbeddedTexts != 1 || stats.EmbeddedImages != 0 {
		t.Fatalf("kinds stats = %+v", stats)
	}
}

func TestSyncRebuildsOnDimChange(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	m := &mockEmbedder{}
	if _, _, err := Sync(context.Background(), home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	_, stats, err := Sync(context.Background(), home, m.fn, SyncOptions{Dim: 256})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Dim != 256 || stats.Added != 6 || stats.Skipped != 0 {
		t.Fatalf("rebuild stats = %+v", stats)
	}
	info, _ := Inspect(home)
	if info.Dim != 256 || info.Records != 6 {
		t.Fatalf("inspect after rebuild = %+v", info)
	}
}

func TestSearchEmptyIndex(t *testing.T) {
	home := t.TempDir()
	m := &mockEmbedder{}
	if _, err := Search(context.Background(), home, m.fn, "猫", SearchOptions{}); err == nil || !strings.Contains(err.Error(), "vivat embed index") {
		t.Fatalf("empty index error = %v", err)
	}
}

func TestFrameRecordsFromSavedRecordingFrames(t *testing.T) {
	home := t.TempDir()
	store := assets.NewStore(home)
	frame, err := store.PutBytes([]byte("img-frame-12s"), "image/jpeg", assets.Source{
		Kind: "recording", Name: "clip.mp4", Parent: "asset_video0001", AtSec: 12.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := store.PutBytes([]byte("img-plain"), "image/png", assets.Source{Kind: "recording", Name: "shot.png"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := Collect(home)
	if err != nil {
		t.Fatal(err)
	}
	var got *item
	for i := range items {
		if items[i].kind == KindImage && items[i].assetID == frame.ID {
			t.Fatalf("saved recording frame must not be indexed as a plain image: %+v", items[i])
		}
		if items[i].kind == KindFrame {
			got = &items[i]
		}
	}
	if got == nil || got.id != "frame:asset_video0001:12500" || got.parent != "asset_video0001" || got.atSec != 12.5 || !strings.Contains(got.snippet, "clip.mp4 @12.5s") {
		t.Fatalf("frame item = %+v", got)
	}
	m := &mockEmbedder{}
	if _, _, err := Sync(context.Background(), home, m.fn, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	info, err := Inspect(home)
	if err != nil || info.Kinds[KindFrame] != 1 || info.Kinds[KindImage] != 1 {
		t.Fatalf("inspect = %+v (%v)", info, err)
	}
	hits, err := Search(context.Background(), home, m.fn, "zzz", SearchOptions{Kinds: []string{KindFrame}})
	if err != nil || len(hits) != 1 {
		t.Fatalf("frame search = %+v (%v)", hits, err)
	}
	h := hits[0]
	if h.Parent != "asset_video0001" || h.AssetID != frame.ID || h.AtSec != 12.5 || h.Asset == nil || h.Asset.ID != frame.ID {
		t.Fatalf("frame hit = %+v", h)
	}
	imgHits, err := Search(context.Background(), home, m.fn, "zzz", SearchOptions{Kinds: []string{KindImage}})
	if err != nil || len(imgHits) != 1 || imgHits[0].AssetID != plain.ID {
		t.Fatalf("image search = %+v (%v)", imgHits, err)
	}
}

func TestVideoFrameBudget(t *testing.T) {
	cases := []struct {
		dur  float64
		want int
	}{
		{0.1, 2}, {0.35, 2}, {1, 2}, {2.5, 4}, {5, 6}, {7.9, 9}, {8, 9}, {8.1, 10}, {11, 12}, {12, 12}, {24, 12}, {60, 12},
	}
	for _, c := range cases {
		if got := videoFrameBudget(c.dur); got != c.want {
			t.Errorf("videoFrameBudget(%.2f) = %d, want %d", c.dur, got, c.want)
		}
	}
	times := videoSampleTimes(5)
	want := []float64{0, 1, 2, 3, 4, 4.999}
	if len(times) != len(want) {
		t.Fatalf("videoSampleTimes(5) = %v, want %v", times, want)
	}
	for i := range want {
		if times[i] != want[i] {
			t.Fatalf("videoSampleTimes(5)[%d] = %v, want %v", i, times[i], want[i])
		}
	}
	short := videoSampleTimes(0.5)
	if len(short) != 2 || short[0] != 0 || short[1] != 0.499 {
		t.Fatalf("videoSampleTimes(0.5) = %v, want [0 0.499]", short)
	}
	long := videoSampleTimes(60)
	if len(long) != 12 || long[0] != 0 || long[11] != 59.999 {
		t.Fatalf("videoSampleTimes(60) len=%d first=%v last=%v", len(long), long[0], long[len(long)-1])
	}
}

func TestSampleVideoFramesNoVideos(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	ix := vector.New(embed.DefaultModel, 256)
	items, cleanup, err := sampleVideoFrames(context.Background(), home, ix, false, 0, 0, nil, "")
	if err != nil || len(items) != 0 || cleanup != nil {
		t.Fatalf("no-video sample = %d %v %v", len(items), cleanup != nil, err)
	}
}

func TestIndexStalenessAndPruneAsset(t *testing.T) {
	home := t.TempDir()
	ids := seedLibrary(t, home)
	m := &mockEmbedder{}
	ctx := context.Background()

	// Before any sync: index missing, every desired item is pending.
	info, err := Inspect(home)
	if err != nil || info.Exists || info.Pending == 0 {
		t.Fatalf("before index: %+v (%v)", info, err)
	}
	if _, _, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	info, _ = Inspect(home)
	if info.Pending != 0 || info.Orphaned != 0 {
		t.Fatalf("fresh index: %+v", info)
	}

	// Adding an asset makes the index stale (pending > 0) without touching it.
	store := assets.NewStore(home)
	if _, err := store.PutBytes([]byte("新的笔记：去超市买牛奶"), "text/plain", assets.Source{Kind: "upload", Name: "memo.txt"}); err != nil {
		t.Fatal(err)
	}
	info, _ = Inspect(home)
	if info.Pending != 1 || info.Orphaned != 0 {
		t.Fatalf("pending after add: %+v", info)
	}

	// Deleting an indexed asset outside PruneAsset leaves orphaned records, but
	// Search must never return ghost hits whose asset is gone.
	if err := store.Delete(ids["cat"].ID); err != nil {
		t.Fatal(err)
	}
	info, _ = Inspect(home)
	if info.Orphaned == 0 {
		t.Fatalf("orphaned after delete: %+v", info)
	}
	hits, err := Search(ctx, home, m.fn, "可爱的猫咪", SearchOptions{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.AssetID == ids["cat"].ID {
			t.Fatalf("ghost hit for deleted asset: %+v", h)
		}
	}

	// PruneAsset drops the records pointing at an asset id (and its frames).
	if err := store.Delete(ids["car"].ID); err != nil {
		t.Fatal(err)
	}
	removed, err := PruneAsset(home, ids["car"].ID)
	if err != nil || removed != 1 {
		t.Fatalf("PruneAsset = %d (%v)", removed, err)
	}
	ix, err := vector.Load(IndexPath(home), embed.DefaultModel, 128)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range ix.Records {
		if r.AssetID == ids["car"].ID || r.Parent == ids["car"].ID {
			t.Fatalf("record survived PruneAsset: %+v", r)
		}
	}
}

func TestSearchByImage(t *testing.T) {
	home := t.TempDir()
	ids := seedLibrary(t, home)
	m := &mockEmbedder{}
	ctx := context.Background()
	if _, _, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	// The mock embedder gives every image the same vector (last dimension), so
	// an image query finds both image records and nothing else by kind filter.
	hits, err := SearchByImage(ctx, home, m.fn, "asset:"+ids["cat"].ID, SearchOptions{Limit: 5, Kinds: []string{KindImage}})
	if err != nil || len(hits) != 2 {
		t.Fatalf("image search = %d hits (%v)", len(hits), err)
	}
	for i, h := range hits {
		if h.Kind != KindImage || h.AssetID == "" || h.Asset == nil || h.Rank != i+1 {
			t.Fatalf("image hit %d = %+v", i, h)
		}
	}
	if _, err := SearchByImage(ctx, home, m.fn, filepath.Join(t.TempDir(), "missing.png"), SearchOptions{}); err == nil {
		t.Fatal("missing image reference should fail")
	}
}

func TestRunJobCancelStopsSync(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	jobID := jobs.NewID()
	m := &mockEmbedder{}
	calls := 0
	fn := func(ctx context.Context, job embed.Job, opts embed.Options) (*embed.Result, error) {
		calls++
		if calls == 1 {
			if _, err := jobs.NewStore(home).Update(jobID, func(j *jobs.Job) error {
				now := time.Now().UTC()
				j.Status = jobs.StatusCanceled
				j.FinishedAt = &now
				return nil
			}); err != nil {
				t.Fatalf("cancel job: %v", err)
			}
		}
		return m.fn(ctx, job, opts)
	}
	_, id, err := RunJob(context.Background(), home, fn, SyncOptions{JobID: jobID, BatchTexts: 1, Dim: 128})
	if !errors.Is(err, jobs.ErrJobCanceled) {
		t.Fatalf("RunJob err = %v, want ErrJobCanceled", err)
	}
	if id != jobID || calls != 1 {
		t.Fatalf("id=%s calls=%d, want %s / 1 batch", id, calls, jobID)
	}
	job, lerr := jobs.NewStore(home).Load(jobID)
	if lerr != nil || job.Status != jobs.StatusCanceled {
		t.Fatalf("job after cancel = %+v (%v)", job, lerr)
	}
	var canceledResult map[string]any
	if err := json.Unmarshal(job.Result, &canceledResult); err != nil || canceledResult["partial"] != true || canceledResult["canceled"] != true {
		t.Fatalf("canceled job should keep partial stats in Result: %s", job.Result)
	}
}

func TestRunJobCancelInterruptsInFlightBatch(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	jobID := jobs.NewID()
	started := make(chan struct{})
	calls := 0
	fn := func(ctx context.Context, job embed.Job, opts embed.Options) (*embed.Result, error) {
		calls++
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	go func() {
		<-started
		_, _ = jobs.NewStore(home).Update(jobID, func(j *jobs.Job) error {
			now := time.Now().UTC()
			j.Status = jobs.StatusCanceled
			j.FinishedAt = &now
			return nil
		})
	}()
	began := time.Now()
	_, id, err := RunJob(context.Background(), home, fn, SyncOptions{JobID: jobID, Dim: 128})
	elapsed := time.Since(began)
	if !errors.Is(err, jobs.ErrJobCanceled) {
		t.Fatalf("RunJob err = %v, want ErrJobCanceled", err)
	}
	if id != jobID || calls != 1 {
		t.Fatalf("id=%s calls=%d, want %s / 1 in-flight batch", id, calls, jobID)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("cancel of an in-flight batch took too long: %v", elapsed)
	}
	job, lerr := jobs.NewStore(home).Load(jobID)
	if lerr != nil || job.Status != jobs.StatusCanceled || job.Stage != "canceled" {
		t.Fatalf("job after in-flight cancel = %+v (%v)", job, lerr)
	}
	var partialResult map[string]any
	if err := json.Unmarshal(job.Result, &partialResult); err != nil || partialResult["partial"] != true {
		t.Fatalf("canceled job should record partial stats: %s", job.Result)
	}
}

func TestCollectSkipsEvidenceOnlyTranscriptionJobs(t *testing.T) {
	home := t.TempDir()
	tr := protocol.TranscriptionResult{Language: "zh", Segments: []protocol.TranscriptionSegment{{StartMs: 0, EndMs: 1000, Text: "内部证据"}}}
	raw, _ := json.Marshal(map[string]any{"status": "succeeded", "transcription": tr})
	if err := jobs.NewStore(home).Save(jobs.Job{
		ID: "job_internal", Kind: "generate", Capability: "transcription", Status: jobs.StatusSucceeded,
		Provider: "local", Model: "sensevoice-small", Result: raw,
	}); err != nil {
		t.Fatal(err)
	}
	items, err := Collect(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("evidence-only transcription job must not be indexed: %+v", items)
	}
}

func TestSyncPreservesVideoFrameRecords(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	store := assets.NewStore(home)
	video, err := store.PutBytes([]byte("video-bytes"), "video/mp4", assets.Source{Kind: "upload", Name: "clip.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	m := &mockEmbedder{}
	ctx := context.Background()
	if _, _, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	// Simulate a record produced by `embed index --videos` (scratch frame,
	// assetId == parent == the video asset).
	ix, err := vector.Load(IndexPath(home), embed.DefaultModel, 128)
	if err != nil {
		t.Fatal(err)
	}
	v := make([]float32, 128)
	v[127] = 1
	ix.Upsert([]vector.Record{{ID: "frame:" + video.ID + ":1500", Kind: KindFrame, AssetID: video.ID, Parent: video.ID, AtSec: 1.5, Text: "clip.mp4 @1.5s", Vector: v}})
	if err := ix.Save(IndexPath(home)); err != nil {
		t.Fatal(err)
	}
	info, _ := Inspect(home)
	if info.Kinds[KindFrame] != 1 || info.Orphaned != 0 || info.Pending != 0 {
		t.Fatalf("after frame upsert: %+v", info)
	}
	// A normal sync (without --videos) must keep the frame record.
	_, stats, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil || stats.Removed != 0 {
		t.Fatalf("normal sync stats = %+v (%v)", stats, err)
	}
	info, _ = Inspect(home)
	if info.Kinds[KindFrame] != 1 || info.Orphaned != 0 {
		t.Fatalf("frame record dropped by normal sync: %+v", info)
	}
	// Deleting the parent video drops its frame records on the next sync.
	if err := store.Delete(video.ID); err != nil {
		t.Fatal(err)
	}
	_, stats, err = Sync(ctx, home, m.fn, SyncOptions{Dim: 128})
	if err != nil || stats.Removed != 1 {
		t.Fatalf("sync after video delete = %+v (%v)", stats, err)
	}
	info, _ = Inspect(home)
	if info.Kinds[KindFrame] != 0 {
		t.Fatalf("frame record survived parent delete: %+v", info)
	}
}

func TestIndexLockSerializesWriters(t *testing.T) {
	home := t.TempDir()
	seedLibrary(t, home)
	m := &mockEmbedder{}
	lock, err := acquireIndexLock(context.Background(), home)
	if err != nil {
		t.Fatalf("acquire lock: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, _, serr := Sync(ctx, home, m.fn, SyncOptions{Dim: 128}); serr == nil {
		t.Fatal("Sync should wait for the index lock and honor ctx cancellation")
	}
	releaseIndexLock(lock)
	if _, _, serr := Sync(context.Background(), home, m.fn, SyncOptions{Dim: 128}); serr != nil {
		t.Fatalf("Sync after unlock: %v", serr)
	}

	// PruneAsset uses a short wait and reports ErrIndexBusy while a sync holds the lock.
	oldWait := indexLockWait
	indexLockWait = 120 * time.Millisecond
	defer func() { indexLockWait = oldWait }()
	lock, err = acquireIndexLock(context.Background(), home)
	if err != nil {
		t.Fatalf("acquire lock 2: %v", err)
	}
	if _, perr := PruneAsset(home, "asset_whatever"); !errors.Is(perr, ErrIndexBusy) {
		t.Fatalf("PruneAsset while locked = %v, want ErrIndexBusy", perr)
	}
	releaseIndexLock(lock)
}

func TestSearchHybridAndMinScore(t *testing.T) {
	home := t.TempDir()
	ids := seedLibrary(t, home)
	m := &mockEmbedder{}
	ctx := context.Background()
	if _, _, err := Sync(ctx, home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	// A not-yet-indexed asset that only keyword search can find.
	store := assets.NewStore(home)
	extra, err := store.PutBytes([]byte("苹果香蕉牛奶购物清单"), "text/plain", assets.Source{Kind: "upload", Name: "苹果香蕉清单.txt"})
	if err != nil {
		t.Fatal(err)
	}

	// Pure vector search cannot return the unindexed asset.
	vecHits, err := Search(ctx, home, m.fn, "苹果香蕉", SearchOptions{Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range vecHits {
		if h.AssetID == extra.ID {
			t.Fatalf("vector-only search returned unindexed asset: %+v", h)
		}
	}
	// Hybrid fuses keyword hits in, marked Keyword.
	hy, err := Search(ctx, home, m.fn, "苹果香蕉", SearchOptions{Limit: 5, Hybrid: true})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i, h := range hy {
		if h.Rank != i+1 {
			t.Fatalf("rank not contiguous: %+v", hy)
		}
		if h.AssetID == extra.ID {
			found = true
			if !h.Keyword || h.Asset == nil || h.Asset.ID != extra.ID {
				t.Fatalf("keyword-only hit = %+v", h)
			}
		}
	}
	if !found {
		t.Fatalf("hybrid search missing keyword-only asset: %+v", hy)
	}

	// A keyword-matching vector hit is boosted and marked Keyword.
	catHy, err := Search(ctx, home, m.fn, "可爱的猫咪", SearchOptions{Limit: 5, Hybrid: true})
	if err != nil || len(catHy) == 0 {
		t.Fatalf("hybrid cat search = %v (%v)", catHy, err)
	}
	top := catHy[0]
	if top.AssetID != ids["cat"].ID || !top.Keyword || top.Score < 0.99 {
		t.Fatalf("hybrid cat top = %+v", top)
	}

	// min_score filters weak hits.
	filtered, err := Search(ctx, home, m.fn, "可爱的猫咪", SearchOptions{Limit: 5, MinScore: 0.9})
	if err != nil || len(filtered) == 0 {
		t.Fatalf("min score search = %v (%v)", filtered, err)
	}
	for _, h := range filtered {
		if h.Score < 0.9 {
			t.Fatalf("min_score leaked weak hit: %+v", h)
		}
		if h.AssetID != ids["cat"].ID {
			t.Fatalf("unexpected hit above threshold: %+v", h)
		}
	}
	// Hybrid respects kind filters for keyword-only matches.
	hyText, err := Search(ctx, home, m.fn, "苹果香蕉", SearchOptions{Limit: 5, Hybrid: true, Kinds: []string{KindImage}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hyText {
		if h.Kind != KindImage {
			t.Fatalf("hybrid kind filter leaked: %+v", h)
		}
	}
}

func TestIndexFileCacheInvalidatesOnChange(t *testing.T) {
	home := t.TempDir()
	ids := seedLibrary(t, home)
	m := &mockEmbedder{}
	if _, _, err := Sync(context.Background(), home, m.fn, SyncOptions{Dim: 128}); err != nil {
		t.Fatal(err)
	}
	path := IndexPath(home)
	ix1, err := loadIndexCached(path)
	if err != nil {
		t.Fatal(err)
	}
	ix2, err := loadIndexCached(path)
	if err != nil {
		t.Fatal(err)
	}
	if ix1 != ix2 {
		t.Fatal("unchanged index file should reuse the cached Index")
	}
	time.Sleep(20 * time.Millisecond)
	removed, err := PruneAsset(home, ids["car"].ID)
	if err != nil || removed != 1 {
		t.Fatalf("PruneAsset = %d (%v)", removed, err)
	}
	ix3, err := loadIndexCached(path)
	if err != nil {
		t.Fatal(err)
	}
	if ix3 == ix1 {
		t.Fatal("changed index file must reload instead of using stale cache")
	}
	if len(ix3.Records) != len(ix1.Records)-1 {
		t.Fatalf("records after prune = %d, before %d", len(ix3.Records), len(ix1.Records))
	}
}
