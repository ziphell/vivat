package materialize

import (
	"os"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/storage"
)

func TestObjectsSummaryAndDelete(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, _ = stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "24h"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	freshKey := "vivat/viv/aa/fresh.png"
	oldKey := "vivat/viv/bb/old.png"
	seedIndex(t, up, map[string]IndexEntry{
		up.cacheKey("fresh"): {Key: freshKey, UploadedAt: now.Add(-time.Hour)},
		up.cacheKey("old"):   {Key: oldKey, UploadedAt: now.Add(-48 * time.Hour)},
	})
	up2, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	views := up2.Objects(now)
	if len(views) != 2 || views[0].Key != oldKey || !views[0].Expired || views[1].Expired {
		t.Fatalf("objects = %+v", views)
	}
	if views[1].ExpiresAt == nil || views[1].ExpiresAt.Before(now) || views[1].URL == "" {
		t.Fatalf("fresh object view = %+v", views[1])
	}
	sum := up2.Summary(now)
	if sum["configured"] != true || sum["entries"] != 2 || sum["expired"] != 1 || sum["bucket"] != "b" {
		t.Fatalf("summary = %v", sum)
	}

	// Delete: stub bucket delete; unknown key does not call it; failure keeps index.
	var deleted []string
	oldDelete := deleteObject
	fail := false
	deleteObject = func(_ storage.Settings, key string) error {
		deleted = append(deleted, key)
		if fail {
			return os.ErrInvalid
		}
		return nil
	}
	t.Cleanup(func() { deleteObject = oldDelete })
	if _, derr := up2.Delete("missing"); derr == nil {
		t.Fatal("untracked key should fail")
	}
	fail = true
	if _, derr := up2.Delete(oldKey); derr == nil {
		t.Fatal("bucket delete failure should be returned")
	}
	if len(up2.Objects(now)) != 2 {
		t.Fatalf("failed delete must keep index entries, got %+v", up2.Objects(now))
	}
	fail = false
	removed, derr := up2.Delete(oldKey)
	if derr != nil || removed != 1 || len(deleted) < 2 || deleted[len(deleted)-1] != oldKey {
		t.Fatalf("delete = removed %d err %v deleted %v", removed, derr, deleted)
	}
	if got := up2.Objects(now); len(got) != 1 || got[0].Key != freshKey {
		t.Fatalf("after delete objects = %+v", got)
	}
	// persisted index drops the entry
	up3, _ := New(cfg)
	if got := up3.Objects(now); len(got) != 1 || got[0].Key != freshKey {
		t.Fatalf("persisted after delete = %+v", got)
	}
}
