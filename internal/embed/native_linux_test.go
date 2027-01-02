//go:build linux && cgo

package embed

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func cosine32(a, b []float32) float64 {
	var s float64
	for i := range a {
		if i >= len(b) {
			break
		}
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

// TestNativeTextEmbedGolden compares the native ONNX Runtime engine with
// vectors produced by Python onnxruntime for the same model. Needs the model
// installed under VIVAT_HOME and libonnxruntime.so at VIVAT_ORT_LIB (or a
// system path); skipped otherwise.
func TestNativeTextEmbedGolden(t *testing.T) {
	if _, reason := resolveNativeLib(); reason != "" {
		t.Skip("native runtime not available:", reason)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("VIVAT_HOME"), "models", "embed", "embeddinggemma-2-q4", "onnx", "model_q4.onnx")); err != nil {
		t.Skip("embedding model not installed:", err)
	}
	t.Setenv("VIVAT_EMBED_BACKEND", "native")
	t.Logf("native status: %+v", NativeStatus())
	raw, err := os.ReadFile(filepath.Join("testdata", "native_embed_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Single struct {
			Texts   []string    `json:"texts"`
			Dim     int         `json:"dim"`
			Vectors [][]float64 `json:"vectors"`
		} `json:"single"`
		Batch struct {
			Texts   []string    `json:"texts"`
			Dim     int         `json:"dim"`
			Vectors [][]float64 `json:"vectors"`
		} `json:"batch"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		texts   []string
		dim     int
		vectors [][]float64
	}{
		"single": {golden.Single.Texts, golden.Single.Dim, golden.Single.Vectors},
		"batch":  {golden.Batch.Texts, golden.Batch.Dim, golden.Batch.Vectors},
	} {
		res, err := runNative(context.Background(), Job{Texts: tc.texts}, Options{Dim: tc.dim})
		if err != nil {
			t.Fatalf("%s: runNative: %v", name, err)
		}
		if len(res.Vectors) != len(tc.vectors) {
			t.Fatalf("%s: got %d vectors, want %d", name, len(res.Vectors), len(tc.vectors))
		}
		for i, want := range tc.vectors {
			w := make([]float32, len(want))
			var norm float64
			for j, v := range want {
				w[j] = float32(v)
				norm += v * v
			}
			got := res.Vectors[i]
			if len(got) != len(w) {
				t.Fatalf("%s[%d]: dim %d, want %d", name, i, len(got), len(w))
			}
			if c := cosine32(got, w); math.Abs(c-1) > 1e-3 {
				t.Errorf("%s[%d]: cosine %.6f, want ~1", name, i, c)
			}
		}
		t.Logf("%s ok: %d vectors, timings=%+v", name, len(res.Vectors), res.Timings)
	}
}
