package materialize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/storage"
)

type putCall struct {
	key  string
	mime string
	size int64
	data string
}

func stubPut(t *testing.T) (*[]putCall, *int) {
	t.Helper()
	oldVerify := verifyObject
	verifyObject = func(context.Context, *Uploader, string) (bool, error) { return true, nil }
	t.Cleanup(func() { verifyObject = oldVerify })
	old := putObject
	var calls []putCall
	count := 0
	putObject = func(_ context.Context, s storage.Settings, key, mimeType string, size int64, body io.Reader) (string, error) {
		data, _ := io.ReadAll(body)
		calls = append(calls, putCall{key: key, mime: mimeType, size: size, data: string(data)})
		count++
		return "etag", nil
	}
	t.Cleanup(func() { putObject = old })
	return &calls, &count
}

func aliyunConfig(endpoint string) *config.Config {
	return &config.Config{Storage: config.Storage{Backend: "oss", OSS: &config.OSS{
		Provider: "aliyun", Bucket: "b", Endpoint: endpoint, AccessKeyID: "ak", AccessKeySecret: "sk",
	}}}
}

func TestPublicURLUploadsOnceAndSigns(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	calls, count := stubPut(t)
	up, err := New(aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("hello-image-bytes")
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])

	url1, uploaded, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || !uploaded {
		t.Fatalf("first PublicURL: uploaded=%v err=%v", uploaded, err)
	}
	wantKey := "vivat/viv/" + sha[:2] + "/" + sha + ".png"
	if len(*calls) != 1 || *count != 1 {
		t.Fatalf("put calls = %d", len(*calls))
	}
	c := (*calls)[0]
	if c.key != wantKey || c.mime != "image/png" || c.size != int64(len(data)) || c.data != string(data) {
		t.Fatalf("put call = %+v", c)
	}
	if !strings.HasPrefix(url1, "https://b.oss-cn-hangzhou.aliyuncs.com/"+wantKey+"?") {
		t.Fatalf("signed url = %q", url1)
	}
	if !strings.Contains(url1, "Signature=") || !strings.Contains(url1, "OSSAccessKeyId=ak") {
		t.Fatalf("signed url missing signature params: %q", url1)
	}

	// same bytes again: cached, no second upload, still a usable URL
	url2, uploaded2, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || uploaded2 || *count != 1 {
		t.Fatalf("second PublicURL: uploaded=%v count=%d err=%v", uploaded2, *count, err)
	}
	if url2 == "" {
		t.Fatal("second URL is empty")
	}
	// a fresh uploader (new process) finds the persisted index
	up2, err := New(aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com"))
	if err != nil {
		t.Fatal(err)
	}
	if _, uploaded3, err := up2.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded3 || *count != 1 {
		t.Fatalf("persisted index not used: uploaded=%v count=%d err=%v", uploaded3, *count, err)
	}
	// a different storage profile does not reuse the index entry
	cfg3 := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg3.Storage.OSS.Bucket = "other"
	up3, _ := New(cfg3)
	if _, uploaded4, err := up3.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded4 {
		t.Fatalf("other bucket should upload again: uploaded=%v err=%v", uploaded4, err)
	}
	if (*calls)[1].key != wantKey {
		t.Fatalf("second upload key = %q", (*calls)[1].key)
	}
	indexData, err := os.ReadFile(up.indexPath)
	if err != nil || !strings.Contains(string(indexData), sha) {
		t.Fatalf("index file missing sha: %v", err)
	}
}

