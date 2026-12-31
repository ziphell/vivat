package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

func TestImportSyncedVerifiesAndMerges(t *testing.T) {
	home := t.TempDir()
	store := NewStore(home)
	data := []byte("synced-bytes-123")
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	a := Asset{
		ID: assetID(sha), MediaType: "image", Mime: "image/png", Size: int64(len(data)), Sha256: sha,
		Source: Source{Kind: "upload", Name: "a.png"},
		Kind:   KindProject, ProjectIDs: []string{"prj_1"},
	}
	got, err := store.ImportSynced(a, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ImportSynced: %v", err)
	}
	if got.ID != a.ID || got.Sha256 != sha || got.Size != int64(len(data)) {
		t.Fatalf("imported = %+v", got)
	}
	blob := store.blobPath(sha)
	if b, err := os.ReadFile(blob); err != nil || !bytes.Equal(b, data) {
		t.Fatalf("blob not stored: %v", err)
	}
	// Second import with extra scope merges (library promotion + session id).
	merged, err := store.ImportSynced(Asset{
		ID: a.ID, Sha256: sha, Kind: KindLibrary, SessionIDs: []string{"sess_1"}, Mime: "image/png",
	}, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("merge import: %v", err)
	}
	if !IsLibraryAsset(merged) || len(merged.ProjectIDs) != 1 || len(merged.SessionIDs) != 1 {
		t.Fatalf("merged = %+v", merged)
	}
	// Wrong sha is rejected and not stored.
	bad := sha[:len(sha)-1] + "0"
	if bad == sha {
		bad = sha[:len(sha)-1] + "1"
	}
	if _, err := store.ImportSynced(Asset{Sha256: bad}, bytes.NewReader(data)); err == nil {
		t.Fatal("ImportSynced must reject a sha256 mismatch")
	}
}
