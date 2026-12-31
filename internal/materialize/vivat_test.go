package materialize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

type fakeVivatFile struct {
	id        string
	sha       string
	purpose   string
	data      []byte
	expiresAt time.Time
}

type fakeVivatServer struct {
	mu           sync.Mutex
	files        map[string]*fakeVivatFile // by id
	bySha        map[string]*fakeVivatFile
	uploads      int
	urlCalls     int
	deletes      int
	ttl          time.Duration
	expireOnURL  map[string]bool
	lastAuth     string
	lastPurposes []string
}

func newFakeVivatServer(t *testing.T) (*fakeVivatServer, *httptest.Server) {
	t.Helper()
	st := &fakeVivatServer{files: map[string]*fakeVivatFile{}, bySha: map[string]*fakeVivatFile{}, ttl: 7 * 24 * time.Hour, expireOnURL: map[string]bool{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		st.lastAuth = r.Header.Get("authorization")
		if !strings.HasPrefix(st.lastAuth, "Bearer sk-vm-") {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key","code":"invalid_api_key"}}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files":
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				w.WriteHeader(400)
				return
			}
			purpose := r.FormValue("purpose")
			f, _, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(400)
				return
			}
			data, _ := io.ReadAll(f)
			_ = f.Close()
			st.uploads++
			st.lastPurposes = append(st.lastPurposes, purpose)
			sum := sha256.Sum256(data)
			sha := hex.EncodeToString(sum[:])
			exp := time.Now().Add(st.ttl).UTC()
			if existing, ok := st.bySha[sha]; ok {
				existing.expiresAt = exp
				existing.purpose = purpose
				existing.data = data
				delete(st.expireOnURL, existing.id)
				w.WriteHeader(200)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": existing.id, "object": "file", "status": "ready", "expires_at": exp.Format(time.RFC3339)})
				return
			}
			id := "file_" + sha[:12]
			rec := &fakeVivatFile{id: id, sha: sha, purpose: purpose, data: data, expiresAt: exp}
			st.files[id] = rec
			st.bySha[sha] = rec
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "object": "file", "status": "ready", "expires_at": exp.Format(time.RFC3339)})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/files/") && !strings.HasSuffix(r.URL.Path, "/url"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
			if rec, ok := st.files[id]; ok && time.Now().Before(rec.expiresAt) {
				_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "object": "file", "status": "ready"})
				return
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"message":"File not found","code":"file_not_found"}}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/files/") && strings.HasSuffix(r.URL.Path, "/url"):
			st.urlCalls++
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/files/"), "/url")
			rec, ok := st.files[id]
			if !ok {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"error":{"message":"File not found","code":"file_not_found"}}`))
				return
			}
			if st.expireOnURL[id] || !time.Now().Before(rec.expiresAt) {
				w.WriteHeader(410)
				_, _ = w.Write([]byte(`{"error":{"message":"File expired","code":"file_expired"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "url": "https://cdn.example.test/" + id + "?sig=abc", "transport": "presigned_url"})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/files/"):
			st.deletes++
			id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
			if rec, ok := st.files[id]; ok {
				delete(st.files, id)
				delete(st.bySha, rec.sha)
				_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "deleted": true})
				return
			}
			w.WriteHeader(404)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return st, srv
}

func vivatConfig(baseURL, key string) *config.Config {
	return &config.Config{Storage: config.Storage{Backend: "vivat", Vivat: &config.Vivat{BaseURL: baseURL, APIKey: key}}}
}

