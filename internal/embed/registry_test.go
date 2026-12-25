package embed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidateURLsOrderPutDLMirrorLast(t *testing.T) {
	raw := hfBase + "/onnx/model_q4.onnx"
	fb := r2Base + "/onnx/model_q4.onnx"
	got := candidateURLs(raw, fb)
	if len(got) < 4 {
		t.Fatalf("want hf + mirrors + dl, got %v", got)
	}
	if got[0] != raw {
		t.Fatalf("first candidate = %q, want pinned HF url", got[0])
	}
	if !strings.Contains(got[1], "hf-mirror.com") || !strings.Contains(got[2], "aifasthub.com") {
		t.Fatalf("mirrors out of order: %v", got)
	}
	if got[len(got)-1] != fb {
		t.Fatalf("last candidate = %q, want dl fallback %q", got[len(got)-1], fb)
	}
	// Runtime files (jsDelivr) use the CDN first and dl as fallback.
	rt := candidateURLs(runtimeCDN+"ort-wasm-simd-threaded.jsep.wasm", runtimeR2+"ort-wasm-simd-threaded.jsep.wasm")
	if len(rt) != 2 || rt[0] != runtimeCDN+"ort-wasm-simd-threaded.jsep.wasm" || !strings.HasPrefix(rt[1], "https://dl.vivat-ai.com/") {
		t.Fatalf("runtime candidates = %v", rt)
	}
}

func TestModelSpecPinsTenFiles(t *testing.T) {
	spec, ok := LookupModel(DefaultModel)
	if !ok {
		t.Fatalf("default model %q not registered", DefaultModel)
	}
	if len(spec.Files) != 10 {
		t.Fatalf("want 10 files, got %d", len(spec.Files))
	}
	var sum int64
	names := map[string]bool{}
	for _, f := range spec.Files {
		names[f.Name] = true
		sum += f.Bytes
		if f.Bytes <= 0 || len(f.SHA256) != 64 || f.URL == "" || f.Fallback == "" {
			t.Fatalf("incomplete file spec %+v", f)
		}
		if !strings.Contains(f.URL, hfRevision) {
			t.Fatalf("model url not pinned to revision: %s", f.URL)
		}
		if !strings.HasPrefix(f.Fallback, r2Base+"/") {
			t.Fatalf("fallback url not on dl mirror: %s", f.Fallback)
		}
	}
	if sum != spec.TotalBytes {
		t.Fatalf("sum(file bytes) = %d, TotalBytes = %d", sum, spec.TotalBytes)
	}
	for _, want := range []string{
		"onnx/model_q4.onnx", "onnx/model_q4.onnx_data",
		"onnx/vision_encoder_q4.onnx", "onnx/vision_encoder_q4.onnx_data",
		"tokenizer.json", "config.json", "tokenizer_config.json",
		"preprocessor_config.json", "processor_config.json", "chat_template.jinja",
	} {
		if !names[want] {
			t.Fatalf("missing file %q in spec", want)
		}
	}
	if spec.DimNative != 768 || spec.DimDefault != 256 || spec.MaxTokens != 8192 {
		t.Fatalf("model dims = native %d default %d maxTokens %d", spec.DimNative, spec.DimDefault, spec.MaxTokens)
	}
}

func TestStatusAndMissingFiles(t *testing.T) {
	home := t.TempDir()
	if ModelInstalled(home, DefaultModel) {
		t.Fatal("fresh home must not report model installed")
	}
	if got := MissingFiles(home, DefaultModel); len(got) != 10 {
		t.Fatalf("missing = %d files, want all 10", len(got))
	}
	spec, _ := LookupModel(DefaultModel)
	dir := ModelDir(home, spec.ID)
	for i, f := range spec.Files {
		if i == 0 {
			continue // leave the first file missing
		}
		p := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		fh, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := fh.Truncate(f.Bytes); err != nil {
			_ = fh.Close()
			t.Fatal(err)
		}
		_ = fh.Close()
	}
	if ModelInstalled(home, DefaultModel) {
		t.Fatal("missing model_q4.onnx must keep model not installed")
	}
	if got := MissingFiles(home, DefaultModel); len(got) != 1 || got[0] != "onnx/model_q4.onnx" {
		t.Fatalf("missing = %v, want [onnx/model_q4.onnx]", got)
	}
	st := Status(home)
	if len(st) != 1 || st[0].Installed || st[0].Size != spec.TotalBytes || len(st[0].Files) != 10 {
		t.Fatalf("status = %+v", st)
	}
}

func TestRuntimeFiles(t *testing.T) {
	if RuntimeVersion != "1.31.0-dev.20260914-8d85527a0" || len(RuntimeFiles) != 3 {
		t.Fatalf("runtime pin changed: %s (%d files)", RuntimeVersion, len(RuntimeFiles))
	}
	byName := map[string]RuntimeFile{}
	for _, rf := range RuntimeFiles {
		byName[rf.Name] = rf
	}
	for name, sha := range map[string]string{
		"ort.webgpu.min.js":                "4801514fe4d9eb85884c8569c59190397bd619ff09c1e979e8414e43f8852be2",
		"ort-wasm-simd-threaded.jsep.mjs":  "c2f80e915e9df63289788a99d434d8c4e00e64e9c1f030f4b80b022458dd2c99",
		"ort-wasm-simd-threaded.jsep.wasm": "62ff86b2f2fa3a79eb87a7e4720e8ea9051942bf975f314181bf7dcef2feac06",
	} {
		rf, ok := byName[name]
		if !ok || rf.SHA256 != sha || rf.Bytes <= 0 || rf.Fallback == "" {
			t.Fatalf("runtime file %s: %+v", name, rf)
		}
	}
	home := t.TempDir()
	if RuntimeInstalled(home) {
		t.Fatal("fresh home must not report runtime installed")
	}
	for _, rf := range RuntimeFiles {
		p := filepath.Join(RuntimeDir(home), rf.Name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		fh, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := fh.Truncate(rf.Bytes); err != nil {
			_ = fh.Close()
			t.Fatal(err)
		}
		_ = fh.Close()
	}
	if !RuntimeInstalled(home) {
		t.Fatal("runtime should be installed after creating the three files")
	}
}
