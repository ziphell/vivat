package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func mcpPost(t *testing.T, srv *Server, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Host = "127.0.0.1:11616"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func mcpToolCall(t *testing.T, srv *Server, token, name string, args map[string]any) (string, bool) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	rec := mcpPost(t, srv, token, string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("tools/call %s status=%d body=%s", name, rec.Code, rec.Body.String())
	}
	var rpc struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil {
		t.Fatalf("decode rpc: %v body=%s", err, rec.Body.String())
	}
	if len(rpc.Result.Content) == 0 {
		t.Fatalf("tools/call %s returned no content: %s", name, rec.Body.String())
	}
	return rpc.Result.Content[0].Text, rpc.Result.IsError
}

func TestStreamableHTTPMCPAndOneTimeUpload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	p, err := project.CreateNamed("nasproj", project.CreateOptions{Width: 640, Height: 360, FPS: 24})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// /mcp requires the daemon token.
	if rec := mcpPost(t, srv, "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /mcp status=%d", rec.Code)
	}
	// initialize answers serverInfo; the endpoint is stateless (2026-07-28:
	// no protocol session, so no Mcp-Session-Id header); GET is refused.
	rec := mcpPost(t, srv, token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if rec.Code != http.StatusOK || rec.Header().Get("Mcp-Session-Id") != "" || !strings.Contains(rec.Body.String(), `"serverInfo"`) {
		t.Fatalf("initialize status=%d hdr=%q body=%s", rec.Code, rec.Header().Get("Mcp-Session-Id"), rec.Body.String())
	}
	getReq := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	getReq.Host = "127.0.0.1:11616"
	getReq.Header.Set("Authorization", "Bearer "+token)
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp status=%d", getRec.Code)
	}

	// upload_hint returns a one-time URL + curl hint for a project upload.
	text, isErr := mcpToolCall(t, srv, token, "vivat_asset", map[string]any{
		"action": "upload_hint", "scope": "project", "project": "nasproj", "filename": "clip.mp4",
	})
	if isErr {
		t.Fatalf("upload_hint error: %s", text)
	}
	var hintPayload struct {
		OK     bool `json:"ok"`
		Upload struct {
			URL    string `json:"url"`
			Hint   string `json:"hint"`
			Field  string `json:"field"`
			Scope  string `json:"scope"`
			OneOff bool   `json:"one_time"`
		} `json:"upload"`
	}
	if err := json.Unmarshal([]byte(text), &hintPayload); err != nil {
		t.Fatalf("decode hint: %v (%s)", err, text)
	}
	urlPath := strings.TrimPrefix(hintPayload.Upload.URL, "http://127.0.0.1:11616")
	if hintPayload.Upload.Scope != "project" || !strings.HasPrefix(urlPath, "/api/uploads/") || !strings.Contains(hintPayload.Upload.Hint, "curl -sS -F") {
		t.Fatalf("unexpected upload hint: %+v", hintPayload.Upload)
	}

	// Agent uploads with its own shell: POST multipart to the ticket URL WITHOUT
	// the bearer token (the ticket is the authorization).
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "clip.mp4")
	_, _ = part.Write([]byte("fake-video-bytes"))
	_ = mw.Close()
	upReq := httptest.NewRequest(http.MethodPost, urlPath, &buf)
	upReq.Host = "127.0.0.1:11616"
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upRec := httptest.NewRecorder()
	srv.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("ticket upload status=%d body=%s", upRec.Code, upRec.Body.String())
	}
	var up struct {
		OK    bool   `json:"ok"`
		Asset string `json:"asset"`
		Ref   string `json:"ref"`
		Kind  string `json:"kind"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &up)
	if !up.OK || !strings.HasPrefix(up.Ref, "asset:asset_") || up.Kind != "project" {
		t.Fatalf("upload response = %+v", up)
	}
	// It landed as project media (kind=project, owned by the project), hidden
	// from the library list.
	store := assets.NewStore(config.Home())
	stored, gerr := store.Get(up.Asset)
	if gerr != nil || stored.Kind != assets.KindProject || len(stored.ProjectIDs) != 1 || stored.ProjectIDs[0] != p.ID() {
		t.Fatalf("stored asset = %+v, %v", stored, gerr)
	}
	if lib, _ := store.List(); len(lib) != 0 {
		t.Fatalf("project upload should not enter the library list: %+v", lib)
	}
	if media, _ := p.ListMedia(); len(media) != 1 || media[0].ID != up.Asset {
		t.Fatalf("project media list = %+v", media)
	}

	// The ticket is one-time: replaying it fails.
	replay := httptest.NewRequest(http.MethodPost, urlPath, bytes.NewReader(buf.Bytes()))
	replay.Host = "127.0.0.1:11616"
	replay.Header.Set("Content-Type", mw.FormDataContentType())
	replayRec := httptest.NewRecorder()
	srv.ServeHTTP(replayRec, replay)
	if replayRec.Code != http.StatusNotFound {
		t.Fatalf("replayed ticket status=%d body=%s", replayRec.Code, replayRec.Body.String())
	}

	// A remote tool call with a Windows local path that does not exist on the
	// server answers upload_required with a fresh upload hint instead of a bare
	// file-not-found error.
	text, isErr = mcpToolCall(t, srv, token, "vivat_project", map[string]any{
		"action": "media_add", "project": "nasproj", "path": `C:\Users\me\clip.mp4`,
	})
	if !isErr || !strings.Contains(text, `"upload_required"`) || !strings.Contains(text, "/api/uploads/") {
		t.Fatalf("remote media_add path should answer upload_required: isErr=%v %s", isErr, text)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_asset", map[string]any{
		"action": "add", "path": `C:\Users\me\a.png`,
	})
	if !isErr || !strings.Contains(text, `"upload_required"`) {
		t.Fatalf("remote asset add path should answer upload_required: isErr=%v %s", isErr, text)
	}
	// Other path-taking tools answer upload_required too (ask images, understand
	// refs, image/video/ocr media).
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"vivat_ask", map[string]any{"prompt": "hi", "images": []any{`C:\Users\me\x.png`}}},
		{"vivat_understand", map[string]any{"refs": []any{`C:\Users\me\x.png`}, "prompt": "hi"}},
		{"vivat_image", map[string]any{"action": "info", "media": `C:\Users\me\x.png`}},
	} {
		text, isErr := mcpToolCall(t, srv, token, tc.tool, tc.args)
		if !isErr || !strings.Contains(text, `"upload_required"`) {
			t.Fatalf("%s remote path should answer upload_required: isErr=%v %s", tc.tool, isErr, text)
		}
	}
	// A path that exists on the server (NAS path) still works directly.
	tmpFile := t.TempDir() + "/onnas.png"
	_ = writeFileForTest(tmpFile, []byte("nas-bytes"))
	if text, isErr := mcpToolCall(t, srv, token, "vivat_asset", map[string]any{"action": "add", "path": tmpFile}); isErr {
		t.Fatalf("server-local path should import: %s", text)
	}
}

func writeFileForTest(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
