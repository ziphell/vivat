package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/update"
	"github.com/vivat-ai/vivat/internal/version"
)

func newUpdateTestServer(t *testing.T, version string, assetSHA string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/update/next.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(update.Manifest{
			Channel: update.ChannelNext,
			Version: version,
			Notes:   "notes for " + version,
			Assets: map[string]update.Asset{
				update.CurrentPlatformKey(): {URL: "/v/vivat", SHA256: assetSHA, Size: 4},
			},
		})
	})
	mux.HandleFunc("/update/stable.json", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestUpdateCheckJSON(t *testing.T) {
	sum := sha256.Sum256([]byte("bin!"))
	srv := newUpdateTestServer(t, "9.9.9", hex.EncodeToString(sum[:]))

	var out, errb bytes.Buffer
	code := run([]string{"update", "--check", "--channel", "next", "--base-url", srv.URL, "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	var payload struct {
		Format    string `json:"format"`
		Current   string `json:"current"`
		Channel   string `json:"channel"`
		Latest    string `json:"latest"`
		Available bool   `json:"available"`
		Updated   bool   `json:"updated"`
		Asset     struct {
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-update@1" || payload.Channel != "next" || payload.Latest != "9.9.9" || !payload.Available || payload.Updated {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Asset.SHA256 != hex.EncodeToString(sum[:]) || !strings.HasSuffix(payload.Asset.URL, "/v/vivat") {
		t.Fatalf("asset = %+v", payload.Asset)
	}
}

func TestUpdateCheckTextAndUpToDate(t *testing.T) {
	sum := sha256.Sum256([]byte("bin!"))
	srv := newUpdateTestServer(t, "9.9.9", hex.EncodeToString(sum[:]))

	var out, errb bytes.Buffer
	if code := run([]string{"update", "--check", "--channel", "next", "--base-url", srv.URL}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "update available") || !strings.Contains(out.String(), "9.9.9") {
		t.Fatalf("text = %s", out.String())
	}

	// The running version in tests is 0.1.0-dev; a manifest at the same version is up to date.
	same := newUpdateTestServer(t, version.Version, hex.EncodeToString(sum[:]))
	out.Reset()
	errb.Reset()
	if code := run([]string{"update", "--channel", "next", "--base-url", same.URL}, &out, &errb); code != ExitOK {
		t.Fatalf("up-to-date exit = %d, stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "up to date") {
		t.Fatalf("text = %s", out.String())
	}

	// A missing stable manifest is a capability gap (exit 6).
	out.Reset()
	errb.Reset()
	if code := run([]string{"update", "--check", "--channel", "stable", "--base-url", srv.URL}, &out, &errb); code != ExitCapability {
		t.Fatalf("missing channel exit = %d (stderr %s)", code, errb.String())
	}
}
