package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/materialize"
)

func TestTasksFilterAndPruneAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	now := time.Now().UTC()
	old := now.Add(-10 * 24 * time.Hour)
	store := jobs.NewStore(config.Home())
	save := func(j jobs.Job) {
		t.Helper()
		if err := store.Save(j); err != nil {
			t.Fatal(err)
		}
	}
	save(jobs.Job{ID: "job_gen_old", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, CreatedAt: old, UpdatedAt: old, FinishedAt: &old})
	save(jobs.Job{ID: "job_gen_new", Kind: "generate", Capability: "image", Status: jobs.StatusSucceeded, CreatedAt: now, UpdatedAt: now, FinishedAt: &now})
	save(jobs.Job{ID: "job_idx_run", Kind: "index", Status: jobs.StatusRunning, CreatedAt: old, UpdatedAt: old})
	if err := exportjob.Save(filepath.Join(exportjob.Dir(), "exp-old.json"), map[string]any{
		"id": "exp-old", "status": "completed", "preset": "project", "container": "mp4",
		"createdAt": old.Format(time.RFC3339), "updatedAt": old.Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	srv := NewWithOptions(Options{})

	_, payload := doServerJSON(t, srv, "GET", "/api/tasks?kind=generate", nil)
	if got := int(payload["count"].(float64)); got != 2 {
		t.Fatalf("kind=generate count = %d, want 2 (%v)", got, payload)
	}
	_, payload = doServerJSON(t, srv, "GET", "/api/tasks?kind=index", nil)
	if got := int(payload["count"].(float64)); got != 1 {
		t.Fatalf("kind=index count = %d, want 1 (%v)", got, payload)
	}
	_, payload = doServerJSON(t, srv, "GET", "/api/tasks?kind=all&limit=1&offset=1", nil)
	if got := int(payload["count"].(float64)); got != 1 || int(payload["total"].(float64)) != 4 {
		t.Fatalf("paged tasks = %v", payload)
	}
	_, payload = doServerJSON(t, srv, "GET", "/api/tasks?since=48h", nil)
	if got := int(payload["count"].(float64)); got != 1 {
		t.Fatalf("since=48h count = %d, want 1 (%v)", got, payload)
	}
	if rec, _ := doServerJSON(t, srv, "GET", "/api/tasks?kind=bogus", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bogus kind status = %d", rec.Code)
	}

	// Dry run counts finished old tasks and export jobs, keeps running index task.
	_, payload = doServerJSON(t, srv, "POST", "/api/tasks/prune", map[string]any{"older_than": "7d", "dry_run": true})
	if int(payload["tasks"].(float64)) != 1 || int(payload["exportJobs"].(float64)) != 1 {
		t.Fatalf("dry-run prune = %v", payload)
	}
	if _, err := store.Load("job_gen_old"); err != nil {
		t.Fatalf("dry-run removed task: %v", err)
	}
	_, payload = doServerJSON(t, srv, "POST", "/api/tasks/prune", map[string]any{"older_than": "7d"})
	if int(payload["tasks"].(float64)) != 1 || int(payload["exportJobs"].(float64)) != 1 {
		t.Fatalf("prune = %v", payload)
	}
	if _, err := store.Load("job_gen_old"); err == nil {
		t.Fatal("old task should be pruned")
	}
	if _, err := store.Load("job_idx_run"); err != nil {
		t.Fatalf("running task must be kept: %v", err)
	}
	if _, err := exportjob.Get("exp-old"); err == nil {
		t.Fatal("old export job should be pruned")
	}
}

func TestEmbedIndexRequestOptions(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/embed/index", bytes.NewReader([]byte(`{"force":true,"kinds":"image,frame","dim":128,"videos":true,"video_refs":["clip.mp4"],"video_sampling":"changes","video_frames":12,"video_max_edge":512}`)))
	opts, err := parseEmbedIndexRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Force || opts.Dim != 128 || !opts.Videos || len(opts.Kinds) != 2 || len(opts.VideoRefs) != 1 || opts.VideoSampling != "changes" || opts.VideoFrames != 12 || opts.VideoMaxEdge != 512 {
		t.Fatalf("opts = %+v", opts)
	}
	for _, bad := range []string{`{"dim":123}`, `{"kinds":"bogus"}`, `{"video_sampling":"fast"}`, `{"video_frames":-1}`} {
		r := httptest.NewRequest(http.MethodPost, "/api/embed/index", strings.NewReader(bad))
		if _, perr := parseEmbedIndexRequest(r); perr == nil {
			t.Fatalf("expected error for %s", bad)
		}
	}
	// Invalid body options are rejected before the model-installed check.
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{})
	rec, _ := doServerJSON(t, srv, "POST", "/api/embed/index", map[string]any{"dim": 123})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid dim status = %d", rec.Code)
	}
	rec, _ = doServerJSON(t, srv, "POST", "/api/embed/index", map[string]any{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("missing model status = %d, want 409", rec.Code)
	}
}

