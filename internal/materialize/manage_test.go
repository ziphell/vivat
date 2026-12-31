package materialize

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestMaterializeRecordsSourceAndViews(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.ObjectTTL = "24h"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("materialize-source-bytes")
	src := `C:\work\clip.mp4`
	if _, uploaded, uerr := up.PublicURLFrom(context.Background(), data, "video/mp4", src); uerr != nil || !uploaded {
		t.Fatalf("first upload: uploaded=%v err=%v", uploaded, uerr)
	}
	now := time.Now()
	views := up.AllViews(now)
	if len(views) != 1 {
		t.Fatalf("views = %d", len(views))
	}
	v := views[0]
	if v.Backend != "oss" || v.Source != src || v.Size != int64(len(data)) || v.SHA != shaOf(data) || v.ExpiresAt == nil || v.Expired {
		t.Fatalf("view = %+v", v)
	}
	// ReadIndexViews works without a configured backend and sees the same entry.
	read, rerr := ReadIndexViews(now)
	if rerr != nil || len(read) != 1 || read[0].Source != src || read[0].SHA != shaOf(data) {
		t.Fatalf("ReadIndexViews = %+v, %v", read, rerr)
	}
	// Reuse records LastUsedAt.
	if _, uploaded, uerr := up.PublicURLFrom(context.Background(), data, "video/mp4", src); uerr != nil || uploaded {
		t.Fatalf("reuse: uploaded=%v err=%v", uploaded, uerr)
	}
	views = up.AllViews(time.Now())
	if views[0].LastUsedAt == nil {
		t.Fatalf("reuse should record lastUsedAt")
	}

	// Where resolves a local file with identical bytes, a raw sha and an asset id.
	path := filepath.Join(t.TempDir(), "copy.mp4")
	if werr := os.WriteFile(path, data, 0o644); werr != nil {
		t.Fatal(werr)
	}
	for _, target := range []string{path, shaOf(data)} {
		hits, herr := up.Where(target, time.Now())
		if herr != nil || len(hits) != 1 || hits[0].Source != src {
			t.Fatalf("Where(%s) = %+v, %v", target, hits, herr)
		}
	}
	asset, aerr := assets.NewStore(config.Home()).PutBytes(data, "video/mp4", assets.Source{Kind: "upload"})
	if aerr != nil {
		t.Fatal(aerr)
	}
	if hits, herr := up.Where("asset:"+asset.ID, time.Now()); herr != nil || len(hits) != 1 {
		t.Fatalf("Where(asset) = %+v, %v", hits, herr)
	}
	if _, herr := up.Where(filepath.Join(t.TempDir(), "missing.bin"), time.Now()); herr == nil {
		t.Fatalf("Where(missing path) should error")
	}
}

func TestVerifyReportsMissingAndPrunes(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	first := []byte("verify-first")
	second := []byte("verify-second")
	if _, _, uerr := up.PublicURLFrom(context.Background(), first, "image/png", "a.png"); uerr != nil {
		t.Fatal(uerr)
	}
	if _, _, uerr := up.PublicURLFrom(context.Background(), second, "image/png", "b.png"); uerr != nil {
		t.Fatal(uerr)
	}
	oldStrict := strictVerifyObject
	probes := 0
	strictVerifyObject = func(_ context.Context, _ *Uploader, key string) (bool, error) {
		probes++
		return !strings.Contains(key, shaOf(first)), nil
	}
	t.Cleanup(func() { strictVerifyObject = oldStrict })

	// Default verify must NOT touch OSS: every probe is a billable request.
	res := up.Verify(context.Background(), VerifyOptions{})
	if !res.Skipped || res.Checked != 0 || probes != 0 {
		t.Fatalf("default OSS verify must skip remote probes: %+v probes=%d", res, probes)
	}
	if len(up.AllViews(time.Now())) != 2 {
		t.Fatalf("skipped verify must keep the local index intact")
	}
	res = up.Verify(context.Background(), VerifyOptions{ScanOSS: true, Now: time.Now()})
	if res.Checked != 2 || res.Missing != 1 || res.OK != 1 || res.Pruned != 0 {
		t.Fatalf("verify(no prune) = %+v", res)
	}
	if len(up.AllViews(time.Now())) != 2 {
		t.Fatalf("no-prune verify must keep the local index intact")
	}
	res = up.Verify(context.Background(), VerifyOptions{Prune: true, ScanOSS: true, Now: time.Now()})
	if res.Missing != 1 || res.Pruned != 1 {
		t.Fatalf("verify(prune) = %+v", res)
	}
	views := up.AllViews(time.Now())
	if len(views) != 1 || views[0].SHA != shaOf(second) {
		t.Fatalf("after prune views = %+v", views)
	}

	// Expired-but-still-remote entries are reported as expired (gc candidates).
	up.mu.Lock()
	for ck, e := range up.index {
		e.UploadedAt = time.Now().Add(-72 * time.Hour)
		past := time.Now().Add(-24 * time.Hour)
		e.ServerExpiresAt = &past
		up.index[ck] = e
		_ = ck
	}
	up.mu.Unlock()
	strictVerifyObject = func(context.Context, *Uploader, string) (bool, error) { return true, nil }
	res = up.Verify(context.Background(), VerifyOptions{ScanOSS: true, Now: time.Now()})
	if res.Expired != 1 || res.OK != 1 || res.Missing != 0 {
		t.Fatalf("expired verify = %+v", res)
	}
}

func TestVivatVerifyAgainstServer(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	st, srv := newFakeVivatServer(t)
	up, err := New(vivatConfig(srv.URL, "sk-vm-testkey"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("vivat-verify-bytes")
	handle, _, uerr := up.PublicURLFrom(context.Background(), data, "image/png", "C:\\media\\a.png")
	if uerr != nil {
		t.Fatal(uerr)
	}
	res := up.Verify(context.Background(), VerifyOptions{Now: time.Now()})
	if res.Backend != "vivat" || res.Skipped || res.Checked != 1 || res.OK != 1 || res.Missing != 0 {
		t.Fatalf("vivat verify = %+v", res)
	}
	// Simulate server-side drift (file expired/deleted remotely).
	id := strings.TrimPrefix(handle, "vivat_file://")
	st.mu.Lock()
	delete(st.files, id)
	st.mu.Unlock()
	res = up.Verify(context.Background(), VerifyOptions{Prune: true, Now: time.Now()})
	if res.Missing != 1 || res.Pruned != 1 || len(up.AllViews(time.Now())) != 0 {
		t.Fatalf("vivat verify after remote delete = %+v views=%+v", res, up.AllViews(time.Now()))
	}
}