func TestProfileFingerprintPreventsCrossConfigReuse(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	data := []byte("profile-fingerprint-bytes")
	endpoint := "https://oss-cn-hangzhou.aliyuncs.com"

	upA, err := New(aliyunConfig(endpoint))
	if err != nil {
		t.Fatal(err)
	}
	if _, uploaded, err := upA.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded {
		t.Fatalf("first upload: uploaded=%v err=%v", uploaded, err)
	}
	// Same config → cache reuse.
	upSame, _ := New(aliyunConfig(endpoint))
	if upSame.Profile() != upA.Profile() {
		t.Fatalf("same config profile changed: %q vs %q", upSame.Profile(), upA.Profile())
	}
	if _, uploaded, err := upSame.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded || *count != 1 {
		t.Fatalf("same config should reuse cache: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
	// Different AccessKeyID → different profile → must upload again.
	cfgKey := aliyunConfig(endpoint)
	cfgKey.Storage.OSS.AccessKeyID = "ak-other-account"
	upKey, _ := New(cfgKey)
	if upKey.Profile() == upA.Profile() {
		t.Fatalf("access key change must change profile: %q", upKey.Profile())
	}
	if _, uploaded, err := upKey.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded {
		t.Fatalf("different access key must not reuse cache: uploaded=%v err=%v", uploaded, err)
	}
	// Different path prefix / public CDN base → different profile → upload again.
	cfgPath := aliyunConfig(endpoint)
	cfgPath.Storage.OSS.PathPrefix = "/media/vivat/"
	upPath, _ := New(cfgPath)
	if upPath.Profile() == upA.Profile() {
		t.Fatalf("path prefix change must change profile: %q", upPath.Profile())
	}
	if _, uploaded, err := upPath.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded {
		t.Fatalf("different path prefix must not reuse cache: uploaded=%v err=%v", uploaded, err)
	}
	cfgCDN := aliyunConfig(endpoint)
	cfgCDN.Storage.OSS.PublicBaseURL = "https://cdn.example.com/"
	upCDN, _ := New(cfgCDN)
	if upCDN.Profile() == upA.Profile() {
		t.Fatalf("public base URL change must change profile: %q", upCDN.Profile())
	}
	if _, uploaded, err := upCDN.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded {
		t.Fatalf("different public base URL must not reuse cache: uploaded=%v err=%v", uploaded, err)
	}
	// Profile-scoped Where: upA sees only its own profile's copy.
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	hits, werr := upA.Where(sha, time.Now())
	if werr != nil || len(hits) != 1 || hits[0].Profile != upA.Profile() {
		t.Fatalf("Where(profile-scoped) = %+v err=%v", hits, werr)
	}
}

func TestPublicBaseURLIsUsed(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	cfg := aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com")
	cfg.Storage.OSS.PublicBaseURL = "https://cdn.example.com/"
	cfg.Storage.OSS.PathPrefix = "/media/vivat/"
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("abc")
	url, uploaded, err := up.PublicURL(context.Background(), data, "video/mp4")
	if err != nil || !uploaded || *count != 1 {
		t.Fatalf("uploaded=%v err=%v", uploaded, err)
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	want := "https://cdn.example.com/media/vivat/viv/" + sha[:2] + "/" + sha + ".mp4"
	if url != want {
		t.Fatalf("url = %q, want %q", url, want)
	}
	if strings.Contains(url, "?") {
		t.Fatalf("public URL should not be signed: %q", url)
	}
}

func TestNewValidation(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	if _, err := New(nil); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("nil cfg err = %v", err)
	}
	if _, err := New(&config.Config{}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("no oss err = %v", err)
	}
	bad := aliyunConfig("https://x")
	bad.Storage.OSS.Bucket = ""
	if _, err := New(bad); err == nil || !strings.Contains(err.Error(), "bucket") {
		t.Fatalf("missing bucket err = %v", err)
	}
	bad = aliyunConfig("https://x")
	bad.Storage.OSS.AccessKeySecret = ""
	if _, err := New(bad); err == nil || !strings.Contains(err.Error(), "accessKeyId/accessKeySecret") {
		t.Fatalf("missing keys err = %v", err)
	}
	bad = aliyunConfig("https://x")
	bad.Storage.Backend = "local"
	if _, err := New(bad); err == nil || !strings.Contains(err.Error(), "not object storage") {
		t.Fatalf("backend err = %v", err)
	}
}

func TestUploadErrorIsWrapped(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	old := putObject
	putObject = func(context.Context, storage.Settings, string, string, int64, io.Reader) (string, error) {
		return "", errors.New("bucket unreachable")
	}
	defer func() { putObject = old }()
	up, err := New(aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := up.PublicURL(context.Background(), []byte("x"), "image/png"); err == nil || !strings.Contains(err.Error(), "upload media to object storage") {
		t.Fatalf("err = %v", err)
	}
	// nothing cached on failure → next call retries the upload
	putObject = func(context.Context, storage.Settings, string, string, int64, io.Reader) (string, error) {
		return "etag", nil
	}
	if _, uploaded, err := up.PublicURL(context.Background(), []byte("x"), "image/png"); err != nil || !uploaded {
		t.Fatalf("retry: uploaded=%v err=%v", uploaded, err)
	}
}

func TestReuseReuploadsWhenObjectMissing(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, count := stubPut(t)
	missing := true
	verifyObject = func(context.Context, *Uploader, string) (bool, error) { return !missing, nil }
	up, err := New(aliyunConfig("https://oss-cn-hangzhou.aliyuncs.com"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("object-gone-from-bucket")
	if _, uploaded, err := up.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded || *count != 1 {
		t.Fatalf("first upload: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
	// Index entry is fresh, but the object is gone from the bucket: once the
	// short verification cache lapses the reuse path detects it and re-uploads
	// under the same key.
	up.mu.Lock()
	for k := range up.verified {
		up.verified[k] = time.Now().Add(-2 * verifyCacheTTL)
	}
	up.mu.Unlock()
	if _, uploaded, err := up.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded || *count != 2 {
		t.Fatalf("missing object should re-upload: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
	// A successful re-upload is cached as verified: the next reuse skips the check.
	if _, uploaded, err := up.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded || *count != 2 {
		t.Fatalf("verified reuse should not re-upload: uploaded=%v count=%d err=%v", uploaded, *count, err)
	}
}

func TestNewForProviderRoutesByProvider(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Storage: config.Storage{
		Backend: "vivat",
		Vivat:   &config.Vivat{BaseURL: "https://gw.example.com", APIKey: "sk-official"},
		OSS:     &config.OSS{Provider: "aliyun", Bucket: "b", Endpoint: "https://oss.example.com", AccessKeyID: "ak", AccessKeySecret: "sk"},
	}}

	// Official vivat-api provider: always Files API uploader + gateway handles,
	// even when storage.backend says oss.
	up, through, err := NewForProvider(cfg, "vivat-api-minimax-video-v2", "https://gw.example.com", "sk-provider-key")
	if err != nil || !through || up.Mode() != "vivat" {
		t.Fatalf("official provider: mode=%v through=%v err=%v", up, through, err)
	}
	// Third-party provider: user's own OSS, never the official uploader, even
	// when storage.backend=vivat.
	up2, through2, err := NewForProvider(cfg, "minimax-video", "https://third.example.com", "sk-third")
	if err != nil || through2 || up2.Mode() != "oss" {
		t.Fatalf("third-party provider: mode=%v through=%v err=%v", up2, through2, err)
	}
	if up2.Setting.Bucket != "b" {
		t.Fatalf("third-party provider should use user's OSS bucket, got %+v", up2.Setting)
	}
	// Third-party without storage.oss must error even if storage.vivat exists.
	noOSS := &config.Config{Storage: config.Storage{Backend: "vivat", Vivat: cfg.Storage.Vivat}}
	if _, _, err := NewForProvider(noOSS, "minimax-video", "https://third.example.com", "k"); err == nil || !strings.Contains(err.Error(), "third-party providers require your own object storage") {
		t.Fatalf("third-party without OSS err = %v", err)
	}
	// Official provider ignores missing OSS (needs only the provider API key).
	if _, through3, err := NewForProvider(noOSS, "vivat-api-minimax-video-v2", "https://gw.example.com", "sk-provider-key"); err != nil || !through3 {
		t.Fatalf("official provider without OSS err = %v through=%v", err, through3)
	}
}
