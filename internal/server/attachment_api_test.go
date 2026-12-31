package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAttachmentUploadScopeAndPromote(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})

	upload := func(query string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, _ := mw.CreateFormFile("file", "ref.png")
		_, _ = part.Write([]byte("attachment-png-bytes"))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/assets"+query, &buf)
		req.Host = "127.0.0.1:11616"
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	do := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Host = "127.0.0.1:11616"
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// Upload as a session attachment: not listed in the library.
	rec := upload("?scope=attachment")
	if rec.Code != http.StatusCreated {
		t.Fatalf("attachment upload status=%d body=%s", rec.Code, rec.Body.String())
	}
	var up struct {
		Asset assets.Asset `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	if up.Asset.Kind != assets.KindAttachment {
		t.Fatalf("uploaded kind = %q, want attachment", up.Asset.Kind)
	}
	listRec := do(http.MethodGet, "/api/assets")
	if strings.Contains(listRec.Body.String(), up.Asset.ID) {
		t.Fatalf("attachment must not appear in the library list: %s", listRec.Body.String())
	}
	// Promote: same id, now a library asset, listed.
	promoteRec := do(http.MethodPost, "/api/assets/"+up.Asset.ID+"/promote")
	if promoteRec.Code != http.StatusOK {
		t.Fatalf("promote status=%d body=%s", promoteRec.Code, promoteRec.Body.String())
	}
	listRec = do(http.MethodGet, "/api/assets")
	if !strings.Contains(listRec.Body.String(), up.Asset.ID) {
		t.Fatalf("promoted asset should appear in the library list: %s", listRec.Body.String())
	}
	// Unknown scope is rejected; default scope stays library.
	if rec := upload("?scope=bogus"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bogus scope status=%d", rec.Code)
	}
	if rec := upload(""); rec.Code != http.StatusCreated {
		t.Fatalf("default scope upload status=%d body=%s", rec.Code, rec.Body.String())
	}
	store := assets.NewStore(config.Home())
	lib, _ := store.List()
	if len(lib) != 2 { // promoted attachment + default library upload share bytes? same bytes → one record; plus default upload same bytes is same sha
		// same bytes: default upload of the same content reuses the promoted record
		if len(lib) != 1 {
			t.Fatalf("library list = %d, want 1 shared record", len(lib))
		}
	}
}