func TestVivatProfileIncludesAPIKey(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	st, srv := newFakeVivatServer(t)
	data := []byte("vivat-profile-key-bytes")
	upA, err := New(vivatConfig(srv.URL, "sk-vm-account-a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, uploaded, err := upA.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded {
		t.Fatalf("account A upload: uploaded=%v err=%v", uploaded, err)
	}
	// Same base URL + same key → cache reuse.
	upSame, _ := New(vivatConfig(srv.URL, "sk-vm-account-a"))
	if upSame.Profile() != upA.Profile() {
		t.Fatalf("same vivat config profile changed: %q vs %q", upSame.Profile(), upA.Profile())
	}
	if _, uploaded, err := upSame.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded || st.uploads != 1 {
		t.Fatalf("same key should reuse cache: uploaded=%v uploads=%d err=%v", uploaded, st.uploads, err)
	}
	// Same base URL but a different API key (another account) → different profile,
	// must not reuse file ids cached for account A.
	upB, err := New(vivatConfig(srv.URL, "sk-vm-account-b"))
	if err != nil {
		t.Fatal(err)
	}
	if upB.Profile() == upA.Profile() {
		t.Fatalf("api key change must change vivat profile: %q", upB.Profile())
	}
	if _, uploaded, err := upB.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded || st.uploads != 2 {
		t.Fatalf("different api key must upload: uploaded=%v uploads=%d err=%v", uploaded, st.uploads, err)
	}
}

func TestVivatBackendHandleDedupeAndFetchURL(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	st, srv := newFakeVivatServer(t)
	up, err := New(vivatConfig(srv.URL, "sk-vm-testkey"))
	if err != nil {
		t.Fatal(err)
	}
	if up.Mode() != "vivat" || up.BackendURL() != srv.URL {
		t.Fatalf("mode=%q base=%q", up.Mode(), up.BackendURL())
	}
	data := []byte("fake-image-bytes")
	sum := sha256.Sum256(data)
	wantID := "file_" + hex.EncodeToString(sum[:])[:12]

	// PublicURL returns the stable gateway handle and uploads once.
	handle, uploaded, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || !uploaded || handle != "vivat_file://"+wantID {
		t.Fatalf("first PublicURL = %q uploaded=%v err=%v", handle, uploaded, err)
	}
	if st.uploads != 1 || st.lastPurposes[0] != "image" || st.lastAuth != "Bearer sk-vm-testkey" {
		t.Fatalf("upload call wrong: uploads=%d purposes=%v auth=%q", st.uploads, st.lastPurposes, st.lastAuth)
	}
	// Same bytes again: index hit, no second upload.
	handle2, uploaded2, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || uploaded2 || handle2 != handle || st.uploads != 1 {
		t.Fatalf("second PublicURL = %q uploaded=%v uploads=%d err=%v", handle2, uploaded2, st.uploads, err)
	}
	// A fresh process (new Uploader, same home) reuses the persisted index.
	up2, err := New(vivatConfig(srv.URL, "sk-vm-testkey"))
	if err != nil {
		t.Fatal(err)
	}
	if _, uploaded3, err := up2.PublicURL(context.Background(), data, "image/png"); err != nil || uploaded3 || st.uploads != 1 {
		t.Fatalf("persisted index not reused: uploaded=%v uploads=%d err=%v", uploaded3, st.uploads, err)
	}
	// PublicFetchURL asks the gateway for a fetchable URL without re-uploading.
	fetchURL, uploaded4, err := up2.PublicFetchURL(context.Background(), data, "image/png")
	if err != nil || uploaded4 || fetchURL != "https://cdn.example.test/"+wantID+"?sig=abc" || st.uploads != 1 || st.urlCalls != 1 {
		t.Fatalf("PublicFetchURL = %q uploaded=%v uploads=%d urlCalls=%d err=%v", fetchURL, uploaded4, st.uploads, st.urlCalls, err)
	}

	// Non-media asset (srt) uses purpose=file and returns a fetchable URL.
	store := assets.NewStore(config.Home())
	srt := []byte("1\n00:00:00,000 --> 00:00:01,000\nhola\n\n")
	srtAsset, err := store.PutBytes(srt, assets.MimeSRT, assets.Source{Kind: "test"})
	if err != nil {
		t.Fatal(err)
	}
	srtURL, uploaded5, err := up2.PublicAssetURL(context.Background(), store, srtAsset.ID)
	if err != nil || !uploaded5 || !strings.HasPrefix(srtURL, "https://cdn.example.test/file_") {
		t.Fatalf("PublicAssetURL = %q uploaded=%v err=%v", srtURL, uploaded5, err)
	}
	if st.lastPurposes[len(st.lastPurposes)-1] != "file" {
		t.Fatalf("srt purpose = %q, want file", st.lastPurposes[len(st.lastPurposes)-1])
	}
}

func TestVivatBackendRefreshesExpired(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	st, srv := newFakeVivatServer(t)
	// Very short server TTL: entries fall inside the 5-minute refresh margin.
	st.ttl = time.Minute
	up, err := New(vivatConfig(srv.URL, "sk-vm-testkey"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("expiring-bytes")
	handle1, uploaded, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || !uploaded {
		t.Fatalf("first upload: %q %v %v", handle1, uploaded, err)
	}
	// Entry is not fresh (expires soon) -> re-upload refreshes the same file id.
	handle2, uploaded2, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil || !uploaded2 || handle2 != handle1 || st.uploads != 2 {
		t.Fatalf("refresh: handle=%q (want %q) uploaded=%v uploads=%d err=%v", handle2, handle1, uploaded2, st.uploads, err)
	}
	// Server reports the file expired when resolving the fetch URL: the
	// uploader re-uploads once and retries. First give the server a normal TTL
	// so the local entry is fresh again.
	id := strings.TrimPrefix(handle2, "vivat_file://")
	st.mu.Lock()
	st.ttl = 7 * 24 * time.Hour
	st.mu.Unlock()
	if _, uploaded3, err := up.PublicURL(context.Background(), data, "image/png"); err != nil || !uploaded3 || st.uploads != 3 {
		t.Fatalf("re-fresh upload: uploaded=%v uploads=%d err=%v", uploaded3, st.uploads, err)
	}
	st.mu.Lock()
	st.expireOnURL[id] = true
	st.mu.Unlock()
	fetchURL, uploaded4, err := up.PublicFetchURL(context.Background(), data, "image/png")
	if err != nil || !uploaded4 || !strings.HasPrefix(fetchURL, "https://cdn.example.test/"+id) {
		t.Fatalf("expired fetch: url=%q uploaded=%v err=%v", fetchURL, uploaded4, err)
	}
	if st.uploads != 4 || st.urlCalls != 2 {
		t.Fatalf("expected one re-upload and two url calls: uploads=%d urlCalls=%d", st.uploads, st.urlCalls)
	}
}

func TestVivatBackendFallsBackToProviderCredentials(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	_, srv := newFakeVivatServer(t)
	// No storage.vivat block: credentials come from a configured vivat-api
	// provider (as created by `vivat connect vivat-api`).
	cfg := &config.Config{
		Storage: config.Storage{Backend: "vivat"},
		Providers: map[string]config.Provider{
			"vivat-api-chat": {Protocol: "vivat-api-chat", APIKey: "sk-vm-fromprovider", BaseURL: srv.URL},
		},
	}
	up, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if up.BackendURL() != srv.URL {
		t.Fatalf("base url = %q", up.BackendURL())
	}
	if _, _, err := up.PublicURL(context.Background(), []byte("bytes"), "image/png"); err != nil {
		t.Fatalf("upload with provider credentials: %v", err)
	}
	// Without any key, New fails with an actionable message.
	if _, err := New(&config.Config{Storage: config.Storage{Backend: "vivat"}}); err == nil || !strings.Contains(err.Error(), "vivat") {
		t.Fatalf("expected missing key error, got %v", err)
	}
	// Redacted config hides the storage API key.
	red := vivatConfig("https://api.example.test", "sk-vm-secret").Redacted()
	if red.Storage.Vivat == nil || red.Storage.Vivat.APIKey != "<redacted>" {
		t.Fatalf("storage.vivat.apiKey not redacted: %+v", red.Storage.Vivat)
	}
}

func TestVivatBackendDeleteAndGC(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	st, srv := newFakeVivatServer(t)
	up, err := New(vivatConfig(srv.URL, "sk-vm-testkey"))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("delete-me")
	handle, _, err := up.PublicURL(context.Background(), data, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if removed, err := up.Delete(handle); err != nil || removed != 1 {
		t.Fatalf("Delete = %d %v", removed, err)
	}
	if st.deletes != 1 {
		t.Fatalf("server deletes = %d", st.deletes)
	}
	if _, err := up.Delete(handle); err == nil {
		t.Fatalf("second Delete should report untracked entry")
	}

	// GC drops expired entries and deletes their server files.
	data2 := []byte("gc-me")
	if _, _, err := up.PublicURL(context.Background(), data2, "image/png"); err != nil {
		t.Fatal(err)
	}
	up.mu.Lock()
	for ck, entry := range up.index {
		past := time.Now().Add(-time.Hour)
		entry.ServerExpiresAt = &past
		up.index[ck] = entry
	}
	up.mu.Unlock()
	res := up.GC(time.Now(), false)
	if res.Expired != 1 || res.Removed != 1 || res.Deleted != 1 || len(res.Failed) != 0 {
		t.Fatalf("GC result = %+v", res)
	}
	if st.deletes != 2 {
		t.Fatalf("server deletes after GC = %d", st.deletes)
	}
}
