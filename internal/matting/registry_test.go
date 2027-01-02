package matting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func sparseFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStatusAndModelInstalledSparse(t *testing.T) {
	home := t.TempDir()
	if got := len(Status(home)); got != len(Models) {
		t.Fatalf("status models = %d, want %d", got, len(Models))
	}
	if _, ok := LookupModel("u2netp"); ok {
		t.Fatal("u2netp should no longer be part of the registry")
	}
	if ModelInstalled(home, "birefnet-lite") || RuntimeInstalled(home) {
		t.Fatal("fresh home reported installed models/runtime")
	}
	spec, ok := LookupModel("birefnet-lite")
	if !ok {
		t.Fatal("birefnet-lite missing from registry")
	}
	sparseFile(t, filepath.Join(Dir(home), spec.File), spec.Bytes)
	if !ModelInstalled(home, "birefnet-lite") {
		t.Fatal("birefnet-lite not detected as installed after creating a matching-size file")
	}
	// A size mismatch is not installed (corrupt/partial).
	if err := os.Truncate(filepath.Join(Dir(home), spec.File), spec.Bytes-1); err != nil {
		t.Fatal(err)
	}
	if ModelInstalled(home, "birefnet-lite") {
		t.Fatal("corrupt model file reported as installed")
	}
}

func TestSelectLocalModel(t *testing.T) {
	home := t.TempDir()
	cfg := &config.Config{}
	if _, err := SelectLocalModel(cfg, "", home); err == nil || !strings.Contains(err.Error(), "no local cutout model installed") || !strings.Contains(err.Error(), "vivat cutout install") {
		t.Fatalf("empty home error = %v", err)
	}
	// Explicit model not installed.
	cfg.Cutout = &config.CutoutConfig{LocalModel: "birefnet-lite"}
	if _, err := SelectLocalModel(cfg, "", home); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Fatalf("explicit missing error = %v", err)
	}
	cfg.Cutout = nil
	spec, _ := LookupModel("birefnet-lite")
	sparseFile(t, filepath.Join(Dir(home), spec.File), spec.Bytes)
	got, err := SelectLocalModel(cfg, "", home)
	if err != nil || got.ID != "birefnet-lite" {
		t.Fatalf("auto pick = %+v err=%v", got, err)
	}
	got, err = SelectLocalModel(cfg, "birefnet-lite", home)
	if err != nil || got.ID != "birefnet-lite" {
		t.Fatalf("explicit pick = %+v err=%v", got, err)
	}
	if _, err := SelectLocalModel(cfg, "u2netp", home); err == nil || !strings.Contains(err.Error(), "unknown local cutout model") {
		t.Fatalf("removed model error = %v", err)
	}
}

func TestDefaultModelIsMixOnly(t *testing.T) {
	mix, ok := LookupModel("birefnet-lite")
	if !ok || mix.Bytes != 47956127 || !strings.Contains(mix.File, "mix") {
		t.Fatalf("birefnet-lite should be the mix model: %+v", mix)
	}
	if _, ok := LookupModel("birefnet-lite-fp32"); ok {
		t.Fatal("original fp32 model should not be registered")
	}
	if ModelIDs() != "birefnet-lite" {
		t.Fatalf("ModelIDs = %q, want birefnet-lite", ModelIDs())
	}
}

func TestCandidateURLsHuggingFaceMirrors(t *testing.T) {
	t.Setenv("HF_ENDPOINT", "")
	raw := "https://huggingface.co/ziphell/birefnet-lite-512-mix/resolve/main/onnx/model_mix_matmul4_convint8.onnx"
	got := candidateURLs(raw, "")
	if len(got) != 3 {
		t.Fatalf("candidateURLs = %v, want 3", got)
	}
	wantHosts := []string{"huggingface.co", "hf-mirror.com", "aifasthub.com"}
	for i, w := range wantHosts {
		if !strings.Contains(got[i], "https://"+w+"/ziphell/birefnet-lite-512-mix/resolve/main/onnx/model_mix_matmul4_convint8.onnx") {
			t.Fatalf("candidate[%d] = %q, want host %s", i, got[i], w)
		}
	}
	// HF_ENDPOINT (with or without scheme) is tried first and de-duplicated.
	t.Setenv("HF_ENDPOINT", "hf-mirror.com")
	got = candidateURLs(raw, "")
	if len(got) != 3 || !strings.HasPrefix(got[0], "https://hf-mirror.com/") {
		t.Fatalf("HF_ENDPOINT candidates = %v", got)
	}
	if strings.Contains(strings.Join(got[1:], " "), "hf-mirror.com") {
		t.Fatalf("HF_ENDPOINT duplicated in fallbacks: %v", got)
	}
	// Non-HuggingFace URLs are unchanged.
	plain := "https://cdn.jsdelivr.net/npm/onnxruntime-web@1.31.1/dist/ort.wasm.min.js"
	if got := candidateURLs(plain, ""); len(got) != 1 || got[0] != plain {
		t.Fatalf("plain candidateURLs = %v", got)
	}
	// dl.vivat-ai.com fallback is appended last for both runtime and model URLs.
	fb := "https://dl.vivat-ai.com/runtime/onnxruntime-web@1.31.1/dist/ort.wasm.min.js"
	if got := candidateURLs(plain, fb); len(got) != 2 || got[0] != plain || got[1] != fb {
		t.Fatalf("plain+fallback candidateURLs = %v", got)
	}
	if got := candidateURLs(raw, "https://dl.vivat-ai.com/models/x"); len(got) != 4 || got[len(got)-1] != "https://dl.vivat-ai.com/models/x" {
		t.Fatalf("HF+fallback candidateURLs = %v", got)
	}
}

