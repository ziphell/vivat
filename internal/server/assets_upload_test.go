package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func multipartBody(t *testing.T, files map[string][]byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, data := range files {
		part, err := mw.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, mw.FormDataContentType()
}

func TestAssetUploadMultipart(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	pngData := pngBytes(t)
	body, ct := multipartBody(t, map[string][]byte{"green.png": pngData})

	req := httptest.NewRequest(http.MethodPost, "/api/assets", body)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		OK    bool `json:"ok"`
		Count int  `json:"count"`
		Asset struct {
			ID        string `json:"id"`
			MediaType string `json:"mediaType"`
			Mime      string `json:"mime"`
			Size      int64  `json:"size"`
			Source    struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"source"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, rec.Body.String())
	}
	if !payload.OK || payload.Count != 1 || payload.Asset.MediaType != "image" || payload.Asset.Mime != "image/png" {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Asset.Source.Kind != "upload" || payload.Asset.Source.Name != "green.png" {
		t.Fatalf("source = %+v", payload.Asset.Source)
	}
	if payload.Asset.Size != int64(len(pngData)) {
		t.Fatalf("size = %d, want %d", payload.Asset.Size, len(pngData))
	}

	// the blob is readable back byte-for-byte
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/"+payload.Asset.ID+"/blob", nil))
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngData) {
		t.Fatalf("blob: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	// re-uploading the same bytes dedupes to the same asset id
	body2, ct2 := multipartBody(t, map[string][]byte{"copy.png": pngData})
	req = httptest.NewRequest(http.MethodPost, "/api/assets", body2)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", ct2)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"id":"`+payload.Asset.ID+`"`) {
		t.Fatalf("dedupe upload: %d %s", rec.Code, rec.Body.String())
	}
	// the asset shows up in the list
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets", nil))
	if !strings.Contains(rec.Body.String(), payload.Asset.ID) {
		t.Fatalf("list missing uploaded asset: %s", rec.Body.String())
	}
}

func TestAssetUploadLocalPathAndErrors(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()
	dir := t.TempDir()
	file := filepath.Join(dir, "clip.mp4")
	content := append([]byte{0, 0, 0, 0x18}, []byte("ftypisom")...)
	content = append(content, make([]byte, 64)...)
	if err := os.WriteFile(file, content, 0o644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"path": file})
	req := httptest.NewRequest(http.MethodPost, "/api/assets", bytes.NewReader(body))
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"mime":"video/mp4"`) {
		t.Fatalf("path import: %d %s", rec.Code, rec.Body.String())
	}

	// directory → 400
	body, _ = json.Marshal(map[string]any{"path": dir})
	req = httptest.NewRequest(http.MethodPost, "/api/assets", bytes.NewReader(body))
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("directory: %d %s", rec.Code, rec.Body.String())
	}

	// multipart without a file → 400
	body2, ct2 := multipartBody(t, map[string][]byte{})
	req = httptest.NewRequest(http.MethodPost, "/api/assets", body2)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", ct2)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty multipart: %d %s", rec.Code, rec.Body.String())
	}

	// unsupported content type → 415
	req = httptest.NewRequest(http.MethodPost, "/api/assets", strings.NewReader("raw"))
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported type: %d", rec.Code)
	}
}

func TestAssetUploadNeedsTokenWhenAuthEnabled(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{Token: "tok-0123456789abcdef"})
	body, ct := multipartBody(t, map[string][]byte{"a.png": pngBytes(t)})
	req := httptest.NewRequest(http.MethodPost, "/api/assets", body)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload without token: %d", rec.Code)
	}
}
