package materialize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/storage"
)

func shaOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func seedIndex(t *testing.T, up *Uploader, entries map[string]IndexEntry) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(up.IndexPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(indexFile{Version: 2, Entries: entries}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(up.IndexPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestParseObjectTTL(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		bad  bool
	}{
		{"", DefaultObjectTTL, false},
		{"0", 0, false},
		{"never", 0, false},
		{"off", 0, false},
		{"24h", 24 * time.Hour, false},
		{"30m", 30 * time.Minute, false},
		{"7d", 7 * 24 * time.Hour, false},
		{"2w", 14 * 24 * time.Hour, false},
		{"1.5d", 36 * time.Hour, false},
		{"abc", 0, true},
		{"-1h", 0, true},
	}
	for _, c := range cases {
		got, err := ParseObjectTTL(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("ParseObjectTTL(%q) should fail", c.in)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("ParseObjectTTL(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
}

func TestExpiredEntryIsReuploaded(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "24h"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("ttl-data")
	sha := shaOf(data)
	key := "vivat/viv/" + sha[:2] + "/" + sha + ".png"
	seedIndex(t, up, map[string]IndexEntry{
		up.cacheKey(sha): {Key: key, UploadedAt: time.Now().UTC().Add(-25 * time.Hour)},
	})
	up2, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(up2.Expired(time.Now())); got != 1 {
		t.Fatalf("expired entries = %d, want 1", got)
	}
	url, uploaded, err := up2.PublicURL(context.Background(), data, "image/png")
	if err != nil || !uploaded || *count != 1 {
		t.Fatalf("expired entry should be re-uploaded: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
	if !strings.Contains(url, key) {
		t.Fatalf("url = %q, want key %q", url, key)
	}
	// fresh again: no second upload
	if _, uploaded2, err := up2.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded2 || *count != 1 {
		t.Fatalf("renewed entry should be fresh: uploaded=%v count=%d err=%v", uploaded2, *count, err)
	}
	if got := len(up2.Expired(time.Now())); got != 0 {
		t.Fatalf("entries should be fresh after re-upload, expired=%d", got)
	}
	if exp := up2.ExpiresAt(up2.Entries()[0]); exp.Before(time.Now()) {
		t.Fatalf("expiresAt = %v should be in the future", exp)
	}
	raw, err := os.ReadFile(up2.IndexPath())
	if err != nil || !strings.Contains(string(raw), `"version": 2`) || !strings.Contains(string(raw), sha) {
		t.Fatalf("index after re-upload: %v %s", err, raw)
	}
}

func TestObjectTTLZeroNeverExpires(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "0"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if up.ObjectTTL() != 0 {
		t.Fatalf("objectTtl = %v", up.ObjectTTL())
	}
	data := []byte("forever")
	sha := shaOf(data)
	key := "vivat/viv/" + sha[:2] + "/" + sha + ".png"
	seedIndex(t, up, map[string]IndexEntry{
		up.cacheKey(sha): {Key: key, UploadedAt: time.Now().UTC().Add(-365 * 24 * time.Hour)},
	})
	up2, _ := New(cfg)
	if got := len(up2.Expired(time.Now())); got != 0 {
		t.Fatalf("ttl=0 should never expire, got %d", got)
	}
	if _, uploaded, err := up2.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded || *count != 0 {
		t.Fatalf("ttl=0 should reuse the entry: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
}

func TestLegacyIndexEntriesCountAsExpired(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("legacy")
	sha := shaOf(data)
	key := "vivat/viv/" + sha[:2] + "/" + sha + ".png"
	if err := os.MkdirAll(filepath.Dir(up.IndexPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	// version 1: bare map cache key -> object key, no timestamp
	legacy, _ := json.Marshal(map[string]string{up.cacheKey(sha): key})
	if err := os.WriteFile(up.IndexPath(), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	up2, _ := New(cfg)
	entries := up2.Entries()
	if len(entries) != 1 || entries[0].Key != key || !entries[0].UploadedAt.IsZero() {
		t.Fatalf("legacy entries = %+v", entries)
	}
	// With the default (never expire) TTL, Expired() stays empty, but a
	// timeless legacy entry is still not "fresh" (unknown age): using it
	// re-uploads and migrates the index to v2.
	if got := len(up2.Expired(time.Now())); got != 0 {
		t.Fatalf("default ttl should not report expired entries, got %d", got)
	}
	// using it re-uploads and migrates the index to v2
	if _, uploaded, err := up2.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded || *count != 1 {
		t.Fatalf("legacy entry should be re-uploaded: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
	raw, _ := os.ReadFile(up2.IndexPath())
	if !strings.Contains(string(raw), `"version": 2`) {
		t.Fatalf("index was not migrated: %s", raw)
	}
}

func TestGCDeletesExpiredObjects(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	oldDelete := deleteObject
	var deleted []string
	deleteObject = func(_ storage.Settings, key string) error {
		deleted = append(deleted, key)
		return nil
	}
	defer func() { deleteObject = oldDelete }()

	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "1h"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	otherProfile := "tencent|otherbucket|https://cos.ap-guangzhou.myqcloud.com"
	seedIndex(t, up, map[string]IndexEntry{
		up.cacheKey("aaa"):    {Key: "vivat/viv/aa/aaa.png", UploadedAt: now.Add(-2 * time.Hour)},
		up.cacheKey("bbb"):    {Key: "vivat/viv/bb/bbb.png", UploadedAt: now.Add(-10 * time.Minute)},
		otherProfile + "|ccc": {Key: "vivat/viv/cc/ccc.png", UploadedAt: now.Add(-5 * time.Hour)},
	})
	up2, _ := New(cfg)

	dry := up2.GC(now, true)
	if dry.Entries != 2 || dry.Expired != 1 || dry.Deleted != 0 || dry.Removed != 0 || len(dry.Keys) != 1 || dry.Keys[0] != "vivat/viv/aa/aaa.png" {
		t.Fatalf("dry-run gc = %+v", dry)
	}
	if len(deleted) != 0 || len(up2.Entries()) != 2 {
		t.Fatalf("dry-run must not delete or forget: deleted=%v entries=%d", deleted, len(up2.Entries()))
	}

	res := up2.GC(now, false)
	if res.Expired != 1 || res.Deleted != 1 || res.Removed != 1 || len(res.Failed) != 0 {
		t.Fatalf("gc = %+v", res)
	}
	if len(deleted) != 1 || deleted[0] != "vivat/viv/aa/aaa.png" {
		t.Fatalf("deleted = %v", deleted)
	}
	entries := up2.Entries()
	if len(entries) != 1 || entries[0].Key != "vivat/viv/bb/bbb.png" {
		t.Fatalf("entries after gc = %+v", entries)
	}
	raw, _ := os.ReadFile(up2.IndexPath())
	if strings.Contains(string(raw), "aaa.png") {
		t.Fatalf("expired entry still in index: %s", raw)
	}
	if !strings.Contains(string(raw), "bbb.png") || !strings.Contains(string(raw), "ccc.png") {
		t.Fatalf("fresh/other-profile entries lost: %s", raw)
	}
}

func TestGCDeleteFailureIsReported(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	oldDelete := deleteObject
	deleteObject = func(_ storage.Settings, key string) error { return errors.New("AccessDenied") }
	defer func() { deleteObject = oldDelete }()
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "1h"
	up, _ := New(cfg)
	now := time.Now().UTC()
	seedIndex(t, up, map[string]IndexEntry{
		up.cacheKey("aaa"): {Key: "vivat/viv/aa/aaa.png", UploadedAt: now.Add(-2 * time.Hour)},
	})
	up2, _ := New(cfg)
	res := up2.GC(now, false)
	if res.Failed == nil || len(res.Failed) != 1 || !strings.Contains(res.Failed[0], "AccessDenied") {
		t.Fatalf("gc failures = %+v", res)
	}
	if res.Deleted != 0 || res.Removed != 1 {
		t.Fatalf("gc = %+v", res)
	}
	// the entry is dropped anyway: next use re-uploads; bucket lifecycle is the backstop
	if len(up2.Entries()) != 0 {
		t.Fatalf("expired entry should be dropped from the index: %+v", up2.Entries())
	}
}