func TestPricesAPIWrite(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{})
	sample, err := filepath.Abs(filepath.Join("..", "..", "docs", "pricing-packs", "volcengine-ark-seed-audio.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, payload := doServerJSON(t, srv, "POST", "/api/prices", map[string]any{"action": "validate", "path": sample})
	if payload["ok"] != true {
		t.Fatalf("validate = %v", payload)
	}
	_, payload = doServerJSON(t, srv, "POST", "/api/prices", map[string]any{"action": "add", "path": sample})
	if payload["ok"] != true {
		t.Fatalf("add = %v", payload)
	}
	rec, list := doServerJSON(t, srv, "GET", "/api/prices?q=volcengine-ark-audio", nil)
	if rec.Code != http.StatusOK || int(list["count"].(float64)) == 0 {
		t.Fatalf("GET prices = %d %v", rec.Code, list)
	}
	rec, _ = doServerJSON(t, srv, "DELETE", "/api/prices/volcengine-ark-seed-audio.json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE price status = %d", rec.Code)
	}
	_, payload = doServerJSON(t, srv, "POST", "/api/prices", map[string]any{"action": "validate", "data": map[string]any{"schemaVersion": 99}})
	if payload["ok"] != false {
		t.Fatalf("invalid data validate = %v", payload)
	}
}

func TestPluginsAPIManage(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	raw, err := os.ReadFile(filepath.Join("..", "manifests", "openai-images", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifest := strings.ReplaceAll(string(raw), `"id": "openai-images"`, `"id": "srv-test-plugin"`)
	manifest = strings.ReplaceAll(manifest, `"id": "openai-image"`, `"id": "srv-test-plugin-image"`)
	manifest = strings.ReplaceAll(manifest, `"label": "OpenAI Images"`, `"label": "SRV Test Images"`)
	manifest = strings.ReplaceAll(manifest, `providerOptions.openai-image`, `providerOptions.srv-test-plugin-image`)
	path := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := NewWithOptions(Options{})
	_, payload := doServerJSON(t, srv, "POST", "/api/plugins", map[string]any{"path": path, "validate_only": true})
	if payload["ok"] != true || payload["id"] != "srv-test-plugin" {
		t.Fatalf("validate_only = %v", payload)
	}
	_, payload = doServerJSON(t, srv, "POST", "/api/plugins", map[string]any{"path": path})
	if payload["ok"] != true || payload["id"] != "srv-test-plugin" {
		t.Fatalf("install = %v", payload)
	}
	_, list := doServerJSON(t, srv, "GET", "/api/plugins", nil)
	found := false
	for _, r := range list["plugins"].([]any) {
		row := r.(map[string]any)
		if row["id"] == "srv-test-plugin" && row["installed"] == true {
			found = true
		}
	}
	if !found {
		t.Fatalf("installed plugin not listed: %v", list)
	}
	rec, _ := doServerJSON(t, srv, "DELETE", "/api/plugins/srv-test-plugin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete plugin status = %d", rec.Code)
	}
	rec, _ = doServerJSON(t, srv, "POST", "/api/plugins", map[string]any{"path": filepath.Join(dir, "missing.json")})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing plugin status = %d", rec.Code)
	}
}

