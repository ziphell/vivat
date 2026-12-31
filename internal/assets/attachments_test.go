package assets

import (
	"testing"
	"time"
)

func TestAttachmentStagingBindPromoteLifecycle(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := NewStore(t.TempDir())

	// Staging attachment (uploaded, not yet sent).
	staging, err := store.PutBytesScoped([]byte("attachment-bytes"), "image/png", Source{Kind: "upload", Name: "a.png"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	if staging.Kind != KindAttachment {
		t.Fatalf("kind = %q", staging.Kind)
	}
	if lib, _ := store.List(); len(lib) != 0 {
		t.Fatalf("attachment must not appear in the library list: %+v", lib)
	}
	// Bound to a session: no longer staging, survives staging GC.
	if n, aerr := store.AttachToSession([]string{"asset:" + staging.ID}, "sess-1"); aerr != nil || n != 1 {
		t.Fatalf("AttachToSession = %d, %v", n, aerr)
	}
	if n, _ := store.AttachToSession([]string{staging.ID}, "sess-1"); n != 0 {
		t.Fatalf("AttachToSession should be idempotent, changed %d", n)
	}
	if deleted, _, _ := store.CleanupStagingAttachments(time.Now().Add(72*time.Hour), time.Hour, false); deleted != 0 {
		t.Fatalf("session-bound attachment must not be cleaned as staging: deleted=%d", deleted)
	}
	if bySess, _ := store.ListBySession("sess-1"); len(bySess) != 1 || bySess[0].ID != staging.ID {
		t.Fatalf("ListBySession = %+v", bySess)
	}
	// Promote to library: same id, kind flips, now visible in the library.
	promoted, err := store.PromoteToLibrary(staging.ID)
	if err != nil {
		t.Fatal(err)
	}
	if promoted.ID != staging.ID || !IsLibraryAsset(promoted) {
		t.Fatalf("promoted = %+v", promoted)
	}
	if lib, _ := store.List(); len(lib) != 1 || lib[0].ID != staging.ID {
		t.Fatalf("library list after promote = %+v", lib)
	}
	if again, _ := store.PromoteToLibrary(staging.ID); again.ID != staging.ID {
		t.Fatalf("promote should be idempotent")
	}

	// Detaching a session from a library asset only drops ownership.
	if updated, deleted, derr := store.DetachFromSession("sess-1"); derr != nil || updated != 1 || deleted != 0 {
		t.Fatalf("DetachFromSession(library) updated=%d deleted=%d err=%v", updated, deleted, derr)
	}
	if got, gerr := store.Get(staging.ID); gerr != nil || len(got.SessionIDs) != 0 || !IsLibraryAsset(got) {
		t.Fatalf("library asset after detach = %+v %v", got, gerr)
	}

	// Attachment-only record: last session detach deletes record + blob.
	bound, err := store.PutBytesScoped([]byte("bound-attachment"), "image/png", Source{Kind: "upload"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.AttachToSession([]string{bound.ID}, "sess-2")
	if updated, deleted, derr := store.DetachFromSession("sess-2"); derr != nil || updated != 0 || deleted != 1 {
		t.Fatalf("DetachFromSession(attachment) updated=%d deleted=%d err=%v", updated, deleted, derr)
	}
	if _, gerr := store.Get(bound.ID); gerr == nil {
		t.Fatalf("attachment-only record should be deleted after last detach")
	}

	// Staging TTL cleanup deletes unsent attachments older than ttl, ignoring
	// fresh ones.
	old, err := store.PutBytesScoped([]byte("old-staging"), "image/png", Source{Kind: "upload"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	now := old.CreatedAt.Add(DefaultStagingAttachmentTTL + time.Minute)
	fresh, err := store.PutBytesScoped([]byte("fresh-staging"), "image/png", Source{Kind: "upload"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	cleanNow := old.CreatedAt.Add(DefaultStagingAttachmentTTL + 2*time.Minute)
	fresh.CreatedAt = cleanNow // freshly uploaded at cleanup time
	if werr := store.writeMeta(fresh); werr != nil {
		t.Fatal(werr)
	}
	if deleted, freed, cerr := store.CleanupStagingAttachments(cleanNow, DefaultStagingAttachmentTTL, true); cerr != nil || deleted != 1 || freed == 0 {
		t.Fatalf("dry-run cleanup = %d %d %v", deleted, freed, cerr)
	}
	if _, gerr := store.Get(old.ID); gerr != nil {
		t.Fatalf("dry-run must not delete")
	}
	if _, _, cerr := store.CleanupStagingAttachments(cleanNow, DefaultStagingAttachmentTTL, false); cerr != nil {
		t.Fatal(cerr)
	}
	if _, gerr := store.Get(old.ID); gerr == nil {
		t.Fatalf("old staging attachment should be cleaned")
	}
	if _, gerr := store.Get(fresh.ID); gerr != nil {
		t.Fatalf("fresh attachment should survive: %v", gerr)
	}
	_ = now
}

func TestUsedAttachmentIsRetainedAndListedByScope(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := NewStore(t.TempDir())

	used, err := store.PutBytesScoped([]byte("used-input"), "image/png", Source{Kind: "upload", Name: "in.png"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	unused, err := store.PutBytesScoped([]byte("unused-input"), "image/png", Source{Kind: "upload", Name: "unused.png"}, Scope{Kind: KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	// Consuming it as a generation input marks it used.
	store.MarkUsed("asset:" + used.ID)
	store.MarkUsed(used.ID) // idempotent-ish: count increments, UsedAt stays
	got, _ := store.Get(used.ID)
	if got.UsedAt == nil || got.UseCount != 2 {
		t.Fatalf("used attachment = %+v", got)
	}
	// Staging GC only removes the never-used one.
	now := got.CreatedAt.Add(DefaultStagingAttachmentTTL + time.Hour)
	if deleted, _, cerr := store.CleanupStagingAttachments(now, DefaultStagingAttachmentTTL, false); cerr != nil || deleted != 1 {
		t.Fatalf("cleanup deleted=%d err=%v", deleted, cerr)
	}
	if _, gerr := store.Get(unused.ID); gerr == nil {
		t.Fatalf("unused staging attachment should be deleted")
	}
	if _, gerr := store.Get(used.ID); gerr != nil {
		t.Fatalf("used attachment must be retained: %v", gerr)
	}
	// Deleting the owning session keeps a used attachment too.
	_, _ = store.AttachToSession([]string{used.ID}, "sess-used")
	if updated, deleted, derr := store.DetachFromSession("sess-used"); derr != nil || deleted != 0 || updated != 1 {
		t.Fatalf("detach used attachment updated=%d deleted=%d err=%v", updated, deleted, derr)
	}
	if _, gerr := store.Get(used.ID); gerr != nil {
		t.Fatalf("used attachment must survive session detach: %v", gerr)
	}
	// Scope listing: attachment scope shows explicitly managed attachments;
	// library scope stays empty.
	res, serr := store.Search(ListOptions{Scope: "attachment"})
	if serr != nil || len(res.Assets) != 1 || res.Assets[0].ID != used.ID {
		t.Fatalf("Search attachment scope = %+v, %v", res, serr)
	}
	lib, _ := store.Search(ListOptions{})
	if len(lib.Assets) != 0 {
		t.Fatalf("library scope must stay empty: %+v", lib.Assets)
	}
	// Explicit management: delete removes it.
	if derr := store.Delete(used.ID); derr != nil {
		t.Fatalf("explicit delete: %v", derr)
	}
	if _, gerr := store.Get(used.ID); gerr == nil {
		t.Fatalf("explicitly deleted attachment should be gone")
	}
}
