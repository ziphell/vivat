package timeline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlaceExportAtomicWithoutAsset(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "tmp-export.bin")
	out := filepath.Join(dir, "film.mp4")
	if err := os.WriteFile(src, []byte("new film"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("old film"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PlaceExport(&ExportResult{Path: src, Mime: "video/mp4"}, out); err != nil {
		t.Fatalf("PlaceExport: %v", err)
	}
	if got, _ := os.ReadFile(out); string(got) != "new film" {
		t.Fatalf("out = %q", got)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part should be gone: %v", err)
	}

	// A failed copy keeps the existing output and leaves no .part.
	if err := PlaceExport(&ExportResult{Path: filepath.Join(dir, "missing.bin")}, out); err == nil {
		t.Fatal("expected missing source error")
	}
	if got, _ := os.ReadFile(out); string(got) != "new film" {
		t.Fatalf("existing out changed after failed copy: %q", got)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part left after failed copy: %v", err)
	}

	// Data mode writes atomically too.
	dataOut := filepath.Join(dir, "small.webm")
	if err := PlaceExport(&ExportResult{Data: []byte("bytes film")}, dataOut); err != nil {
		t.Fatalf("PlaceExport data: %v", err)
	}
	if got, _ := os.ReadFile(dataOut); string(got) != "bytes film" {
		t.Fatalf("data out = %q", got)
	}
	if err := PlaceExport(&ExportResult{Data: []byte("x")}, ""); err == nil {
		t.Fatal("expected --out required error")
	}
}
