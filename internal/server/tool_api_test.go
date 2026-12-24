package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestToolCallEndpoint(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ark": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	srv := New()

	// GET /api/tools carries description + input schema for schema-driven forms.
	code, payload := doSurfaceJSON(t, srv, http.MethodGet, "/api/tools", nil)
	if code != http.StatusOK {
		t.Fatalf("tools = %d %v", code, payload)
	}
	tools, _ := payload["tools"].([]any)
	foundSchema := false
	for _, raw := range tools {
		row, _ := raw.(map[string]any)
		if row["name"] == "vivat_doctor" {
			if row["description"] == "" || row["inputSchema"] == nil {
				t.Fatalf("vivat_doctor row missing description/schema: %v", row)
			}
			if row["enabled"] != true {
				t.Fatalf("vivat_doctor should be enabled: %v", row)
			}
			foundSchema = true
		}
	}
	if !foundSchema {
		t.Fatal("vivat_doctor missing from /api/tools")
	}

	// POST /api/tool/<name> runs the same MCP handler.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_doctor", map[string]any{"args": map[string]any{}})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("tool doctor = %d %v", code, payload)
	}
	data, _ := payload["data"].(map[string]any)
	if data == nil || data["checks"] == nil {
		t.Fatalf("doctor data = %v", payload)
	}

	// Bare args object (no "args" wrapper) is accepted too.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_models", map[string]any{"capability": "audio"})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("tool models = %d %v", code, payload)
	}
	modelsData, _ := payload["data"].(map[string]any)
	if modelsData == nil || modelsData["count"] != float64(1) {
		t.Fatalf("models data = %v", payload)
	}

	// Unknown tool is refused like MCP.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_nope", map[string]any{})
	if code != http.StatusForbidden || !strings.Contains(payload["error"].(string), "not enabled in this pack") {
		t.Fatalf("unknown tool = %d %v", code, payload)
	}

	// Invalid body is 400.
	req := httptest.NewRequest(http.MethodPost, "/api/tool/vivat_doctor", strings.NewReader("{not json"))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body = %d %s", rec.Code, rec.Body.String())
	}

	// Disabled tool is refused.
	cfg.Tools.Disabled = []string{"vivat_doctor"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_doctor", map[string]any{})
	if code != http.StatusForbidden {
		t.Fatalf("disabled tool = %d %v", code, payload)
	}
}

func TestToolCallRespectsSurface(t *testing.T) {
	seedServerSurface(t)
	srv := NewWithOptions(Options{Surface: "s"})

	// Surface "s" exposes generate/models/config — doctor is not exposed.
	code, payload := doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_doctor", map[string]any{})
	if code != http.StatusForbidden || !strings.Contains(payload["error"].(string), "not exposed by surface") {
		t.Fatalf("surface doctor = %d %v", code, payload)
	}
	// models is exposed and resolves under the surface's narrowed config.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tool/vivat_models", map[string]any{})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("surface models = %d %v", code, payload)
	}
}

