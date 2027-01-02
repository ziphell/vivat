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

// TestNativeImageEmbedGolden compares the native vision pipeline with the
// browser (onnxruntime-web WebGPU) pipeline on a real image
// (site/public/brand/og-1200x630.png). The golden vector comes from
// `vivat embed image` on Windows/WebGPU. Skipped without model/runtime.
func TestNativeImageEmbedGolden(t *testing.T) {
	if _, reason := resolveNativeLib(); reason != "" {
		t.Skip("native runtime not available:", reason)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("VIVAT_HOME"), "models", "embed", "embeddinggemma-2-q4", "onnx", "vision_encoder_q4.onnx")); err != nil {
		t.Skip("embedding model not installed:", err)
	}
	imagePath := filepath.Join("..", "..", "site", "public", "brand", "og-1200x630.png")
	if _, err := os.Stat(imagePath); err != nil {
		t.Skip("test image missing:", err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "gemma_image_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Dim    int       `json:"dim"`
		Vector []float64 `json:"vector"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIVAT_EMBED_BACKEND", "native")
	res, err := runNative(context.Background(), Job{Images: []string{imagePath}}, Options{Dim: golden.Dim})
	if err != nil {
		t.Fatalf("runNative image: %v", err)
	}
	if len(res.Vectors) != 1 || len(res.Vectors[0]) != len(golden.Vector) {
		t.Fatalf("got %d vectors dim %d", len(res.Vectors), len(res.Vectors[0]))
	}
	w := make([]float32, len(golden.Vector))
	for i, v := range golden.Vector {
		w[i] = float32(v)
	}
	cos := cosine32(res.Vectors[0], w)
	t.Logf("image cosine vs WebGPU golden: %.6f timings=%+v", cos, res.Timings)
	if math.Abs(cos-1) > 0.02 {
		t.Errorf("image embedding cosine %.6f too low (want within 0.02 of 1)", cos)
	}
}