func TestDownloadFileURLsFallsBackToNextMirror(t *testing.T) {
	payload := []byte("model-bytes-0123456789")
	sum := sha256.Sum256(payload)
	goodSHA := hex.EncodeToString(sum[:])
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "blocked", http.StatusBadGateway)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer good.Close()
	dest := filepath.Join(t.TempDir(), "model.onnx")
	if err := downloadFileURLs(context.Background(), []string{bad.URL + "/model", good.URL + "/model"}, dest, goodSHA, int64(len(payload)), nil); err != nil {
		t.Fatalf("mirror fallback: %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != string(payload) {
		t.Fatalf("downloaded bytes mismatch: %v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal(".part left after mirror fallback")
	}

	// Every mirror failing reports each host and leaves no destination file.
	badDest := filepath.Join(t.TempDir(), "none.onnx")
	err = downloadFileURLs(context.Background(), []string{bad.URL + "/model", bad.URL + "/other"}, badDest, goodSHA, int64(len(payload)), nil)
	if err == nil || !strings.Contains(err.Error(), "all mirrors failed") {
		t.Fatalf("all mirrors error = %v", err)
	}
	if _, serr := os.Stat(badDest); !os.IsNotExist(serr) {
		t.Fatal("destination written when all mirrors failed")
	}
}

func TestDownloadFileVerifiesSizeAndSHA(t *testing.T) {
	payload := []byte("model-bytes-0123456789")
	sum := sha256.Sum256(payload)
	goodSHA := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	dir := t.TempDir()

	dest := filepath.Join(dir, "ok.bin")
	if err := downloadFile(context.Background(), srv.URL+"/ok", dest, goodSHA, int64(len(payload)), nil); err != nil {
		t.Fatalf("download: %v", err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != string(payload) {
		t.Fatalf("downloaded bytes mismatch: %v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatal(".part file left behind after success")
	}

	badSHA := strings.Repeat("0", 64)
	badDest := filepath.Join(dir, "bad.bin")
	if err := downloadFile(context.Background(), srv.URL+"/ok", badDest, badSHA, int64(len(payload)), nil); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("bad sha error = %v", err)
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatal("dest exists after sha failure")
	}
	if _, err := os.Stat(badDest + ".part"); !os.IsNotExist(err) {
		t.Fatal(".part exists after sha failure")
	}

	sizeDest := filepath.Join(dir, "size.bin")
	if err := downloadFile(context.Background(), srv.URL+"/ok", sizeDest, goodSHA, int64(len(payload)+5), nil); err == nil || !strings.Contains(err.Error(), "size mismatch") {
		t.Fatalf("size mismatch error = %v", err)
	}
	if err := downloadFile(context.Background(), srv.URL+"/missing", filepath.Join(dir, "404.bin"), goodSHA, 0, nil); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("404 error = %v", err)
	}
}

func TestRuntimeRegistryHashesAreWellFormed(t *testing.T) {
	for _, rf := range RuntimeFiles {
		if len(rf.SHA256) != 64 || rf.Bytes <= 0 || !strings.HasPrefix(rf.URL, "https://") {
			t.Fatalf("bad runtime file spec: %+v", rf)
		}
	}
	for _, m := range Models {
		if len(m.SHA256) != 64 || m.Bytes <= 0 || !strings.HasPrefix(m.URL, "https://") {
			t.Fatalf("bad model spec: %+v", m)
		}
	}
}
