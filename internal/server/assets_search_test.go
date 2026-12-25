package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAssetsAPISearchCategoryPaging(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	store := assets.NewStore(config.Home())
	cat, err := store.PutBytes([]byte("img-cat"), "image/png", assets.Source{Kind: "upload", Name: "cat.png"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutBytes([]byte("img-dog"), "image/png", assets.Source{Kind: "upload", Name: "dog.png"}); err != nil {
		t.Fatal(err)
	}
	notes, err := store.PutBytes([]byte("notes"), "text/plain", assets.Source{Kind: "generate", Provider: "td", Model: "seedream", JobID: "job_1"})
	if err != nil {
		t.Fatal(err)
	}

	get := func(url string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Host = "127.0.0.1:11616"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("GET %s: HTTP %d invalid JSON: %v (%s)", url, rec.Code, err, rec.Body.String())
		}
		return rec.Code, payload
	}

	// No params: existing shape still holds (assets + count), plus the new totals.
	code, all := get("/api/assets")
	if code != http.StatusOK || all["count"].(float64) != 3 || all["total"].(float64) != 3 {
		t.Fatalf("GET /api/assets: code=%d payload=%v", code, all)
	}
	cats, _ := all["categories"].(map[string]any)
	if cats["image"].(float64) != 2 || cats["text"].(float64) != 1 {
		t.Fatalf("categories = %v", cats)
	}

	// Keyword q=dog -> one image; also verify `search` alias and `type` alias.
	code, res := get("/api/assets?q=dog")
	if code != http.StatusOK || res["total"].(float64) != 1 {
		t.Fatalf("q=dog: code=%d payload=%v", code, res)
	}
	if got := res["assets"].([]any)[0].(map[string]any)["id"]; got != cat.ID && got == "" {
		t.Fatalf("q=dog returned unexpected asset %v", got)
	}
	if _, r2 := get("/api/assets?search=seedream"); r2["total"].(float64) != 1 {
		t.Fatalf("search=seedream: %v", r2)
	}
	if _, r3 := get("/api/assets?category=text"); r3["total"].(float64) != 1 {
		t.Fatalf("category=text: %v", r3)
	}
	if _, r4 := get("/api/assets?kind=generate"); r4["total"].(float64) != 1 || r4["assets"].([]any)[0].(map[string]any)["id"] != notes.ID {
		t.Fatalf("kind=generate: %v", r4)
	}

	// Paging: limit=2 then offset=2.
	_, p1 := get("/api/assets?limit=2&offset=0")
	if p1["count"].(float64) != 2 || p1["total"].(float64) != 3 || p1["hasMore"] != true {
		t.Fatalf("page1 = %v", p1)
	}
	_, p2 := get("/api/assets?limit=2&offset=2")
	if p2["count"].(float64) != 1 || p2["hasMore"] != false {
		t.Fatalf("page2 = %v", p2)
	}

	// Invalid params -> 400.
	if code, _ := get("/api/assets?type=gif"); code != http.StatusBadRequest {
		t.Fatalf("type=gif code=%d, want 400", code)
	}
	if code, _ := get("/api/assets?limit=abc"); code != http.StatusBadRequest {
		t.Fatalf("limit=abc code=%d, want 400", code)
	}
	if code, _ := get("/api/assets?offset=-1"); code != http.StatusBadRequest {
		t.Fatalf("offset=-1 code=%d, want 400", code)
	}
}

func TestAssetsAPISemanticSearchErrors(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	get := func(url string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.Host = "127.0.0.1:11616"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	// Missing query -> 400.
	if rec := get("/api/assets/search"); rec.Code != http.StatusBadRequest {
		t.Fatalf("search without q: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// No index built -> 409 with the build hint (no embedding call happens).
	rec := get("/api/assets/search?q=cat")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "vivat embed index") {
		t.Fatalf("search without index: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
