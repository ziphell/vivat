package gen

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func fakeVivatFilesServer(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	uploaded := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("content-type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files":
			if err := r.ParseMultipartForm(16 << 20); err != nil {
				w.WriteHeader(400)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(400)
				return
			}
			_, _ = io.Copy(io.Discard, f)
			_ = f.Close()
			uploaded++
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"id":"file_gen_0001","object":"file","status":"ready","expires_at":"2099-01-01T00:00:00Z"}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/files/") && strings.HasSuffix(r.URL.Path, "/url"):
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "file_gen_0001", "url": "https://cdn.example.test/file_gen_0001?sig=1"})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMaterializeRefsVivatGatewayHandleVsFetchURL(t *testing.T) {
	endpoint := fakeVivatFilesServer(t)
	cfg := &config.Config{Storage: config.Storage{Backend: "vivat", Vivat: &config.Vivat{BaseURL: endpoint.URL, APIKey: "sk-vm-testkey"}}}

	// Through the vivat-api gateway: the reference becomes a stable handle the
	// gateway resolves per protocol.
	t.Setenv("VIVAT_HOME", t.TempDir())
	up, err := materialize.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Videos: []protocol.MediaReference{{Kind: "video", MIMEType: "video/mp4", DataURL: EncodeDataURL("video/mp4", []byte("clip-bytes"))}}}
	if err := materializeRefs(context.Background(), up, &req, true); err != nil {
		t.Fatal(err)
	}
	if req.Videos[0].URL != "vivat_file://file_gen_0001" || req.Videos[0].DataURL != "" {
		t.Fatalf("gateway provider ref = %+v", req.Videos[0])
	}

	// Official Files API storage must never be used for a direct/third-party
	// provider (no public URLs for temporary transit files): the guard rejects
	// routing a vivat uploader to a direct provider.
	t.Setenv("VIVAT_HOME", t.TempDir())
	up2, err := materialize.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req2 := Request{Videos: []protocol.MediaReference{{Kind: "video", MIMEType: "video/mp4", DataURL: EncodeDataURL("video/mp4", []byte("clip-bytes"))}}}
	if err := materializeRefs(context.Background(), up2, &req2, false); err == nil || !strings.Contains(err.Error(), "official Files API storage cannot be used for third-party direct providers") {
		t.Fatalf("vivat uploader for direct provider err = %v", err)
	}
}

func TestVivatGatewayAcceptsFileRefOnlyForMatchingHost(t *testing.T) {
	if !vivatGatewayAcceptsFileRef("https://api.vivat-ai.com", "https://api.vivat-ai.com") {
		t.Fatal("same host should accept vivat_file handles")
	}
	if !vivatGatewayAcceptsFileRef("https://API.vivat-ai.com/v1", "https://api.vivat-ai.com/") {
		t.Fatal("scheme/host comparison should be case-insensitive and path-agnostic")
	}
	if vivatGatewayAcceptsFileRef("https://third.party.example", "https://api.vivat-ai.com") {
		t.Fatal("a different host must not receive vivat_file handles")
	}
	if vivatGatewayAcceptsFileRef("http://api.vivat-ai.com", "https://api.vivat-ai.com") {
		t.Fatal("different scheme must not be treated as the gateway")
	}
	if vivatGatewayAcceptsFileRef("https://api.vivat-ai.com", "") {
		t.Fatal("empty storage base must not accept handles")
	}
}
