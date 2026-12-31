package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/mcp"
)

type remoteHintPayload struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Next    string `json:"next"`
	Message string `json:"message"`
	Upload  struct {
		URL         string `json:"url"`
		Hint        string `json:"hint"`
		HintWindows string `json:"hint_windows"`
		Scope       string `json:"scope"`
	} `json:"upload"`
}

func decodeRemoteHint(t *testing.T, text string) remoteHintPayload {
	t.Helper()
	var p remoteHintPayload
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		t.Fatalf("decode upload_required payload: %v (%s)", err, text)
	}
	if p.Error != "upload_required" || p.Upload.URL == "" {
		t.Fatalf("expected upload_required with an upload url, got: %s", text)
	}
	return p
}

// 1x1 transparent PNG.
const tinyPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func TestStreamableHTTPMCPUploadRetryAndDownload(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})

	// initialize carries remote instructions: upload in, asset download out.
	rec := mcpPost(t, srv, token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	var initMsg struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &initMsg); err != nil {
		t.Fatalf("decode initialize: %v (%s)", err, rec.Body.String())
	}
	instr := initMsg.Result.Instructions
	if rec.Code != http.StatusOK || !strings.Contains(instr, "/api/assets/<asset_id>/blob") ||
		!strings.Contains(instr, "upload_required") || !strings.Contains(instr, "save=true") {
		t.Fatalf("initialize instructions missing: %s", rec.Body.String())
	}

	// A Windows local path on a file-taking tool answers upload_required.
	text, isErr := mcpToolCall(t, srv, token, "vivat_image", map[string]any{"action": "info", "media": `C:\Users\me\tiny.png`})
	if !isErr {
		t.Fatalf("expected upload_required, got: %s", text)
	}
	hint := decodeRemoteHint(t, text)
	if !strings.Contains(hint.Upload.Hint, "tiny.png") || strings.Contains(hint.Upload.Hint, "Users") {
		t.Fatalf("hint should use the file's base name, got: %s", hint.Upload.Hint)
	}
	if !strings.Contains(hint.Upload.HintWindows, "curl.exe") {
		t.Fatalf("hint_windows should use curl.exe: %s", hint.Upload.HintWindows)
	}
	if !strings.Contains(hint.Next, "call this tool again with the returned asset:<id>") {
		t.Fatalf("attachment next text = %q", hint.Next)
	}

	// The agent uploads its own bytes with curl (no bearer token: ticket auth).
	png, _ := base64.StdEncoding.DecodeString(tinyPNGBase64)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "tiny.png")
	_, _ = part.Write(png)
	_ = mw.Close()
	urlPath := strings.TrimPrefix(hint.Upload.URL, "http://127.0.0.1:11616")
	upReq := httptest.NewRequest(http.MethodPost, urlPath, &buf)
	upReq.Host = "127.0.0.1:11616"
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upRec := httptest.NewRecorder()
	srv.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("ticket upload status=%d body=%s", upRec.Code, upRec.Body.String())
	}
	var up struct {
		Asset string `json:"asset"`
		Ref   string `json:"ref"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &up)
	if !strings.HasPrefix(up.Ref, "asset:asset_") {
		t.Fatalf("upload response = %s", upRec.Body.String())
	}

	// Retry the same tool with the returned asset:<id> closes the loop.
	text, isErr = mcpToolCall(t, srv, token, "vivat_image", map[string]any{"action": "info", "media": up.Ref})
	if isErr {
		t.Fatalf("retry vivat_image info with uploaded ref failed: %s", text)
	}

	// The produced asset's bytes come back over plain HTTP with the bearer token.
	blobReq := httptest.NewRequest(http.MethodGet, "/api/assets/"+up.Asset+"/blob", nil)
	blobReq.Host = "127.0.0.1:11616"
	blobReq.Header.Set("Authorization", "Bearer "+token)
	blobRec := httptest.NewRecorder()
	srv.ServeHTTP(blobRec, blobReq)
	if blobRec.Code != http.StatusOK || !bytes.Equal(blobRec.Body.Bytes(), png) {
		t.Fatalf("blob download status=%d len=%d", blobRec.Code, blobRec.Body.Len())
	}
	noAuth := httptest.NewRequest(http.MethodGet, "/api/assets/"+up.Asset+"/blob", nil)
	noAuth.Host = "127.0.0.1:11616"
	noAuthRec := httptest.NewRecorder()
	srv.ServeHTTP(noAuthRec, noAuth)
	if noAuthRec.Code != http.StatusUnauthorized {
		t.Fatalf("blob download without token status=%d", noAuthRec.Code)
	}

	// Scope-specific next text: library / project uploads are already imported.
	text, isErr = mcpToolCall(t, srv, token, "vivat_asset", map[string]any{"action": "add", "path": `C:\Users\me\a.png`})
	if !isErr {
		t.Fatalf("expected upload_required: %s", text)
	}
	if h := decodeRemoteHint(t, text); !strings.Contains(h.Next, "already a library asset") {
		t.Fatalf("asset scope next text = %q", h.Next)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_project", map[string]any{"action": "create", "project": "nasproj"})
	if isErr {
		t.Fatalf("project create: %s", text)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_project", map[string]any{"action": "media_add", "project": "nasproj", "path": `C:\Users\me\clip.mp4`})
	if !isErr {
		t.Fatalf("expected upload_required: %s", text)
	}
	if h := decodeRemoteHint(t, text); !strings.Contains(h.Next, "already imported into the project") {
		t.Fatalf("project scope next text = %q", h.Next)
	}

	// /api/mcp/info exposes the download template too.
	infoReq := httptest.NewRequest(http.MethodGet, "/api/mcp/info", nil)
	infoReq.Host = "127.0.0.1:11616"
	infoReq.Header.Set("Authorization", "Bearer "+token)
	infoRec := httptest.NewRecorder()
	srv.ServeHTTP(infoRec, infoReq)
	if infoRec.Code != http.StatusOK || !strings.Contains(infoRec.Body.String(), "/api/assets/{asset_id}/blob") {
		t.Fatalf("/api/mcp/info download template missing: %s", infoRec.Body.String())
	}
}

func TestStreamableHTTPMCPGenerateFrameRefGuards(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	for name, args := range map[string]map[string]any{
		"role-prefixed image_refs": {"capability": "image", "prompt": "x", "image_refs": []any{`first_frame=C:\Users\me\f.png`}},
		"role-colon image_refs":    {"capability": "image", "prompt": "x", "image_refs": []any{`last_frame:C:\Users\me\f.png`}},
		"first_frame_ref":          {"capability": "video", "prompt": "x", "first_frame_ref": `C:\Users\me\f.png`},
		"last_frame_ref":           {"capability": "video", "prompt": "x", "last_frame_ref": `C:\Users\me\f.png`},
		"video_refs":               {"capability": "video", "prompt": "x", "video_refs": []any{`C:\Users\me\v.mp4`}},
	} {
		text, isErr := mcpToolCall(t, srv, token, "vivat_generate", args)
		if !isErr || !strings.Contains(text, `"upload_required"`) {
			t.Fatalf("%s: expected upload_required, got isErr=%v %s", name, isErr, text)
		}
	}
}

func TestStreamableHTTPMCPTimelineRemoteGuards(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})

	text, isErr := mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "create", "project": "cut", "width": 320, "height": 180, "fps": 24})
	if isErr {
		t.Fatalf("timeline create: %s", text)
	}
	var created struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(text), &created); err != nil || created.Path == "" {
		t.Fatalf("timeline create payload = %s (%v)", text, err)
	}
	for name, args := range map[string]map[string]any{
		"probe src":            {"action": "probe", "path": created.Path, "src": `C:\Users\me\clip.mp4`},
		"beats src":            {"action": "beats", "path": created.Path, "src": `C:\Users\me\clip.mp4`},
		"loudness src":         {"action": "loudness", "path": created.Path, "src": `C:\Users\me\clip.mp4`},
		"srt_import srt_path":  {"action": "srt_import", "path": created.Path, "srt_path": `C:\Users\me\a.srt`},
		"jianying_otio cover":  {"action": "jianying_otio", "path": created.Path, "cover": `C:\Users\me\c.png`},
		"apply add_subtitles":  {"action": "apply", "path": created.Path, "ops": []any{map[string]any{"op": "add_subtitles", "path": `C:\Users\me\a.srt`}}},
		"apply replace_source": {"action": "apply", "path": created.Path, "ops": []any{map[string]any{"op": "replace_source", "old": `C:\Users\me\old.mp4`, "new": `C:\Users\me\new.mp4`}}},
	} {
		text, isErr := mcpToolCall(t, srv, token, "vivat_timeline", args)
		if !isErr || !strings.Contains(text, `"upload_required"`) {
			t.Fatalf("%s: expected upload_required, got isErr=%v %s", name, isErr, text)
		}
	}
}

// After an upload returns asset:<id>, the same tool retried with that handle
// must succeed — including timeline arguments that used to read only files.
func TestStreamableHTTPMCPUploadedAssetRetryInTimeline(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})

	text, isErr := mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "create", "project": "cut2", "width": 320, "height": 180, "fps": 24})
	if isErr {
		t.Fatalf("timeline create: %s", text)
	}
	var created struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(text), &created); err != nil || created.Path == "" {
		t.Fatalf("timeline create payload = %s (%v)", text, err)
	}
	store := assets.NewStore(config.Home())
	srt, err := store.PutBytes([]byte("1\n00:00:00,000 --> 00:00:01,000\nhello\n"), "application/x-subrip", assets.Source{Kind: "upload", Name: "a.srt"})
	if err != nil {
		t.Fatal(err)
	}

	// srt_import: the returned asset:<id> passed back through srt_path works.
	text, isErr = mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "srt_import", "path": created.Path, "srt_path": "asset:" + srt.ID})
	if isErr {
		t.Fatalf("srt_import with asset:<id> in srt_path: %s", text)
	}

	// apply add_subtitles path=<asset:<id>> works (same handle rules as src).
	video, err := store.PutBytes([]byte("fake-video-bytes"), "video/mp4", assets.Source{Kind: "upload", Name: "v.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{
		"action": "apply", "path": created.Path,
		"ops": []any{map[string]any{"op": "add_clip", "id": "c1", "src": "asset:" + video.ID, "at": 0, "for": 2}},
	})
	if isErr {
		t.Fatalf("apply add_clip with asset:<id> src: %s", text)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{
		"action": "apply", "path": created.Path,
		"ops": []any{map[string]any{"op": "add_subtitles", "path": "asset:" + srt.ID}},
	})
	if isErr {
		t.Fatalf("apply add_subtitles path=<asset:<id>>: %s", text)
	}

	// jianying_otio cover=<asset:<id>> works.
	cover, err := store.PutBytes([]byte("fake-cover-bytes"), "image/png", assets.Source{Kind: "upload", Name: "c.png"})
	if err != nil {
		t.Fatal(err)
	}
	text, isErr = mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "jianying_otio", "path": created.Path, "cover": "asset:" + cover.ID})
	if isErr {
		t.Fatalf("jianying_otio cover=<asset:<id>>: %s", text)
	}
}

// MCP preview is served only by the vivat serve daemon (no in-process
// ephemeral fallback): with no daemon reachable (a test binary never spawns
// one) the tool answers a clear error pointing at `vivat serve`.
func TestStreamableHTTPMCPPreviewNeedsDaemon(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	text, isErr := mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "create", "project": "prevproj", "width": 320, "height": 180, "fps": 24})
	if isErr {
		t.Fatalf("timeline create: %s", text)
	}
	var created struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(text), &created)
	text, isErr = mcpToolCall(t, srv, token, "vivat_timeline", map[string]any{"action": "preview", "path": created.Path})
	if !isErr || !strings.Contains(text, "needs the vivat serve daemon") || strings.Contains(text, `"mode":"ephemeral"`) {
		t.Fatalf("preview without daemon: isErr=%v %s", isErr, text)
	}
}

func TestStreamableHTTPMCPStoryForeignPathMessage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	if runtime.GOOS != "windows" { // a Windows server path is not "foreign" on Windows
		text, isErr := mcpToolCall(t, srv, token, "vivat_story", map[string]any{"action": "show", "path": `C:\Users\me\script.xml`})
		if !isErr || !strings.Contains(text, "directories/files on the server") {
			t.Fatalf("story foreign path: isErr=%v %s", isErr, text)
		}
	}
	// A daemon-side path that does not exist yet is not rejected by the guard
	// (story create may create a new directory there).
	text, isErr := mcpToolCall(t, srv, token, "vivat_story", map[string]any{"action": "create", "path": filepath.Join(config.Home(), "episodes", "ep1"), "name": "ep1"})
	if isErr {
		t.Fatalf("story create on daemon path: %s", text)
	}
}

func TestStreamableHTTPMCPSurfaceContextAndURLRewrite(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"p":   {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
			"ark": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
		Surfaces: map[string]config.Surface{
			"text-only": {
				Tools:  config.SurfaceTools{Include: []string{"vivat_models"}},
				Models: config.SurfaceModels{Providers: []string{"p"}},
			},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token, Surface: "text-only"})
	text, isErr := mcpToolCall(t, srv, token, "vivat_models", map[string]any{})
	if isErr {
		t.Fatalf("vivat_models under surface: %s", text)
	}
	if !strings.Contains(text, "p://m") || strings.Contains(text, "doubao-seed-audio") {
		t.Fatalf("surface ctx not applied over /mcp: %s", text)
	}

	ctx := mcp.WithBaseURL(context.Background(), "https://vivat.lan:8787")
	if got := mcp.RewriteRemoteURL(ctx, "http://127.0.0.1:11616/timeline-preview/x/index.tlml.html?preview=abc"); got != "https://vivat.lan:8787/timeline-preview/x/index.tlml.html?preview=abc" {
		t.Fatalf("RewriteRemoteURL = %s", got)
	}
	if got := mcp.RewriteRemoteURL(context.Background(), "http://127.0.0.1:11616/x?preview=abc"); got != "http://127.0.0.1:11616/x?preview=abc" {
		t.Fatalf("RewriteRemoteURL without base = %s", got)
	}
}

func mcpPostWithHeaders(t *testing.T, srv *Server, token, header, body string, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if header != "" {
		req.Header.Set("MCP-Protocol-Version", header)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

// The MCP-Protocol-Version header: missing = legacy client (accepted); present
// must be supported and agree with the request's _meta protocolVersion.
func TestStreamableHTTPMCPProtocolVersionHeader(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	srv := NewWithOptions(Options{Token: token})
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	pingV2025 := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2025-06-18"}}}`
	for _, tc := range []struct {
		name       string
		header     string
		body       string
		wantStatus int
		wantBody   string
	}{
		{"legacy no header", "", ping, http.StatusOK, ""},
		{"supported header", "2026-07-28", ping, http.StatusOK, ""},
		{"header matches _meta", "2025-06-18", pingV2025, http.StatusOK, ""},
		{"unsupported header", "1999-01-01", ping, http.StatusBadRequest, "unsupported MCP-Protocol-Version"},
		{"header disagrees with _meta", "2026-07-28", pingV2025, http.StatusBadRequest, "does not match"},
	} {
		rec := mcpPostWithHeaders(t, srv, token, tc.header, tc.body, nil)
		if rec.Code != tc.wantStatus || (tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody)) {
			t.Fatalf("%s: status=%d body=%s", tc.name, rec.Code, rec.Body.String())
		}
	}
}

