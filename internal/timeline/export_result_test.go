package timeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
)

func TestNewExportTempPathAndSaveExportFileMode(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	tmpPath, err := NewExportTempPath(filepath.Join(t.TempDir(), "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("reserved path should not exist yet, stat err = %v", err)
	}
	payload := []byte("finished film bytes")
	if err := os.WriteFile(tmpPath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "copy.mp4")
	res := &ExportResult{Path: tmpPath, Mime: "video/mp4", Container: "mp4", Bytes: len(payload)}
	asset, err := SaveExport(res, outPath, assets.Source{Kind: "render"})
	if err != nil {
		t.Fatal(err)
	}
	if asset.Size != int64(len(payload)) {
		t.Fatalf("asset size = %d, want %d", asset.Size, len(payload))
	}
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("temp file should be consumed: %v", err)
	}
	got, err := os.ReadFile(outPath)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("out copy = %q, %v", got, err)
	}
	if _, err := os.Stat(outPath + ".part"); !os.IsNotExist(err) {
		t.Fatalf("out .part should not remain: %v", err)
	}
	stored, err := assets.NewStore(os.Getenv("VIVAT_HOME")).Read(asset.ID)
	if err != nil || string(stored) != string(payload) {
		t.Fatalf("stored blob = %q, %v", stored, err)
	}
}

func TestExportProgressReportsFileAndCallback(t *testing.T) {
	dir := t.TempDir()
	progressFile := filepath.Join(dir, "job.progress")
	var calls []float64
	state := &exportState{
		finished:     make(chan struct{}),
		progressFile: progressFile,
		progressFn:   func(r float64) { calls = append(calls, r) },
	}
	state.noteProgress(0.25)
	raw, err := os.ReadFile(progressFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "0.2500" {
		t.Fatalf("progress file = %q, want 0.2500", raw)
	}
	state.noteProgress(0.5) // throttled (within 250ms), same value kept
	raw, _ = os.ReadFile(progressFile)
	if strings.TrimSpace(string(raw)) != "0.2500" {
		t.Fatalf("throttled progress file = %q, want 0.2500", raw)
	}
	// Once the throttle window passes the newest ratio is written.
	state.mu.Lock()
	state.lastReport = time.Now().Add(-time.Second)
	state.mu.Unlock()
	state.noteProgress(0.75)
	raw, _ = os.ReadFile(progressFile)
	if strings.TrimSpace(string(raw)) != "0.7500" {
		t.Fatalf("progress file after window = %q, want 0.7500", raw)
	}
	if len(calls) != 2 || calls[0] != 0.25 || calls[1] != 0.75 {
		t.Fatalf("callback calls = %v, want [0.25 0.75]", calls)
	}
	state.mu.Lock()
	state.lastReport = time.Now().Add(-time.Second)
	state.mu.Unlock()
	state.noteProgress(2) // clamped to 1
	raw, _ = os.ReadFile(progressFile)
	if strings.TrimSpace(string(raw)) != "1.0000" {
		t.Fatalf("clamped progress file = %q, want 1.0000", raw)
	}
}

// A failed --out copy must not truncate an existing film and must not leave a .part behind.
func TestSaveExportKeepsExistingOutWhenCopyFails(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	tmpPath, err := NewExportTempPath(filepath.Join(t.TempDir(), "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmpPath, []byte("new film"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "film.mp4")
	if err := os.WriteFile(outPath, []byte("old film"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A directory where the .part file should go makes the copy fail.
	if err := os.Mkdir(outPath+".part", 0o755); err != nil {
		t.Fatal(err)
	}
	res := &ExportResult{Path: tmpPath, Mime: "video/mp4", Container: "mp4", Bytes: 8}
	if _, err := SaveExport(res, outPath, assets.Source{Kind: "render"}); err == nil {
		t.Fatal("SaveExport should fail when the .part path is a directory")
	}
	got, err := os.ReadFile(outPath)
	if err != nil || string(got) != "old film" {
		t.Fatalf("existing out was changed: %q, %v", got, err)
	}
	if _, err := os.Stat(outPath + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part should be cleaned up after a failed copy: %v", err)
	}
}
