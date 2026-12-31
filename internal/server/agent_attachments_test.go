package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func TestAgentRunBindsAttachmentsToSession(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	// Upload an attachment via the scope endpoint.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = part.Write([]byte("attachment-bytes"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/assets?scope=attachment", &buf)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", rec.Code, rec.Body.String())
	}
	var up struct {
		Asset assets.Asset `json:"asset"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &up)
	if up.Asset.ID == "" {
		t.Fatalf("no asset id in upload response: %s", rec.Body.String())
	}

	// Unknown attachment id → 400.
	body, _ := json.Marshal(map[string]any{"prompt": "hi", "attachments": []string{"asset:asset_missing"}})
	req2 := httptest.NewRequest(http.MethodPost, "/api/agent/run", bytes.NewReader(body))
	req2.Host = "127.0.0.1:11616"
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("unknown attachment status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// Run with the attachment: it gets bound to the (new) session before the
	// agent loop runs (the loop itself may fail without a model provider).
	body, _ = json.Marshal(map[string]any{"prompt": "hi", "attachments": []string{"asset:" + up.Asset.ID}})
	req3 := httptest.NewRequest(http.MethodPost, "/api/agent/run", bytes.NewReader(body))
	req3.Host = "127.0.0.1:11616"
	req3.Header.Set("Content-Type", "application/json")
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	store := assets.NewStore(config.Home())
	got, gerr := store.Get(up.Asset.ID)
	if gerr != nil {
		t.Fatalf("attachment missing after run: %v", gerr)
	}
	if len(got.SessionIDs) == 0 {
		t.Fatalf("attachment should be bound to the session by /api/agent/run: %+v (run status=%d body=%s)", got, rec3.Code, rec3.Body.String())
	}
}
