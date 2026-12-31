package agent

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
)

func TestSessionEntryBindsAttachmentAndRemoveCascades(t *testing.T) {
	home := t.TempDir()
	store := assets.NewStore(home)
	att, err := store.PutBytesScoped([]byte("att-bytes"), "image/png", assets.Source{Kind: "upload", Name: "a.png"}, assets.Scope{Kind: assets.KindAttachment})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := store.PutBytes([]byte("lib-bytes"), "image/png", assets.Source{Kind: "generate"})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	// Sending a message referencing the attachment binds it to the session.
	if _, err := sess.Append(Entry{Type: EntryMessage, Role: "user", Content: "use asset:" + att.ID + " and asset:" + lib.ID}); err != nil {
		t.Fatal(err)
	}
	gotAtt, _ := store.Get(att.ID)
	if len(gotAtt.SessionIDs) != 1 || gotAtt.SessionIDs[0] != sess.ID {
		t.Fatalf("attachment not bound to session: %+v", gotAtt)
	}
	gotLib, _ := store.Get(lib.ID)
	if len(gotLib.SessionIDs) != 1 || gotLib.SessionIDs[0] != sess.ID {
		t.Fatalf("library asset not recorded as session-owned: %+v", gotLib)
	}
	// Forking inherits ownership for the new session.
	fork, err := ForkSession(home, sess.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	gotAtt, _ = store.Get(att.ID)
	if len(gotAtt.SessionIDs) != 2 {
		t.Fatalf("fork should add its session as owner: %+v", gotAtt.SessionIDs)
	}
	// Removing the original session keeps the attachment (fork still owns it)
	// and the library asset.
	if err := RemoveSession(home, sess.ID); err != nil {
		t.Fatal(err)
	}
	gotAtt, gerr := store.Get(att.ID)
	if gerr != nil || len(gotAtt.SessionIDs) != 1 || gotAtt.SessionIDs[0] != fork.ID {
		t.Fatalf("attachment after removing original session = %+v, %v", gotAtt, gerr)
	}
	if _, lerr := store.Get(lib.ID); lerr != nil {
		t.Fatalf("library asset must survive session removal: %v", lerr)
	}
	// Removing the last owner deletes the attachment-only record.
	if err := RemoveSession(home, fork.ID); err != nil {
		t.Fatal(err)
	}
	if _, gerr := store.Get(att.ID); gerr == nil {
		t.Fatalf("attachment-only record should be deleted with its last owning session")
	}
	if _, lerr := store.Get(lib.ID); lerr != nil {
		t.Fatalf("library asset must still survive: %v", lerr)
	}
}
