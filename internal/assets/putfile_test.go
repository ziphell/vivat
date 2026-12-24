package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestPutFileStringIngestsAndConsumesSource(t *testing.T) {
	store := NewStore(t.TempDir())
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	data := []byte("fake mp4 bytes for PutFile")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	asset, err := store.PutFile(src, "video/mp4", Source{Kind: "render"})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := "asset_" + hex.EncodeToString(sum[:])[:16]
	if asset.ID != want || asset.Size != int64(len(data)) || asset.MediaType != "video" {
		t.Fatalf("asset = %+v, want id %s size %d", asset, want, len(data))
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source file should be consumed, stat err = %v", err)
	}
	got, err := store.Read(asset.ID)
	if err != nil || string(got) != string(data) {
		t.Fatalf("stored bytes = %q, %v", got, err)
	}

	// Same content again: the burst is deduplicated and the new source removed.
	src2 := filepath.Join(dir, "clip2.mp4")
	if err := os.WriteFile(src2, data, 0o600); err != nil {
		t.Fatal(err)
	}
	asset2, err := store.PutFile(src2, "video/mp4", Source{Kind: "render"})
	if err != nil {
		t.Fatal(err)
	}
	if asset2.ID != asset.ID {
		t.Fatalf("dedup id = %s, want %s", asset2.ID, asset.ID)
	}
	if _, err := os.Stat(src2); !os.IsNotExist(err) {
		t.Fatalf("duplicate source should be removed, stat err = %v", err)
	}
}

func TestCopyFileStreams(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.bin")
	dst := filepath.Join(dir, "b.bin")
	want := make([]byte, 1<<20)
	for i := range want {
		want[i] = byte(i)
	}
	if err := os.WriteFile(src, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CopyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || len(got) != len(want) || string(got) != string(want) {
		t.Fatalf("copy mismatch: len %d err %v", len(got), err)
	}
}
