package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/vector"
	"github.com/vivat-ai/vivat/internal/vindex"
)

func TestDeleteAssetPrunesVectorIndex(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	home := config.Home()
	store := assets.NewStore(home)
	a, err := store.PutBytes([]byte("img-a"), "image/png", assets.Source{Kind: "upload", Name: "a.png"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.PutBytes([]byte("img-b"), "image/png", assets.Source{Kind: "upload", Name: "b.png"})
	if err != nil {
		t.Fatal(err)
	}
	ix := vector.New(embed.DefaultModel, 128)
	v := make([]float32, 128)
	v[0] = 1
	ix.Upsert([]vector.Record{
		{ID: "asset:" + a.ID + ":image", Kind: vindex.KindImage, AssetID: a.ID, Vector: v},
		{ID: "asset:" + b.ID + ":image", Kind: vindex.KindImage, AssetID: b.ID, Vector: v},
		{ID: "frame:" + a.ID + ":1500", Kind: vindex.KindFrame, AssetID: a.ID, Parent: a.ID, AtSec: 1.5, Vector: v},
	})
	if err := ix.Save(vindex.IndexPath(home)); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/assets/"+a.ID, nil)
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"indexRecordsRemoved":2`) {
		t.Fatalf("delete payload should report pruned index records: %s", rec.Body.String())
	}
	info, err := vindex.Inspect(home)
	if err != nil {
		t.Fatal(err)
	}
	if info.Records != 1 || info.Kinds[vindex.KindImage] != 1 || info.Kinds[vindex.KindFrame] != 0 {
		t.Fatalf("index after delete = %+v", info)
	}
	loaded, err := vector.Load(vindex.IndexPath(home), embed.DefaultModel, 128)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Records) != 1 || loaded.Records[0].AssetID != b.ID {
		t.Fatalf("remaining records = %+v", loaded.Records)
	}
}

func TestAssetSearchRejectsBadImageReference(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	req := httptest.NewRequest(http.MethodGet, "/api/assets/search?image=asset:asset_missing", nil)
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad image ref: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAssetFrameEndpoint(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	home := config.Home()
	store := assets.NewStore(home)
	imgData := []byte("fake-png-bytes-for-frame-preview")
	img, err := store.PutBytes(imgData, "image/png", assets.Source{Kind: "upload", Name: "pic.png"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/assets/"+img.ID+"/frame?at=1.5&max_edge=320", nil)
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != string(imgData) {
		t.Fatalf("image frame endpoint: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	txt, err := store.PutBytes([]byte("plain text"), "text/plain", assets.Source{Kind: "upload", Name: "note.txt"})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/assets/"+txt.ID+"/frame", nil)
	req.Host = "127.0.0.1:11616"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-media frame endpoint: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/assets/"+img.ID+"/frame?at=-1", nil)
	req.Host = "127.0.0.1:11616"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("negative at: %d %s", rec.Code, rec.Body.String())
	}
}
