package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"0.1.0", "0.1.1", -1},
		{"0.2.0", "0.1.9", 1},
		{"v1.0.0", "1.0.0", 0},
		{"0.1.0-dev", "0.1.0", -1},
		{"0.1.0-dev", "0.1.0-dev.1", -1},
		{"0.1.0-dev.2", "0.1.0-dev.10", -1},
		{"0.1.0-alpha", "0.1.0-beta", -1},
		{"0.1.0-1", "0.1.0-alpha", -1},
		{"1.0.0+build5", "1.0.0", 0},
		{"0.10.0", "0.9.9", 1},
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestDefaultChannelAndBaseURL(t *testing.T) {
	if got := DefaultChannel("0.1.0-dev"); got != ChannelNext {
		t.Fatalf("prerelease channel = %q", got)
	}
	if got := DefaultChannel("0.1.0"); got != ChannelStable {
		t.Fatalf("release channel = %q", got)
	}
	t.Setenv(EnvBaseURL, "https://mirror.example/")
	if got := BaseURL(""); got != "https://mirror.example" {
		t.Fatalf("BaseURL env = %q", got)
	}
	if got := BaseURL("https://flag.example/"); got != "https://flag.example" {
		t.Fatalf("BaseURL flag = %q", got)
	}
}

func TestManifestURLAndResolveURL(t *testing.T) {
	u, err := ManifestURL("https://dl.vivat-ai.com/", ChannelNext)
	if err != nil || u != "https://dl.vivat-ai.com/update/next.json" {
		t.Fatalf("ManifestURL = %q, %v", u, err)
	}
	if _, err := ManifestURL("https://dl.vivat-ai.com", "../etc"); err == nil {
		t.Fatal("ManifestURL accepted an unsafe channel")
	}
	if got := ResolveURL("https://dl.vivat-ai.com", "https://other.example/a"); got != "https://other.example/a" {
		t.Fatalf("ResolveURL absolute = %q", got)
	}
	if got := ResolveURL("https://dl.vivat-ai.com/", "/v/1/vivat"); got != "https://dl.vivat-ai.com/v/1/vivat" {
		t.Fatalf("ResolveURL relative = %q", got)
	}
}

// fakeRelease serves one binary + channel manifest from an httptest server.
type fakeRelease struct {
	srv     *httptest.Server
	bin     []byte
	sha     string
	version string
}

func newFakeRelease(t *testing.T, version string) *fakeRelease {
	t.Helper()
	f := &fakeRelease{bin: []byte("vivat-new-binary-" + version), version: version}
	sum := sha256.Sum256(f.bin)
	f.sha = hex.EncodeToString(sum[:])
	mux := http.NewServeMux()
	mux.HandleFunc("/v/"+version+"/vivat", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(f.bin)
	})
	mux.HandleFunc("/update/next.json", func(w http.ResponseWriter, r *http.Request) {
		m := Manifest{
			Channel: ChannelNext,
			Version: version,
			Notes:   "test build",
			Assets: map[string]Asset{
				CurrentPlatformKey(): {URL: f.srv.URL + "/v/" + version + "/vivat", SHA256: f.sha, Size: int64(len(f.bin))},
				"plan9/mips":         {URL: "/v/" + version + "/vivat", SHA256: f.sha},
			},
		}
		_ = json.NewEncoder(w).Encode(m)
	})
	mux.HandleFunc("/update/stable.json", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	mux.HandleFunc("/update/broken.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"channel":"broken","version":"","assets":{}}`))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func TestCheck(t *testing.T) {
	f := newFakeRelease(t, "0.2.0")
	ctx := context.Background()

	res, err := Check(ctx, http.DefaultClient, f.srv.URL, ChannelNext, "0.1.0")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !res.Available || res.Latest != "0.2.0" || res.Current != "0.1.0" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Asset == nil || res.Asset.SHA256 != f.sha || res.Asset.Size != int64(len(f.bin)) {
		t.Fatalf("asset = %+v", res.Asset)
	}
	if res.Notes != "test build" || !strings.HasSuffix(res.ManifestURL, "/update/next.json") {
		t.Fatalf("metadata = %+v", res)
	}

	res, err = Check(ctx, http.DefaultClient, f.srv.URL, ChannelNext, "0.2.0")
	if err != nil {
		t.Fatalf("Check same: %v", err)
	}
	if res.Available || res.Asset != nil {
		t.Fatalf("expected up to date, got %+v", res)
	}

	if _, err := Check(ctx, http.DefaultClient, f.srv.URL, ChannelStable, "0.1.0"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("missing stable manifest err = %v", err)
	}
	if _, err := Check(ctx, http.DefaultClient, f.srv.URL, "broken", "0.1.0"); err == nil {
		t.Fatal("expected manifest validation error")
	}
}

func TestCheckMissingPlatformBuild(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/update/next.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Manifest{
			Channel: ChannelNext, Version: "9.9.9",
			Assets: map[string]Asset{"plan9/mips": {URL: "/x", SHA256: "abc"}},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	_, err := Check(context.Background(), http.DefaultClient, srv.URL, ChannelNext, "0.1.0")
	if err == nil || !strings.Contains(err.Error(), "no build for "+CurrentPlatformKey()) {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallToReplacesBinary(t *testing.T) {
	f := newFakeRelease(t, "0.2.0")
	dir := t.TempDir()
	exe := filepath.Join(dir, "vivat")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	asset := Asset{URL: f.srv.URL + "/v/0.2.0/vivat", SHA256: f.sha, Size: int64(len(f.bin))}
	dest, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, asset, exe)
	if err != nil {
		t.Fatalf("InstallTo: %v", err)
	}
	if dest != exe {
		t.Fatalf("dest = %q, want %q", dest, exe)
	}
	got, err := os.ReadFile(exe)
	if err != nil || string(got) != string(f.bin) {
		t.Fatalf("replaced content = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(exe)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("installed binary not executable: %v", info.Mode())
		}
	}
	// No temp files left behind.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".vivat-update-") {
			t.Fatalf("leftover temp file %s", e.Name())
		}
	}
}

func TestInstallToRejectsBadChecksum(t *testing.T) {
	f := newFakeRelease(t, "0.2.0")
	dir := t.TempDir()
	exe := filepath.Join(dir, "vivat")
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	asset := Asset{URL: f.srv.URL + "/v/0.2.0/vivat", SHA256: strings.Repeat("0", 64)}
	if _, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, asset, exe); err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old-binary" {
		t.Fatalf("binary changed after failed verification: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".vivat-update-") {
			t.Fatalf("leftover temp file after failure %s", e.Name())
		}
	}

	// Wrong declared size is rejected too.
	asset = Asset{URL: f.srv.URL + "/v/0.2.0/vivat", SHA256: f.sha, Size: 1}
	if _, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, asset, exe); err == nil || !strings.Contains(err.Error(), "size mismatch") {
		t.Fatalf("size err = %v", err)
	}
	// Missing sha256 / url and HTTP errors surface cleanly.
	if _, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, Asset{URL: f.srv.URL}, exe); err == nil || !strings.Contains(err.Error(), "no sha256") {
		t.Fatalf("no-sha err = %v", err)
	}
	if _, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, Asset{SHA256: f.sha}, exe); err == nil || !strings.Contains(err.Error(), "no url") {
		t.Fatalf("no-url err = %v", err)
	}
	asset = Asset{URL: "/missing", SHA256: f.sha}
	if _, err := InstallTo(context.Background(), http.DefaultClient, f.srv.URL, asset, exe); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("404 err = %v", err)
	}
}