// A tools/call that asks for progress and accepts text/event-stream gets SSE on
// the POST response: notifications/progress events, then the final response.
func TestStreamableHTTPMCPProgressSSE(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	const token = "test-token-0123456789abcdef"
	store := jobs.NewStore(config.Home())
	if err := store.Save(jobs.Job{ID: "job_sse_wait", Kind: "generate", Status: jobs.StatusRunning}); err != nil {
		t.Fatal(err)
	}
	srv := NewWithOptions(Options{Token: token})
	body := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"vivat_task","arguments":{"action":"wait","id":"job_sse_wait","timeout_seconds":0.35,"poll_interval_seconds":0.05},"_meta":{"progressToken":"pt-1"}}}`
	rec := mcpPostWithHeaders(t, srv, token, "", body, map[string]string{"Accept": "application/json, text/event-stream"})
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status=%d ct=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	out := rec.Body.String()
	if !strings.Contains(out, "event: message\ndata: ") || !strings.Contains(out, `"method":"notifications/progress"`) ||
		!strings.Contains(out, `"progressToken":"pt-1"`) || !strings.Contains(out, "job status: running") {
		t.Fatalf("SSE stream missing progress events: %s", out)
	}
	if !strings.Contains(out, `"id":9`) || !strings.Contains(out, `"timedOut":true`) || !strings.Contains(out, `"structuredContent"`) {
		t.Fatalf("SSE stream missing final response: %s", out)
	}
	// Without the SSE Accept header the same call answers plain JSON (no stream).
	rec2 := mcpPostWithHeaders(t, srv, token, "", body, map[string]string{"Accept": "application/json"})
	if rec2.Code != http.StatusOK || !strings.HasPrefix(rec2.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("plain JSON fallback status=%d ct=%q", rec2.Code, rec2.Header().Get("Content-Type"))
	}
}