func TestSurfacesAPIUpsert(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	srv := NewWithOptions(Options{})
	rec, payload := doServerJSON(t, srv, "PUT", "/api/surfaces/review", map[string]any{
		"definition": map[string]any{"description": "review surface", "tools": map[string]any{"packs": []string{"core"}}},
	})
	if rec.Code != http.StatusOK || payload["ok"] != true {
		t.Fatalf("create surface = %d %v", rec.Code, payload)
	}
	_, one := doServerJSON(t, srv, "GET", "/api/surfaces/review", nil)
	if s, _ := one["surface"].(map[string]any); s == nil || s["description"] != "review surface" {
		t.Fatalf("GET surface = %v", one)
	}
	// Partial update keeps packs and changes description.
	rec, payload = doServerJSON(t, srv, "PUT", "/api/surfaces/review", map[string]any{"description": "updated"})
	if rec.Code != http.StatusOK {
		t.Fatalf("update surface = %d %v", rec.Code, payload)
	}
	_, one = doServerJSON(t, srv, "GET", "/api/surfaces/review", nil)
	if s, _ := one["surface"].(map[string]any); s["description"] != "updated" {
		t.Fatalf("updated surface = %v", one)
	}
	// Unknown pack is rejected by surface.Validate.
	rec, _ = doServerJSON(t, srv, "PUT", "/api/surfaces/bad", map[string]any{"definition": map[string]any{"tools": map[string]any{"packs": []string{"no-such-pack"}}}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid surface status = %d", rec.Code)
	}
	rec, _ = doServerJSON(t, srv, "DELETE", "/api/surfaces/review", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete surface status = %d", rec.Code)
	}
}

func TestStorageStatusAndGCAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	home := config.Home()
	oldDir := filepath.Join(home, "tmp", "old-run")
	freshDir := filepath.Join(home, "tmp", "fresh-run")
	for _, d := range []string{oldDir, freshDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "x.bin"), []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(oldDir, old, old); err != nil {
		t.Skip("cannot set mtime:", err)
	}
	srv := NewWithOptions(Options{})
	rec, stats := doServerJSON(t, srv, "GET", "/api/storage", nil)
	if rec.Code != http.StatusOK || int(stats["tmpRuns"].(float64)) != 2 {
		t.Fatalf("storage stats = %d %v", rec.Code, stats)
	}
	_, dry := doServerJSON(t, srv, "POST", "/api/storage/gc", map[string]any{"dry_run": true, "tmp_max_age": "24h"})
	local, _ := dry["local"].(map[string]any)
	if local == nil || len(local["tmpRemoved"].([]any)) != 1 {
		t.Fatalf("gc dry run = %v", dry)
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Fatalf("dry run removed old dir: %v", err)
	}
	_, res := doServerJSON(t, srv, "POST", "/api/storage/gc", map[string]any{"dry_run": false, "tmp_max_age": "24h"})
	local, _ = res["local"].(map[string]any)
	if local == nil || len(local["tmpRemoved"].([]any)) != 1 {
		t.Fatalf("gc = %v", res)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("old tmp dir should be removed: %v", err)
	}
	if _, err := os.Stat(freshDir); err != nil {
		t.Fatalf("fresh tmp dir should remain: %v", err)
	}
}

func TestStorageObjectsAPI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	home := config.Home()
	srv := NewWithOptions(Options{})
	_, plain := doServerJSON(t, srv, "GET", "/api/storage/objects", nil)
	if plain["configured"] != false {
		t.Fatalf("unconfigured objects = %v", plain)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Storage.Backend = "oss"
	cfg.Storage.OSS = &config.OSS{
		Provider: "aliyun", Bucket: "b", Endpoint: "https://oss-cn-hangzhou.aliyuncs.com",
		AccessKeyID: "ak", AccessKeySecret: "sk", ObjectTTL: "24h",
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(home, "storage", "materialized.json")
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	up, err := materialize.New(cfg)
	if err != nil {
		t.Fatalf("materialize config: %v", err)
	}
	seedKey := up.Profile() + "|abc"
	seed := map[string]any{
		"version": 2,
		"entries": map[string]any{
			seedKey: map[string]any{
				"key": "vivat/viv/ab/abc.png", "uploadedAt": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
			},
		},
	}
	raw, _ := json.Marshal(seed)
	if err := os.WriteFile(indexPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rec, list := doServerJSON(t, srv, "GET", "/api/storage/objects", nil)
	if rec.Code != http.StatusOK || list["configured"] != true || int(list["count"].(float64)) != 1 {
		t.Fatalf("objects = %d %v", rec.Code, list)
	}
	objs := list["objects"].([]any)
	if o := objs[0].(map[string]any); o["key"] != "vivat/viv/ab/abc.png" || o["url"] == "" {
		t.Fatalf("object row = %v", o)
	}
	_, stats := doServerJSON(t, srv, "GET", "/api/storage", nil)
	if obj, _ := stats["object"].(map[string]any); obj == nil || obj["configured"] != true || int(obj["entries"].(float64)) != 1 {
		t.Fatalf("storage object summary = %v", stats["object"])
	}
	rec, _ = doServerJSON(t, srv, "DELETE", "/api/storage/objects?key=vivat%2Fviv%2Fab%2Fmissing.png", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete unknown object status = %d", rec.Code)
	}
}

var _ = json.Marshal
