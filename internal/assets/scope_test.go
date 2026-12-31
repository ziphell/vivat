package assets

import (
	"bytes"
	"os"
	"testing"
)

func TestAssetScopesProjectAndLibrary(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := NewStore(t.TempDir())

	lib, err := store.PutBytes([]byte("library-bytes"), "text/plain", Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	proj, err := store.PutBytesScoped([]byte("project-bytes"), "text/plain", Source{Kind: "upload", Name: "clip.txt"}, Scope{Kind: KindProject, ProjectID: "proj-a"})
	if err != nil {
		t.Fatal(err)
	}
	if proj.Kind != KindProject || len(proj.ProjectIDs) != 1 || proj.ProjectIDs[0] != "proj-a" {
		t.Fatalf("project asset = %+v", proj)
	}
	// The library list hides project media.
	list, err := store.List()
	if err != nil || len(list) != 1 || list[0].ID != lib.ID {
		t.Fatalf("library list = %+v, %v", list, err)
	}
	// ListByProject returns it.
	byProj, err := store.ListByProject("proj-a")
	if err != nil || len(byProj) != 1 || byProj[0].ID != proj.ID {
		t.Fatalf("ListByProject = %+v, %v", byProj, err)
	}

	// Same content imported into a second project shares the id/record and
	// records both owners.
	proj2, err := store.PutBytesScoped([]byte("project-bytes"), "text/plain", Source{Kind: "upload"}, Scope{Kind: KindProject, ProjectID: "proj-b"})
	if err != nil {
		t.Fatal(err)
	}
	if proj2.ID != proj.ID || len(proj2.ProjectIDs) != 2 {
		t.Fatalf("shared project asset = %+v", proj2)
	}
	// Importing the same content into the library promotes it (same id).
	promoted, err := store.PutBytesScoped([]byte("project-bytes"), "text/plain", Source{Kind: "upload"}, Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if promoted.ID != proj.ID || !IsLibraryAsset(promoted) {
		t.Fatalf("promoted asset = %+v", promoted)
	}
	list, _ = store.List()
	if len(list) != 2 {
		t.Fatalf("library list after promote = %d, want 2", len(list))
	}

	// Detach one project: shared content stays; removing all owners of a
	// project-only record deletes meta + blob.
	only, err := store.PutBytesScoped([]byte("only-proj-a"), "text/plain", Source{Kind: "upload"}, Scope{Kind: KindProject, ProjectID: "proj-a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.DetachFromProject(only.ID, "proj-a"); err != nil {
		t.Fatalf("detach: %v", err)
	}
	if _, err := store.Get(only.ID); err == nil {
		t.Fatalf("project-only asset should be deleted after its last owner detached")
	}
	blob := store.blobPath(only.Sha256)
	if _, serr := os.Stat(blob); !os.IsNotExist(serr) {
		t.Fatalf("project-only blob should be deleted: %v", serr)
	}
	if _, err := store.DetachFromProject(proj.ID, "proj-a"); err != nil {
		t.Fatalf("detach shared: %v", err)
	}
	got, err := store.Get(proj.ID)
	if err != nil || len(got.ProjectIDs) != 1 || got.ProjectIDs[0] != "proj-b" || !IsLibraryAsset(got) {
		t.Fatalf("after detach = %+v, %v", got, err)
	}

	// RemoveFromProject removes ownership and deletes project-only records.
	only2, err := store.PutBytesScoped([]byte("only-proj-b"), "text/plain", Source{Kind: "upload"}, Scope{Kind: KindProject, ProjectID: "proj-b"})
	if err != nil {
		t.Fatal(err)
	}
	_, deleted, err := store.RemoveFromProject("proj-b")
	if err != nil || deleted != 1 {
		t.Fatalf("RemoveFromProject = deleted %d, %v", deleted, err)
	}
	if _, err := store.Get(only2.ID); err == nil {
		t.Fatalf("project-only record should be deleted by RemoveFromProject")
	}
	if got, _ := store.Read(lib.ID); !bytes.Equal(got, []byte("library-bytes")) {
		t.Fatalf("library asset should be untouched")
	}
}
