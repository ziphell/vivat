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
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Gemini text protocol (gemini-generate-content) declares upload.flow=gemini-files:
// resumable upload (start → upload,finalize) → file.uri, then generateContent
// references it as fileData.fileUri. No object storage involved.
func TestGeminiFilesUploadForText(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const fileURI = "https://generativelanguage.googleapis.com/v1beta/files/abc123"
	var mu sync.Mutex
	var startCalls int
	var apiKey, protoHeader, cmdHeader, contentLen, contentType string
	var putBytes []byte
	var putCmd, putOffset string
	var genBody map[string]any
	var genKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/upload/v1beta/files":
			mu.Lock()
			startCalls++
			apiKey = r.Header.Get("x-goog-api-key")
			protoHeader = r.Header.Get("X-Goog-Upload-Protocol")
			cmdHeader = r.Header.Get("X-Goog-Upload-Command")
			contentLen = r.Header.Get("X-Goog-Upload-Header-Content-Length")
			contentType = r.Header.Get("X-Goog-Upload-Header-Content-Type")
			mu.Unlock()
			w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/upload-session/1")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPut && r.URL.Path == "/upload-session/1":
			data, _ := io.ReadAll(r.Body)
			mu.Lock()
			putBytes = data
			putCmd = r.Header.Get("X-Goog-Upload-Command")
			putOffset = r.Header.Get("X-Goog-Upload-Offset")
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"file":{"name":"files/abc123","uri":"` + fileURI + `","mimeType":"image/png","state":"ACTIVE"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1beta/models/gemini-2.5-flash:generateContent":
			mu.Lock()
			genKey = r.Header.Get("x-goog-api-key")
			mu.Unlock()
			_ = json.NewDecoder(r.Body).Decode(&genBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"a green square"}]}}],"usageMetadata":{"totalTokenCount":42}}`))
		default:
			t.Logf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"gem": {Protocol: "gemini-generate-content", APIKey: "g-key", BaseURL: srv.URL, Models: []string{"gemini-2.5-flash"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func(dry bool) Request {
		return Request{
			Capability: protocol.CapabilityText,
			ProviderID: "gem",
			Model:      "gemini-2.5-flash",
			Prompt:     "describe this image",
			DryRun:     dry,
			Timeout:    20 * time.Second,
			Images: []protocol.MediaReference{{
				Kind: "image", MIMEType: "image/png", Name: "ref.png",
				DataURL: EncodeDataURL("image/png", pngBytes),
			}},
		}
	}

	dryRes, err := Run(context.Background(), cfg, newReq(true))
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.Plan.MediaTransports["image"] != protocol.MediaTransportUpload {
		t.Fatalf("transports = %v", dryRes.Plan.MediaTransports)
	}
	if joined := strings.Join(dryRes.Plan.Notes, " | "); !strings.Contains(joined, "gemini-files") {
		t.Fatalf("dry-run notes = %v", dryRes.Plan.Notes)
	}
	if startCalls != 0 {
		t.Fatalf("dry-run started %d uploads", startCalls)
	}

	res, err := Run(context.Background(), cfg, newReq(false))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "text" {
		t.Fatalf("result = %+v", res)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || strings.TrimSpace(string(data)) != "a green square" {
		t.Fatalf("text asset = %q (%v)", string(data), err)
	}
	mu.Lock()
	sc, key, proto, cmd, clen, ctype := startCalls, apiKey, protoHeader, cmdHeader, contentLen, contentType
	pb, pcmd, poff := string(putBytes), putCmd, putOffset
	body, gkey := genBody, genKey
	mu.Unlock()
	if sc != 1 || key != "g-key" || proto != "resumable" || cmd != "start" || ctype != "image/png" || clen == "" {
		t.Fatalf("start: calls=%d key=%q proto=%q cmd=%q ct=%q len=%q", sc, key, proto, cmd, ctype, clen)
	}
	if pb != string(pngBytes) || pcmd != "upload, finalize" || poff != "0" {
		t.Fatalf("upload bytes: len=%d cmd=%q offset=%q", len(pb), pcmd, poff)
	}
	if gkey != "g-key" {
		t.Fatalf("generateContent key = %q", gkey)
	}
	contents, _ := body["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("contents = %v", body["contents"])
	}
	msg, _ := contents[0].(map[string]any)
	parts, _ := msg["parts"].([]any)
	var fileURIUsed string
	hasInline := false
	hasText := false
	for _, raw := range parts {
		p, _ := raw.(map[string]any)
		if fd, ok := p["fileData"].(map[string]any); ok {
			fileURIUsed, _ = fd["fileUri"].(string)
			if fd["mimeType"] != "image/png" {
				t.Fatalf("fileData mime = %v", fd["mimeType"])
			}
		}
		if _, ok := p["inlineData"]; ok {
			hasInline = true
		}
		if p["text"] == "describe this image" {
			hasText = true
		}
	}
	if fileURIUsed != fileURI || hasInline || !hasText {
		t.Fatalf("generateContent parts = %v (fileUri=%q inline=%v text=%v)", body, fileURIUsed, hasInline, hasText)
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("generateContent leaked a data URL: %s", bodyStr)
	}

	// same credential + same asset → the file.uri is cached, no second upload
	res2, err := Run(context.Background(), cfg, newReq(false))
	if err != nil || res2.Status != protocol.StatusSucceeded {
		t.Fatalf("second run: %v %+v", err, res2)
	}
	if startCalls != 1 {
		t.Fatalf("second run started %d uploads, want 1 (cache hit)", startCalls)
	}
}

// volcengine-ark-responses (Doubao multimodal understanding, Responses API)
// declares a native upload: POST /api/v3/files (multipart purpose=user_data +
// file) → response.id, referenced as input_image/input_video file_id.
func TestArkResponsesNativeUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const fileID = "file-20251219-xyz"
	var mu sync.Mutex
	var uploadCalls int
	var purpose, upName, preModel string
	var upBytes []byte
	var respBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, hdr, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			purpose = r.FormValue("purpose")
			upName = hdr.Filename
			preModel = r.FormValue("preprocess_configs[video][model]")
			upBytes = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + fileID + `","purpose":"user_data","status":"processing","filename":"ref.png","bytes":123}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/responses":
			_ = json.NewDecoder(r.Body).Decode(&respBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"resp_1","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"a red square"}]}],"usage":{"total_tokens":12}}`))
		default:
			t.Logf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-responses", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-1-6-vision"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func() Request {
		return Request{
			Capability: protocol.CapabilityText,
			ProviderID: "ark",
			Model:      "doubao-seed-1-6-vision",
			Prompt:     "what is this?",
			Timeout:    20 * time.Second,
			Images: []protocol.MediaReference{{
				Kind: "image", MIMEType: "image/png", Name: "ref.png",
				DataURL: EncodeDataURL("image/png", pngBytes),
			}},
		}
	}
	res, err := Run(context.Background(), cfg, newReq())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "text" {
		t.Fatalf("result = %+v", res)
	}
	store := assets.NewStore(config.Home())
	if data, err := store.Read(res.Assets[0].ID); err != nil || strings.TrimSpace(string(data)) != "a red square" {
		t.Fatalf("text asset = %q (%v)", string(data), err)
	}
	mu.Lock()
	calls, p, n, ub, pm := uploadCalls, purpose, upName, string(upBytes), preModel
	body := respBody
	mu.Unlock()
	if calls != 1 || p != "user_data" || n != "ref.png" || ub != string(pngBytes) {
		t.Fatalf("upload: calls=%d purpose=%q name=%q bytes=%d", calls, p, n, len(ub))
	}
	if pm != "" {
		t.Fatalf("image upload must not send preprocess_configs[video][model], got %q", pm)
	}
	if body["model"] != "doubao-seed-1-6-vision" || body["stream"] != false {
		t.Fatalf("responses body = %v", body)
	}
	input, _ := body["input"].([]any)
	if len(input) != 1 {
		t.Fatalf("input = %v", body["input"])
	}
	msg, _ := input[0].(map[string]any)
	content, _ := msg["content"].([]any)
	haveText, haveFile := false, ""
	for _, raw := range content {
		c, _ := raw.(map[string]any)
		switch c["type"] {
		case "input_text":
			if c["text"] == "what is this?" {
				haveText = true
			}
		case "input_image":
			if id, ok := c["file_id"].(string); ok {
				haveFile = id
			}
		}
	}
	if !haveText || haveFile != fileID {
		t.Fatalf("responses content = %v (want input_text + input_image.file_id=%s)", content, fileID)
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:image") {
		t.Fatalf("responses body leaked a data URL: %s", bodyStr)
	}

	// second run reuses the cached file id
	if _, err := Run(context.Background(), cfg, newReq()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if uploadCalls != 1 {
		t.Fatalf("second run uploaded again (%d uploads)", uploadCalls)
	}
}

// Ark audio understanding: Files API upload (purpose=user_data) → input_audio
// with file_id (Responses API), per the Ark audio-understanding doc. Without an
// upload it falls back to input_audio.audio_url (data URL / public URL ≤ 25MB).
func TestArkResponsesAudioUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const fileID = "file-audio-20251220"
	mp3 := []byte("ID3fake-mp3-bytes-0123456789")
	var mu sync.Mutex
	var uploadCalls int
	var purpose, upName string
	var upBytes []byte
	var respBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, hdr, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			purpose = r.FormValue("purpose")
			upName = hdr.Filename
			upBytes = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + fileID + `","purpose":"user_data","status":"processing","filename":"clip.mp3"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/responses":
			_ = json.NewDecoder(r.Body).Decode(&respBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"resp_audio","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"transcript done"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-responses", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-2-2-turbo-261215"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func() Request {
		return Request{
			Capability: protocol.CapabilityText,
			ProviderID: "ark",
			Model:      "doubao-seed-2-2-turbo-261215",
			Prompt:     "transcribe this",
			Timeout:    20 * time.Second,
			Audios: []protocol.MediaReference{{
				Kind: "audio", MIMEType: "audio/mpeg", Name: "clip.mp3",
				DataURL: EncodeDataURL("audio/mpeg", mp3),
			}},
		}
	}
	res, err := Run(context.Background(), cfg, newReq())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || res.Text != "transcript done" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, p, n, ub := uploadCalls, purpose, upName, string(upBytes)
	body := respBody
	mu.Unlock()
	if calls != 1 || p != "user_data" || n != "clip.mp3" || ub != string(mp3) {
		t.Fatalf("upload: calls=%d purpose=%q name=%q bytes=%d", calls, p, n, len(ub))
	}
	input, _ := body["input"].([]any)
	msg, _ := input[0].(map[string]any)
	content, _ := msg["content"].([]any)
	haveText, audioID := false, ""
	for _, raw := range content {
		c, _ := raw.(map[string]any)
		switch c["type"] {
		case "input_text":
			if c["text"] == "transcribe this" {
				haveText = true
			}
		case "input_audio":
			if id, ok := c["file_id"].(string); ok {
				audioID = id
			}
		}
	}
	if !haveText || audioID != fileID {
		t.Fatalf("responses content = %v (want input_text + input_audio.file_id=%s)", content, fileID)
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:audio") {
		t.Fatalf("responses body leaked an audio data URL: %s", bodyStr)
	}
	// second run reuses the cached file id
	if _, err := Run(context.Background(), cfg, newReq()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if uploadCalls != 1 {
		t.Fatalf("second run uploaded again (%d uploads)", uploadCalls)
	}
}

// Ark video understanding: Files API upload (purpose=user_data) must carry
// preprocess_configs[video][model] (a video-capable model id) and the
// Responses content references input_video.file_id.
func TestArkResponsesVideoUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const fileID = "file-video-20251220"
	mp4 := []byte("\x00\x00\x00ftypmp42fake-video-bytes")
	var mu sync.Mutex
	var uploadCalls int
	var purpose, upName, preModel string
	var upBytes []byte
	var respBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/files":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			f, hdr, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "no file: "+err.Error(), 400)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			uploadCalls++
			purpose = r.FormValue("purpose")
			upName = hdr.Filename
			preModel = r.FormValue("preprocess_configs[video][model]")
			upBytes = data
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + fileID + `","purpose":"user_data","status":"processing","filename":"clip.mp4"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/responses":
			_ = json.NewDecoder(r.Body).Decode(&respBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"a cat jumps"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-responses", APIKey: "ark-key", BaseURL: srv.URL, Models: []string{"doubao-seed-2-2-turbo-261215"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	newReq := func() Request {
		return Request{
			Capability: protocol.CapabilityText,
			ProviderID: "ark",
			Model:      "doubao-seed-2-2-turbo-261215",
			Prompt:     "what happens in the video?",
			Timeout:    20 * time.Second,
			Videos: []protocol.MediaReference{{
				Kind: "video", MIMEType: "video/mp4", Name: "clip.mp4",
				DataURL: EncodeDataURL("video/mp4", mp4),
			}},
		}
	}
	res, err := Run(context.Background(), cfg, newReq())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || res.Text != "a cat jumps" {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	calls, p, n, ub, pm := uploadCalls, purpose, upName, string(upBytes), preModel
	body := respBody
	mu.Unlock()
	if calls != 1 || p != "user_data" || n != "clip.mp4" || ub != string(mp4) {
		t.Fatalf("upload: calls=%d purpose=%q name=%q bytes=%d", calls, p, n, len(ub))
	}
	if pm != "doubao-seed-2-2-turbo-261215" {
		t.Fatalf("video upload preprocess model = %q, want the request model", pm)
	}
	input, _ := body["input"].([]any)
	msg, _ := input[0].(map[string]any)
	content, _ := msg["content"].([]any)
	videoID, haveText := "", false
	for _, raw := range content {
		c, _ := raw.(map[string]any)
		switch c["type"] {
		case "input_text":
			if c["text"] == "what happens in the video?" {
				haveText = true
			}
		case "input_video":
			if id, ok := c["file_id"].(string); ok {
				videoID = id
			}
		}
	}
	if !haveText || videoID != fileID {
		t.Fatalf("responses content = %v (want input_text + input_video.file_id=%s)", content, fileID)
	}
	if bodyStr, _ := json.Marshal(body); strings.Contains(string(bodyStr), "data:video") {
		t.Fatalf("responses body leaked a video data URL: %s", bodyStr)
	}
	// second run reuses the cached file id and does not upload again
	if _, err := Run(context.Background(), cfg, newReq()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if uploadCalls != 1 {
		t.Fatalf("second run uploaded again (%d uploads)", uploadCalls)
	}
}
