package asr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidateURLsOrderPutDLMirrorLast(t *testing.T) {
	raw := hfBase + "/model.int8.onnx"
	fb := r2Base + "/model.int8.onnx"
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
	// HF_ENDPOINT is inserted first, dl stays last, no duplicates.
	t.Setenv("HF_ENDPOINT", "https://hf.example.test")
	got = candidateURLs(raw, fb)
	if !strings.Contains(got[0], "hf.example.test") {
		t.Fatalf("HF_ENDPOINT not first: %v", got)
	}
	if got[len(got)-1] != fb {
		t.Fatalf("dl fallback lost: %v", got)
	}
	seen := map[string]bool{}
	for _, u := range got {
		if seen[u] {
			t.Fatalf("duplicate candidate %q in %v", u, got)
		}
		seen[u] = true
	}
	// Non-HF url keeps raw + fallback only.
	plain := candidateURLs("https://cdn.example/x", fb)
	if len(plain) != 2 || plain[0] != "https://cdn.example/x" || plain[1] != fb {
		t.Fatalf("non-HF candidates = %v", plain)
	}
}

func TestModelSpecPinsThreeFiles(t *testing.T) {
	spec, ok := LookupModel(DefaultModel)
	if !ok {
		t.Fatalf("default model %q not registered", DefaultModel)
	}
	if len(spec.Files) != 3 {
		t.Fatalf("want 3 files (model/tokens/vad), got %d", len(spec.Files))
	}
	names := map[string]bool{}
	for _, f := range spec.Files {
		names[f.Name] = true
		if f.Bytes <= 0 || len(f.SHA256) != 64 || f.URL == "" || f.Fallback == "" {
			t.Fatalf("incomplete file spec %+v", f)
		}
		if !strings.Contains(f.URL, hfRevision) {
			t.Fatalf("model url not pinned to revision: %s", f.URL)
		}
	}
	for _, want := range []string{"model.int8.onnx", "tokens.txt", "silero_vad.onnx"} {
		if !names[want] {
			t.Fatalf("missing file %q in spec: %v", want, names)
		}
	}
}

func TestStatusAndMissingFiles(t *testing.T) {
	home := t.TempDir()
	if ModelInstalled(home, DefaultModel) {
		t.Fatal("fresh home must not report model installed")
	}
	if got := MissingFiles(home, DefaultModel); len(got) != 3 {
		t.Fatalf("missing = %v, want all 3 files", got)
	}
	dir := ModelDir(home, DefaultModel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write two files with the expected sizes (sparse) and leave tokens.txt out.
	spec, _ := LookupModel(DefaultModel)
	for _, f := range spec.Files {
		if f.Name == "tokens.txt" {
			continue
		}
		p := filepath.Join(dir, f.Name)
		fh, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := fh.Truncate(f.Bytes); err != nil {
			t.Fatal(err)
		}
		_ = fh.Close()
	}
	if ModelInstalled(home, DefaultModel) {
		t.Fatal("missing tokens.txt must keep model not installed")
	}
	if got := MissingFiles(home, DefaultModel); len(got) != 1 || got[0] != "tokens.txt" {
		t.Fatalf("missing = %v, want [tokens.txt]", got)
	}
	// Wrong-size file counts as missing.
	if err := os.WriteFile(filepath.Join(dir, "tokens.txt"), []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ModelInstalled(home, DefaultModel) {
		t.Fatal("wrong-size tokens.txt must keep model not installed")
	}
	st := Status(home)
	if len(st) != 1 || st[0].Installed || st[0].Size <= 0 || len(st[0].Files) != 3 {
		t.Fatalf("status = %+v", st)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	for in, want := range map[string]string{"": "auto", "AUTO": "auto", "zh": "zh", " yue ": "yue", "EN": "en"} {
		got, err := NormalizeLanguage(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeLanguage(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeLanguage("fr"); err == nil {
		t.Fatal("unsupported language must error")
	}
}

func TestRuntimeFilesMatchMattingPin(t *testing.T) {
	// SenseVoice runs on the same WASM-only runtime set as the cutout engine.
	if RuntimeVersion != "1.31.1" || len(RuntimeFiles) != 3 {
		t.Fatalf("runtime pin changed: %s %d files", RuntimeVersion, len(RuntimeFiles))
	}
	byName := map[string]RuntimeFile{}
	for _, rf := range RuntimeFiles {
		byName[rf.Name] = rf
	}
	for name, sha := range map[string]string{
		"ort.wasm.min.js":             "b8a78c408c40da65fdc8ba0846f7b2948e92a4c6d6b23cc8e4165e428ad95443",
		"ort-wasm-simd-threaded.mjs":  "30ed0b5cd1182ede931fea448afb567d4dc705ec957af09f108a2be5f770dac3",
		"ort-wasm-simd-threaded.wasm": "4b884c203b0fa48d057be3332c65513ff85aa3c5bddd6946acc0fab7ecda001d",
	} {
		if byName[name].SHA256 != sha {
			t.Fatalf("%s sha = %s, want %s", name, byName[name].SHA256, sha)
		}
	}
}
