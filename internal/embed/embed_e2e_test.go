package embed

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/render"
)

// cosine assumes normalized vectors.
func cosine(a, b []float32) float32 {
	var s float32
	for i := range a {
		if i >= len(b) {
			break
		}
		s += a[i] * b[i]
	}
	return s
}

func argmax(vec []float32, docs [][]float32) int {
	best, bv := 0, float32(-2)
	for i, d := range docs {
		if s := cosine(vec, d); s > bv {
			best, bv = i, s
		}
	}
	return best
}

// TestEmbedLocalTextE2E runs the real render host page with the installed
// model: 256d MRL vectors, L2-normalized, query->document retrieval works.
// Skipped unless VIVAT_EMBED_E2E=1.
func TestEmbedLocalTextE2E(t *testing.T) {
	if os.Getenv("VIVAT_EMBED_E2E") != "1" {
		t.Skip("set VIVAT_EMBED_E2E=1 to run the local embedding e2e test")
	}
	host, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	defer host.Close()

	docs := []string{
		DocText("发票", "发票号码 18829933，办公椅和键盘，金额 1280 元"),
		DocText("菜单", "宫保鸡丁 38 元，鱼香肉丝 32 元，麻婆豆腐 28 元"),
		DocText("车票", "G1234 次 上海虹桥 到 北京南，二等座 553 元"),
	}
	queries := []string{
		QueryText("买办公椅和键盘的那张发票"),
		QueryText("宫保鸡丁多少钱"),
		QueryText("去北京的高铁车票"),
	}
	texts := append(append([]string{}, docs...), queries...)
	res, err := RunLocal(context.Background(), host, Job{Texts: texts}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("RunLocal: %v", err)
	}
	t.Logf("model=%s dim=%d vectors=%d timings=%+v queuedMs=%d", res.Model, res.Dim, len(res.Vectors), res.Timings, res.QueuedMs)
	if res.Dim != 256 || len(res.Vectors) != len(texts) {
		t.Fatalf("result dim=%d vectors=%d, want 256 x %d", res.Dim, len(res.Vectors), len(texts))
	}
	docVecs := res.Vectors[:3]
	for i, v := range res.Vectors {
		if len(v) != 256 {
			t.Fatalf("vector[%d] len=%d, want 256", i, len(v))
		}
		var norm float64
		for _, x := range v {
			norm += float64(x) * float64(x)
		}
		if math.Abs(math.Sqrt(norm)-1) > 1e-3 {
			t.Fatalf("vector[%d] norm = %f, want 1", i, math.Sqrt(norm))
		}
	}
	for i := range queries {
		q := res.Vectors[3+i]
		got := argmax(q, docVecs)
		scores := make([]float32, 3)
		for j := range docVecs {
			scores[j] = cosine(q, docVecs[j])
		}
		t.Logf("query %d -> doc %d (scores %.3f %.3f %.3f)", i, got, scores[0], scores[1], scores[2])
		if got != i {
			t.Fatalf("query %d (%s) matched doc %d, want %d", i, queries[i], got, i)
		}
	}
}

// TestEmbedLocalImageE2E embeds Chinese screenshot images and queries in one
// call and checks text->image top-1. Skipped unless VIVAT_EMBED_E2E=1 and
// VIVAT_EMBED_IMAGES points at comma-separated invoice.png,menu.png,boarding.png.
func TestEmbedLocalImageE2E(t *testing.T) {
	if os.Getenv("VIVAT_EMBED_E2E") != "1" {
		t.Skip("set VIVAT_EMBED_E2E=1 and VIVAT_EMBED_IMAGES=<a.png,b.png,c.png> to run")
	}
	raw := os.Getenv("VIVAT_EMBED_IMAGES")
	if raw == "" {
		t.Skip("VIVAT_EMBED_IMAGES not set")
	}
	images := splitList(raw)
	if len(images) != 3 {
		t.Fatalf("want 3 images, got %d", len(images))
	}
	host, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	defer host.Close()

	queries := []string{
		QueryText("买办公椅和键盘的那张发票"),
		QueryText("宫保鸡丁多少钱"),
		QueryText("去北京的高铁车票"),
	}
	res, err := RunLocal(context.Background(), host, Job{Texts: queries, Images: images}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("RunLocal: %v", err)
	}
	t.Logf("vectors=%d timings=%+v", len(res.Vectors), res.Timings)
	if len(res.Vectors) != 6 {
		t.Fatalf("want 6 vectors (3 text + 3 image), got %d", len(res.Vectors))
	}
	imgVecs := res.Vectors[3:]
	for i := range queries {
		q := res.Vectors[i]
		got := argmax(q, imgVecs)
		var scores [3]float32
		for j := range imgVecs {
			scores[j] = cosine(q, imgVecs[j])
		}
		t.Logf("text query %d -> image %d (scores %.3f %.3f %.3f)", i, got, scores[0], scores[1], scores[2])
		if got != i {
			t.Fatalf("text query %d matched image %d, want %d", i, got, i)
		}
	}
}

func splitList(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// TestEmbedLocalWarmReuseE2E verifies two consecutive RunLocal jobs with the
// same host reuse the loaded model page, and that the idle TTL closes it so a
// later job loads the model again.
func TestEmbedLocalWarmReuseE2E(t *testing.T) {
	if os.Getenv("VIVAT_EMBED_E2E") != "1" {
		t.Skip("set VIVAT_EMBED_E2E=1 to run the local embedding e2e test")
	}
	host, err := render.New()
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	defer host.Close()
	oldTTL := localWarmTTL
	localWarmTTL = 300 * time.Millisecond
	closeLocalWarm()
	defer func() {
		localWarmTTL = oldTTL
		closeLocalWarm()
	}()

	first, err := RunLocal(context.Background(), host, Job{Texts: []string{QueryText("发票")}}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("first RunLocal: %v", err)
	}
	if first.Timings.LoadMs <= 0 {
		t.Fatalf("first job should load the model, timings = %+v", first.Timings)
	}
	second, err := RunLocal(context.Background(), host, Job{Texts: []string{QueryText("发票")}}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("second RunLocal: %v", err)
	}
	if second.Timings.LoadMs != 0 {
		t.Fatalf("second job should reuse the warm page (loadMs=0), timings = %+v", second.Timings)
	}
	if len(first.Vectors) != 1 || len(second.Vectors) != 1 || cosine(first.Vectors[0], second.Vectors[0]) < 0.999 {
		t.Fatalf("warm page changed the vector: %+v vs %+v", first.Vectors, second.Vectors)
	}

	// Let the idle TTL close the page: the next job loads a fresh model page.
	time.Sleep(900 * time.Millisecond)
	third, err := RunLocal(context.Background(), host, Job{Texts: []string{QueryText("发票")}}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("third RunLocal: %v", err)
	}
	if third.Timings.LoadMs <= 0 {
		t.Fatalf("after TTL expiry the page should reload the model, timings = %+v", third.Timings)
	}
	fourth, err := RunLocal(context.Background(), host, Job{Texts: []string{QueryText("发票")}}, Options{Dim: 256, Timeout: 4 * time.Minute})
	if err != nil {
		t.Fatalf("fourth RunLocal: %v", err)
	}
	if fourth.Timings.LoadMs != 0 {
		t.Fatalf("fourth job should reuse the new warm page, timings = %+v", fourth.Timings)
	}
	t.Logf("warm reuse timings: first=%+v second=%+v third=%+v fourth=%+v", first.Timings, second.Timings, third.Timings, fourth.Timings)
}
