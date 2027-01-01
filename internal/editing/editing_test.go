package editing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/timeline"
)

type fakeModel struct {
	mu      sync.Mutex
	replies []string
	idx     int
	prompts []string
}

func newFakeModel(t *testing.T, replies ...string) (*fakeModel, *httptest.Server) {
	t.Helper()
	fm := &fakeModel{replies: replies}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		fm.mu.Lock()
		if len(req.Messages) > 0 {
			if c, ok := req.Messages[len(req.Messages)-1].Content.(string); ok {
				fm.prompts = append(fm.prompts, c)
			}
		}
		reply := `{"final":{"summary":"done"}}`
		if fm.idx < len(fm.replies) {
			reply = fm.replies[fm.idx]
		}
		fm.idx++
		fm.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": reply}}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 2, "total_tokens": 12},
		})
	}))
	t.Cleanup(srv.Close)
	return fm, srv
}

func testConfig(baseURL string) *config.Config {
	return &config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: baseURL, Models: []string{"deepseek-chat"}},
		},
	}
}

func TestEditingLoopApplyCheckAndThreadFollowUp(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("EditTest", project.CreateOptions{Width: 1280, Height: 720, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	defID := p.DefaultTimelineID()
	ref, err := p.Timeline(defID)
	if err != nil {
		t.Fatal(err)
	}
	path := ref.SourcePath

	fm, srv := newFakeModel(t,
		`{"tool":"timeline_ops","args":{"op":"add_track"}}`,
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"add_track","kind":"audio"},{"op":"rename","name":"Edited Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Added an audio track and renamed the timeline."}}`,
		`{"tool":"timeline_apply","args":{"expected_revision":2,"ops":[{"op":"rename","name":"Second Edit"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Renamed again."}}`,
	)
	cfg := testConfig(srv.URL)
	ctx := context.Background()

	res, err := Run(ctx, cfg, Options{Prompt: "加一条音轨并改名", Path: path})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || res.Status != "succeeded" || res.Thread == "" || res.ParentThread != "" {
		t.Fatalf("result = %+v", res)
	}
	if res.Revision != 2 || res.Applied != 2 || res.ModelCalls != 4 || len(res.Steps) != 4 {
		t.Fatalf("result summary fields = rev=%d applied=%d calls=%d steps=%d", res.Revision, res.Applied, res.ModelCalls, len(res.Steps))
	}
	if res.Steps[0].Tool != "timeline_ops" || !res.Steps[0].OK || !strings.Contains(res.Steps[0].Summary, "docs") {
		t.Fatalf("ops step = %+v", res.Steps[0])
	}
	if res.Checks == nil || !res.Checks.OK {
		t.Fatalf("checks = %+v", res.Checks)
	}
	if len(res.Usage) != 4 {
		t.Fatalf("usage calls = %d (%+v)", len(res.Usage), res.Usage)
	}
	doc, _, err := timeline.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Revision != 2 || doc.Name != "Edited Cut" || len(doc.Tracks) != 3 {
		t.Fatalf("edited doc = rev %d name %q tracks %d", doc.Revision, doc.Name, len(doc.Tracks))
	}

	// Follow-up: target and model are inherited from the thread; no path is passed.
	res2, err := Run(ctx, cfg, Options{Prompt: "再改一次名字", Thread: res.Thread})
	if err != nil {
		t.Fatalf("follow-up: %v", err)
	}
	if !res2.OK || res2.ParentThread != res.Thread || res2.Thread == "" || res2.Thread == res.Thread {
		t.Fatalf("follow-up result = %+v", res2)
	}
	if res2.Revision != 3 || res2.Applied != 1 || res2.Summary != "Renamed again." {
		t.Fatalf("follow-up fields = %+v", res2)
	}
	doc2, _, err := timeline.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Revision != 3 || doc2.Name != "Second Edit" {
		t.Fatalf("follow-up doc = rev %d name %q", doc2.Revision, doc2.Name)
	}
	// Follow-up prompt carries the earlier thread history.
	fm.mu.Lock()
	lastPrompt := ""
	if len(fm.prompts) > 0 {
		lastPrompt = fm.prompts[len(fm.prompts)-1]
	}
	fm.mu.Unlock()
	if !strings.Contains(lastPrompt, "Earlier in this thread") || !strings.Contains(lastPrompt, "Edited Cut") {
		t.Fatalf("follow-up prompt missing thread history: %s", lastPrompt)
	}
	// Model and target are fixed per thread.
	if _, err := Run(ctx, cfg, Options{Prompt: "change model", Thread: res2.Thread, Model: "other-model"}); err == nil {
		t.Fatal("changing model mid-thread must fail")
	}
	if _, err := Run(ctx, cfg, Options{Prompt: "change target", Thread: res2.Thread, Path: home}); err == nil {
		t.Fatal("changing target mid-thread must fail")
	}
}

func TestEditingLoopStopsAtMaxSteps(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("MaxSteps", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := p.Timeline(p.DefaultTimelineID())
	if err != nil {
		t.Fatal(err)
	}
	_, srv := newFakeModel(t,
		`{"tool":"timeline_state","args":{}}`,
		`{"tool":"timeline_state","args":{}}`,
	)
	res, err := Run(context.Background(), testConfig(srv.URL), Options{Prompt: "loop forever", Path: ref.SourcePath, MaxSteps: 1})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.OK || res.Status != "max_steps" || res.Thread == "" {
		t.Fatalf("max-steps result = %+v", res)
	}
	if res.ModelCalls != 1 || len(res.Steps) != 1 || res.Steps[0].Tool != "timeline_state" {
		t.Fatalf("max-steps steps = %+v", res.Steps)
	}
}