func TestModelsMetadata(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ark-audio": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	srv := New()
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("models = %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Models []struct {
			ID             string `json:"id"`
			ProtocolName   string `json:"protocolName"`
			ProtocolParams []struct {
				Name string `json:"name"`
			} `json:"protocolParams"`
			Modes []struct {
				ID string `json:"id"`
			} `json:"modes"`
			Capabilities []string `json:"capabilities"`
		} `json:"models"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Models) != 1 {
		t.Fatalf("models = %+v", resp.Models)
	}
	m := resp.Models[0]
	if m.ProtocolName == "" || len(m.ProtocolParams) == 0 || len(m.Modes) == 0 {
		t.Fatalf("model metadata missing: %+v", m)
	}
	if len(m.Capabilities) == 0 || m.Capabilities[0] != "audio" {
		t.Fatalf("capabilities = %v", m.Capabilities)
	}
}

func TestTaskActionsAPI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := jobs.NewStore(home)
	job := jobs.Job{ID: "job_test1", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, Provider: "p", Model: "m"}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	srv := New()

	// GET detail still works.
	code, payload := doSurfaceJSON(t, srv, http.MethodGet, "/api/tasks/job_test1", nil)
	if code != http.StatusOK || payload["task"] == nil {
		t.Fatalf("task get = %d %v", code, payload)
	}
	// POST wait on a terminal job returns immediately.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tasks/job_test1", map[string]any{"action": "wait"})
	if code != http.StatusOK || payload["ok"] != true || payload["status"] != jobs.StatusSucceeded {
		t.Fatalf("task wait = %d %v", code, payload)
	}
	// Action as a path suffix works too.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tasks/job_test1/wait", map[string]any{})
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("task wait suffix = %d %v", code, payload)
	}
	// Unknown action is reported as ok:false.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tasks/job_test1", map[string]any{"action": "bogus"})
	if code != http.StatusOK || payload["ok"] != false || !strings.Contains(payload["error"].(string), "unknown action") {
		t.Fatalf("task bogus = %d %v", code, payload)
	}
	// Missing action is 400.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/tasks/job_test1", map[string]any{})
	if code != http.StatusBadRequest {
		t.Fatalf("task no action = %d %v", code, payload)
	}
}

func TestAssetDeleteAndURLEndpoint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := New()

	raw, _ := json.Marshal(map[string]any{"path": "x"})
	_ = raw
	// Upload via multipart-free path: create a file and POST JSON {"path": ...}.
	file := writeTempFile(t, home, "hello.txt", "hello widget")
	code, payload := doSurfaceJSON(t, srv, http.MethodPost, "/api/assets", map[string]any{"path": file})
	if code != http.StatusCreated {
		t.Fatalf("upload = %d %v", code, payload)
	}
	asset, _ := payload["asset"].(map[string]any)
	id, _ := asset["id"].(string)
	if id == "" {
		t.Fatalf("no asset id: %v", payload)
	}
	// Asset URL without object storage configured reports an error.
	code, payload = doSurfaceJSON(t, srv, http.MethodPost, "/api/assets/"+id+"/url", nil)
	if code == http.StatusOK {
		t.Fatalf("asset url without storage should fail: %v", payload)
	}
	// Delete removes metadata and blob.
	code, payload = doSurfaceJSON(t, srv, http.MethodDelete, "/api/assets/"+id, nil)
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("asset delete = %d %v", code, payload)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/assets/"+id, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted asset still readable: %d", rec.Code)
	}
	// Deleting again is 404.
	code, _ = doSurfaceJSON(t, srv, http.MethodDelete, "/api/assets/"+id, nil)
	if code != http.StatusNotFound {
		t.Fatalf("second delete = %d", code)
	}
}

func TestCatalogEndpoints(t *testing.T) {
	seedServerSurface(t)
	srv := New()

	code, payload := doSurfaceJSON(t, srv, http.MethodGet, "/api/voices", nil)
	if code != http.StatusOK || payload["families"] == nil {
		t.Fatalf("voices = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/usage?month=2026-12", nil)
	if code != http.StatusOK || payload["currency"] == nil {
		t.Fatalf("usage = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/usage?month=bad", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("bad usage month = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/prices", nil)
	if code != http.StatusOK || payload["packs"] == nil {
		t.Fatalf("prices = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/plugins", nil)
	if code != http.StatusOK || payload["count"] == float64(0) {
		t.Fatalf("plugins = %d %v", code, payload)
	}

	// Surfaces list includes the seeded definitions and resolved tools.
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/surfaces", nil)
	if code != http.StatusOK || payload["count"] != float64(3) {
		t.Fatalf("surfaces = %d %v", code, payload)
	}
	// Remove a surface (config write), then it is gone.
	code, payload = doSurfaceJSON(t, srv, http.MethodDelete, "/api/surfaces/closed", nil)
	if code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("surface delete = %d %v", code, payload)
	}
	code, payload = doSurfaceJSON(t, srv, http.MethodGet, "/api/surfaces/closed", nil)
	if code != http.StatusNotFound {
		t.Fatalf("deleted surface = %d %v", code, payload)
	}
	// A bound daemon with write-disallowed surface cannot delete.
	srvBound := NewWithOptions(Options{Surface: "s"})
	code, payload = doSurfaceJSON(t, srvBound, http.MethodDelete, "/api/surfaces/open", nil)
	if code != http.StatusForbidden {
		t.Fatalf("bound surface delete = %d %v", code, payload)
	}
}

func TestToolCallWithTokenAuth(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{Token: "secret-token"})
	buf, _ := json.Marshal(map[string]any{"args": map[string]any{}})
	req := httptest.NewRequest(http.MethodPost, "/api/tool/vivat_doctor", bytes.NewReader(buf))
	req.Host = "127.0.0.1:11616"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/tool/vivat_doctor", bytes.NewReader(buf))
	req.Host = "127.0.0.1:11616"
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with token = %d %s", rec.Code, rec.Body.String())
	}
}

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := dir + string(os.PathSeparator) + name
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}
