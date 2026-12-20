package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestExportAssets(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	textAsset, err := store.PutBytes([]byte("你好\n世界"), "text/plain; charset=utf-8", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	srtAsset, err := store.PutBytes([]byte("1\n00:00:00,000 --> 00:00:01,000\nhi\n\n"), assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	audioAsset, err := store.PutBytes([]byte("ID3audio"), "audio/mpeg", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	oddAsset, err := store.PutBytes([]byte{0x00, 0x01}, "application/x-custom-thing", assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "out", "nested") // must be created
	list := []assets.Asset{textAsset, srtAsset, audioAsset, oddAsset}
	files, err := ExportAssets(dir, list)
	if err != nil {
		t.Fatalf("ExportAssets: %v", err)
	}
	wantExt := map[string]string{
		textAsset.ID:  ".txt",
		srtAsset.ID:   ".srt",
		audioAsset.ID: ".mp3",
		oddAsset.ID:   ".bin",
	}
	if len(files) != len(list) {
		t.Fatalf("files = %+v", files)
	}
	for _, f := range files {
		wantPath := filepath.Join(dir, f.Asset+wantExt[f.Asset])
		if f.Path != wantPath {
			t.Fatalf("file %s path = %q, want %q", f.Asset, f.Path, wantPath)
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			t.Fatalf("read %s: %v", f.Path, err)
		}
		original, _ := store.Read(f.Asset)
		if string(data) != string(original) || f.Bytes != len(original) {
			t.Fatalf("file %s content mismatch: %q (%d bytes)", f.Path, data, f.Bytes)
		}
	}
	if files[0].Mime != "text/plain; charset=utf-8" || files[1].Mime != assets.MimeSRT {
		t.Fatalf("mime fields = %+v", files)
	}
	// empty directory is rejected
	if _, err := ExportAssets("  ", list); err == nil {
		t.Fatal("expected error for empty directory")
	}
	// exporting again overwrites idempotently
	if _, err := ExportAssets(dir, list); err != nil {
		t.Fatalf("second export: %v", err)
	}
}
