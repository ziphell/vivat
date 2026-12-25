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
	"strings"
	"testing"
)

func explicitIndexTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Indexing is explicit: uploading an asset must not start an embedding-index
// task, and POST /api/embed/index is the explicit trigger (refused with an
// install hint while the model is missing).
func TestUploadDoesNotAutoIndexAndEmbedIndexIsExplicit(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := New()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "blue.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(explicitIndexTestPNG(t)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/assets", &body)
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	req.Host = "127.0.0.1:11616"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("tasks: %d %s", rec.Code, rec.Body.String())
	}
	var tasks struct {
		Tasks []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("tasks json: %v (%s)", err, rec.Body.String())
	}
	for _, task := range tasks.Tasks {
		if task["kind"] == "index" {
			t.Fatalf("upload must not auto-start an index task: %v", task)
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/api/embed/index", nil)
	req.Host = "127.0.0.1:11616"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("embed index GET: %d %s", rec.Code, rec.Body.String())
	}
	var info struct {
		Available bool `json:"available"`
		Running   bool `json:"running"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("embed index json: %v", err)
	}
	if info.Available || info.Running {
		t.Fatalf("embed index should be unavailable and idle without a model: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/embed/index", nil)
	req.Host = "127.0.0.1:11616"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "vivat embed install") {
		t.Fatalf("explicit index start without model: %d %s", rec.Code, rec.Body.String())
	}
}
