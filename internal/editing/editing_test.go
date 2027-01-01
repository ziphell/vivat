package editing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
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

	// Follow-up: target, model and history are inherited from the session; no path is passed.
	res2, err := Run(ctx, cfg, Options{Prompt: "再改一次名字", Session: res.Session})
	if err != nil {
		t.Fatalf("follow-up: %v", err)
	}
	if !res2.OK || res2.Session != res.Session || res2.Thread != res.Session {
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
	if !strings.Contains(lastPrompt, "Earlier in this thread") || !strings.Contains(lastPrompt, "Added an audio track") {
		t.Fatalf("follow-up prompt missing session history: %s", lastPrompt)
	}
	// Model and target are fixed per session.
	if _, err := Run(ctx, cfg, Options{Prompt: "change model", Session: res2.Session, Model: "other-model"}); err == nil {
		t.Fatal("changing model mid-session must fail")
	}
	if _, err := Run(ctx, cfg, Options{Prompt: "change target", Session: res2.Session, Path: home}); err == nil {
		t.Fatal("changing target mid-session must fail")
	}
	// session.jsonl persists the full conversation: user turns, tool steps and assistant answers.
	sessPath := SessionPath(res.Session)
	raw, err := os.ReadFile(sessPath)
	if err != nil {
		t.Fatalf("read session.jsonl: %v", err)
	}
	for _, want := range []string{`"type":"meta"`, `"type":"turn"`, `"type":"step"`, `"tool":"timeline_apply"`, `"type":"assistant"`, "再改一次名字"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("session.jsonl missing %q:\n%s", want, raw)
		}
	}
	sess, err := LoadSession(res.Session)
	if err != nil || len(sess.Turns) != 2 || len(sess.Turns[1].Steps) != 3 || sess.Turns[1].Answer != "Renamed again." {
		t.Fatalf("loaded session = %+v err=%v", sess, err)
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

func TestEditingCreatesNewTimelineInProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("ExistingProject", project.CreateOptions{Width: 1280, Height: 720, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	origRef, err := p.Timeline(p.DefaultTimelineID())
	if err != nil {
		t.Fatal(err)
	}
	_, srv := newFakeModel(t,
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"New Episode Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Created a new timeline in the existing project."}}`,
	)
	res, err := Run(context.Background(), testConfig(srv.URL), Options{
		Prompt: "在项目里新建一集并命名", Project: p.Manifest.Name, Timeline: "第二集",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || res.Status != "succeeded" || !res.Created || res.Timeline != "第二集" || res.Path == "" {
		t.Fatalf("result = %+v", res)
	}
	if res.Path == origRef.SourcePath {
		t.Fatalf("new timeline must not reuse the original path")
	}
	if res.Revision != 2 || res.Applied != 1 {
		t.Fatalf("revision/applied = %d/%d", res.Revision, res.Applied)
	}
	doc, _, err := timeline.Load(res.Path)
	if err != nil || doc.Name != "New Episode Cut" || doc.Revision != 2 {
		t.Fatalf("new timeline doc = %+v err=%v", doc, err)
	}
	reloaded, err := project.ResolveStoredProject(p.Manifest.Name)
	if err != nil {
		t.Fatal(err)
	}
	infos := reloaded.Info().Timelines
	if len(infos) != 2 {
		t.Fatalf("project timelines = %d (%+v)", len(infos), infos)
	}
	found := false
	for _, info := range infos {
		if info.Name == "第二集" && samePath(info.Path, res.Path) {
			found = true
		}
	}
	if !found {
		t.Fatalf("new timeline not registered in project: %+v", infos)
	}
}

func TestEditingProjectOnlyCreatesTimelineWithMedia(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("Studio", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := assets.NewStore(home).PutBytes([]byte("fake-image-bytes"), "image/png", assets.Source{Kind: "test", Name: "still.png"})
	if err != nil {
		t.Fatal(err)
	}
	mediaRef := "asset:" + asset.ID
	fm, srv := newFakeModel(t,
		`{"tool":"timeline_create","args":{"name":"素材剪辑","width":1280,"height":720,"fps":24}}`,
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"From New Timeline"},{"op":"add_track","kind":"audio"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Created timeline and edited it."}}`,
	)
	res, err := Run(context.Background(), testConfig(srv.URL), Options{
		Prompt: "用这张图新建一条时间线", Project: p.Manifest.Name, Media: []string{mediaRef},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || res.Status != "succeeded" || !res.Created || res.Timeline != "素材剪辑" {
		t.Fatalf("result = %+v", res)
	}
	if res.Steps[0].Tool != "timeline_create" || !res.Steps[0].OK {
		t.Fatalf("first step = %+v", res.Steps[0])
	}
	doc, _, err := timeline.Load(res.Path)
	if err != nil || doc.Name != "From New Timeline" || doc.Revision != 2 || doc.Width != 1280 || doc.Height != 720 || len(doc.Tracks) != 3 {
		t.Fatalf("created doc = %+v err=%v", doc, err)
	}
	reloaded, err := project.ResolveStoredProject(p.Manifest.Name)
	if err != nil || len(reloaded.Info().Timelines) != 2 {
		t.Fatalf("project after create: %+v err=%v", reloaded, err)
	}
	fm.mu.Lock()
	firstPrompt := ""
	if len(fm.prompts) > 0 {
		firstPrompt = fm.prompts[0]
	}
	fm.mu.Unlock()
	if !strings.Contains(firstPrompt, "Provided media") || !strings.Contains(firstPrompt, mediaRef) || !strings.Contains(firstPrompt, "Timelines in this project") {
		t.Fatalf("initial prompt missing media/create instructions: %s", firstPrompt)
	}
	// Thread continuation inherits the created timeline target.
	res2, err := Run(context.Background(), testConfig(srv.URL), Options{Prompt: "继续", Thread: res.Thread})
	_ = res2
	if err != nil {
		// The fake server has no further replies; the default final "done" succeeds.
		t.Fatalf("follow-up: %v", err)
	}
}

func TestEditingMultiTimelineProjectSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("MultiTimeline", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defRef, err := p.Timeline(p.DefaultTimelineID())
	if err != nil {
		t.Fatal(err)
	}
	tl2, err := project.CreateTimeline(p.Root, "第二剪", project.CreateOptions{Width: 1080, Height: 1920, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	_, srv := newFakeModel(t,
		`{"tool":"timeline_list","args":{}}`,
		`{"tool":"timeline_apply","args":{"timeline":"第二剪","expected_revision":1,"ops":[{"op":"rename","name":"第二剪改名"}]}}`,
		`{"tool":"timeline_check","args":{"timeline":"`+tl2.ID+`"}}`,
		`{"tool":"timeline_apply","args":{"timeline":"`+p.DefaultTimelineID()+`","expected_revision":1,"ops":[{"op":"rename","name":"默认剪改名"}]}}`,
		`{"tool":"timeline_check","args":{"timeline":"`+p.DefaultTimelineID()+`"}}`,
		`{"final":{"summary":"Edited both timelines in the project."}}`,
	)
	res, err := Run(context.Background(), testConfig(srv.URL), Options{
		Prompt: "项目里两条时间线都改名", Project: p.Manifest.Name,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || res.Status != "succeeded" || res.Applied != 2 || res.ModelCalls != 6 {
		t.Fatalf("result = %+v", res)
	}
	if res.Steps[0].Tool != "timeline_list" || !res.Steps[0].OK || !strings.Contains(res.Steps[0].Summary, "2 timeline") {
		t.Fatalf("timeline_list step = %+v", res.Steps[0])
	}
	if res.Steps[1].Tool != "timeline_apply" || !res.Steps[1].OK || !strings.Contains(res.Steps[1].Summary, "第二剪") {
		t.Fatalf("apply tl2 step = %+v", res.Steps[1])
	}
	docDef, _, err := timeline.Load(defRef.SourcePath)
	if err != nil || docDef.Name != "默认剪改名" || docDef.Revision != 2 {
		t.Fatalf("default timeline = %+v err=%v", docDef, err)
	}
	doc2, _, err := timeline.Load(tl2.Path)
	if err != nil || doc2.Name != "第二剪改名" || doc2.Revision != 2 {
		t.Fatalf("second timeline = %+v err=%v", doc2, err)
	}
	// The session is project-scoped: the persisted session records the project
	// and the active timeline was switched by the timeline selector.
	sess, err := LoadSession(res.Session)
	if err != nil || sess.ProjectRoot == "" || len(sess.Turns) != 1 || len(sess.Turns[0].Steps) != 6 {
		t.Fatalf("loaded session = %+v err=%v", sess, err)
	}
}

func TestEditingAutoChecksAllEditedTimelines(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	p, err := project.CreateNamed("AutoCheckMulti", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tl2, err := project.CreateTimeline(p.Root, "第二条", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, srv := newFakeModel(t,
		`{"tool":"timeline_apply","args":{"timeline":"`+p.DefaultTimelineID()+`","expected_revision":1,"ops":[{"op":"rename","name":"A改"}]}}`,
		`{"tool":"timeline_apply","args":{"timeline":"`+tl2.ID+`","expected_revision":1,"ops":[{"op":"rename","name":"B改"}]}}`,
		`{"final":{"summary":"两条都改了"}}`,
	)
	res, err := Run(context.Background(), testConfig(srv.URL), Options{Prompt: "两条都改名", Project: p.Manifest.Name})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.OK || res.Status != "succeeded" || res.Applied != 2 {
		t.Fatalf("result = %+v", res)
	}
	if len(res.TimelineChecks) != 2 {
		t.Fatalf("timelineChecks = %+v (want 2 timelines auto-checked)", res.TimelineChecks)
	}
	for name, rep := range res.TimelineChecks {
		if rep == nil || !rep.OK {
			t.Fatalf("timeline %q check = %+v", name, rep)
		}
	}
	res2, err := Run(context.Background(), testConfig(srv.URL), Options{Prompt: "再改一下第一条", Session: res.Session})
	_ = res2
	if err != nil {
		// fake server has no more replies; default final succeeds (no edits -> no check)
		t.Fatalf("follow-up: %v", err)
	}
	if res2.Session != res.Session || res2.Project != p.Manifest.Name {
		t.Fatalf("follow-up session/project = %+v", res2)
	}
}
