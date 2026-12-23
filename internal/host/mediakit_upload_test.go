package host

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestMediaKitUploadTicketAndPut(t *testing.T) {
	payload := []byte("\x89PNG\r\n\x1a\nmediakit-local-upload")
	var mu sync.Mutex
	var ticketCalls, putCalls int
	var gotAuth string
	var gotCustomHeader, gotContentType string
	var gotBytes []byte
	returnedFileID := "GXM3-file-1"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tools-sync/request-media-upload-url":
			mu.Lock()
			ticketCalls++
			gotAuth = r.Header.Get("Authorization")
			mu.Unlock()
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"task_id":"t1","task_type":"request-media-upload-url","result":{"file_id":"` + returnedFileID + `","method":"PUT","upload_headers":[{"key":"X-Mk-Token","value":"ok"},{"key":"Content-Type","value":"image/png"}],"upload_url":"http://` + r.Host + `/put/abc"},"request_id":"r1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put/abc":
			mu.Lock()
			putCalls++
			gotCustomHeader = r.Header.Get("X-Mk-Token")
			gotContentType = r.Header.Get("Content-Type")
			mu.Unlock()
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			gotBytes = data
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	h := New()
	p := Provider{ID: "mk", BaseURL: srv.URL, APIKey: "mk-key"}
	ref := protocol.MediaReference{Kind: "image", MIMEType: "image/png", Name: "photo.png", DataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(payload)}
	id, err := h.mediakitUpload(context.Background(), p, ref)
	if err != nil {
		t.Fatalf("mediakitUpload: %v", err)
	}
	if id != "mediakit://"+returnedFileID {
		t.Fatalf("upload id = %q", id)
	}
	mu.Lock()
	defer mu.Unlock()
	if ticketCalls != 1 || putCalls != 1 {
		t.Fatalf("calls ticket=%d put=%d", ticketCalls, putCalls)
	}
	if gotAuth != "Bearer mk-key" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotCustomHeader != "ok" || gotContentType != "image/png" {
		t.Fatalf("PUT headers token=%q contentType=%q", gotCustomHeader, gotContentType)
	}
	if string(gotBytes) != string(payload) {
		t.Fatalf("PUT bytes mismatch: %d bytes", len(gotBytes))
	}
}

func TestMediaKitUploadErrorsAndPrefixedFileID(t *testing.T) {
	h := New()
	ticketErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":false,"request_id":"r","error":{"code":"AuthenticationFailed","message":"The API Key provided is invalid or has expired.","type":"Unauthorized"}}`))
	}))
	defer ticketErr.Close()
	if _, err := h.mediakitUpload(context.Background(), Provider{BaseURL: ticketErr.URL, APIKey: "bad"}, protocol.MediaReference{Kind: "image", MIMEType: "image/png", DataURL: "data:image/png;base64,AAAA"}); err == nil || !strings.Contains(err.Error(), "The API Key provided is invalid") {
		t.Fatalf("ticket error = %v", err)
	}

	prefixed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"result":{"file_id":"mediakit://already-prefixed","method":"PUT","upload_headers":[],"upload_url":"http://` + r.Host + `/put/ok"}}`))
			return
		}
		if r.URL.Path == "/put/ok" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Error(w, "put failed", http.StatusInternalServerError)
	}))
	defer prefixed.Close()
	id, err := h.mediakitUpload(context.Background(), Provider{BaseURL: prefixed.URL, APIKey: "k"}, protocol.MediaReference{Kind: "image", DataURL: "data:image/png;base64,AAAA"})
	if err != nil || id != "mediakit://already-prefixed" {
		t.Fatalf("prefixed id = %q err = %v", id, err)
	}
}
