package gen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestGenerationJobTrackingAndResume(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	mp4 := []byte("fake-mp4-after-resume")
	var mu sync.Mutex
	createCalls := 0
	pollCalls := 0
	mode := "pending"
	stage := "queue 3"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			mu.Lock()
			createCalls++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"task-1","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/task-1":
			mu.Lock()
			pollCalls++
			m := mode
			st := stage
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if m == "succeeded" {
				_, _ = w.Write([]byte(`{"status":"succeeded","url":"http://` + r.Host + `/files/out.mp4"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"processing","stage":"` + st + `"}`))
		case r.URL.Path == "/files/out.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"sd": {Protocol: "seedance-mini1", APIKey: "k", BaseURL: srv.URL, Models: []string{"seedance-mini-1"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "sd", Model: "seedance-mini-1",
		Prompt: "a cat", Duration: 5, PollInterval: 10 * time.Millisecond, Timeout: 140 * time.Millisecond,
	}
	// Foreground run times out while the upstream task is still processing.
	res, err := Run(context.Background(), cfg, req)
	if err == nil || res == nil || res.Job == nil || res.Job.Status != jobs.StatusFailed {
		t.Fatalf("expected timeout failure, got res=%+v err=%v", res, err)
	}
	jobID := res.Job.ID
	store := jobs.NewStore(config.Home())
	job, lerr := store.Load(jobID)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if job.RemoteTaskID != "task-1" || len(job.Resume) == 0 || job.Status != jobs.StatusFailed || job.Error == "" {
		t.Fatalf("job after timeout = %+v", job)
	}
	if job.Stage != "queue 3" {
		t.Fatalf("job stage = %q, want queue 3", job.Stage)
	}
	if job.PID != 0 && job.FinishedAt == nil {
		t.Fatalf("failed job must have FinishedAt: %+v", job)
	}

	// Upstream finishes; resume keeps polling the same task and never re-creates.
	mu.Lock()
	mode = "succeeded"
	mu.Unlock()
	res, err = Resume(context.Background(), cfg, jobID, ResumeOptions{PollInterval: 10 * time.Millisecond, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if res.Status != protocol.StatusSucceeded || len(res.Assets) != 1 || res.Assets[0].MediaType != "video" {
		t.Fatalf("resume result = %+v", res)
	}
	mu.Lock()
	if createCalls != 1 {
		t.Fatalf("create calls = %d, resume must not create a new task", createCalls)
	}
	polls := pollCalls
	mu.Unlock()
	if polls < 2 {
		t.Fatalf("poll calls = %d", polls)
	}
	job, _ = store.Load(jobID)
	if job.Status != jobs.StatusSucceeded || len(job.Assets) != 1 || job.FinishedAt == nil || job.Error != "" {
		t.Fatalf("job after resume = %+v", job)
	}
	data, rerr := assets.NewStore(config.Home()).Read(job.Assets[0])
	if rerr != nil || string(data) != string(mp4) {
		t.Fatalf("stored asset = %q (%v)", string(data), rerr)
	}
	// Resuming a finished job is refused.
	if _, err := Resume(context.Background(), cfg, jobID, ResumeOptions{}); err == nil || !strings.Contains(err.Error(), "already succeeded") {
		t.Fatalf("resume succeeded job err = %v", err)
	}
	// A job that never reached the provider has nothing to resume.
	bare := jobs.Job{ID: jobs.NewID(), Kind: "generate", Status: jobs.StatusFailed, Capability: "video"}
	if err := store.Save(bare); err != nil {
		t.Fatal(err)
	}
	if _, err := Resume(context.Background(), cfg, bare.ID, ResumeOptions{}); err == nil || !strings.Contains(err.Error(), "no remote task to resume") {
		t.Fatalf("resume bare job err = %v", err)
	}
	if _, err := Resume(context.Background(), cfg, "job_missing", ResumeOptions{}); err == nil {
		t.Fatal("resume missing job must fail")
	}
}

func TestJobCancelAndInterrupted(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	// failed job with a remote task context: Cancel marks it canceled
	job := jobs.Job{ID: jobs.NewID(), Kind: "generate", Status: jobs.StatusFailed, Capability: "video"}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load()
	canceled, err := Cancel(context.Background(), cfg, job.ID)
	if err != nil || canceled.Status != jobs.StatusCanceled || canceled.FinishedAt == nil {
		t.Fatalf("cancel = %+v (%v)", canceled, err)
	}
	again, err := Cancel(context.Background(), cfg, job.ID)
	if err != nil || again.Status != jobs.StatusCanceled {
		t.Fatalf("cancel twice = %+v (%v)", again, err)
	}
	done := jobs.Job{ID: jobs.NewID(), Kind: "generate", Status: jobs.StatusSucceeded}
	if err := store.Save(done); err != nil {
		t.Fatal(err)
	}
	if _, err := Cancel(context.Background(), cfg, done.ID); err == nil || !strings.Contains(err.Error(), "already succeeded") {
		t.Fatalf("cancel succeeded job err = %v", err)
	}

	// a running job whose pid is dead loads as interrupted
	dead := jobs.Job{ID: jobs.NewID(), Kind: "generate", Status: jobs.StatusRunning, PID: 999999, Capability: "video", Stage: "processing"}
	if err := store.Save(dead); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(dead.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != jobs.StatusInterrupted || loaded.Stage != "processing" {
		t.Fatalf("dead running job = %+v", loaded)
	}
	// a running job owned by this (live) process stays running
	live := jobs.Job{ID: jobs.NewID(), Kind: "generate", Status: jobs.StatusRunning, PID: os.Getpid()}
	if err := store.Save(live); err != nil {
		t.Fatal(err)
	}
	loaded, _ = store.Load(live.ID)
	if loaded.Status != jobs.StatusRunning {
		t.Fatalf("live job = %+v", loaded)
	}
}

func TestSanitizeGenerationRequest(t *testing.T) {
	gr := protocol.GenerationRequest{
		Capability: protocol.CapabilityImage, Model: "m", Prompt: "p",
		ProviderOptions: map[string]map[string]any{"x": {"k": "v"}},
		Extra:           map[string]any{"e": 1},
		Images: []protocol.MediaReference{{
			Kind: "image", Role: "reference", Name: "a.png", MIMEType: "image/png",
			DataURL: "data:image/png;base64,AAAA", URL: "https://example.test/a.png", Order: 2,
		}},
		Inputs:   []protocol.MediaReference{{Kind: "image", DataURL: "data:image/png;base64,AAAA"}},
		Messages: []protocol.Message{{Role: "user", Content: "hello"}},
	}
	out := sanitizeGenerationRequest(gr)
	if out.Prompt != "p" || out.Model != "m" || out.Extra["e"] != 1 || out.ProviderOptions["x"]["k"] != "v" {
		t.Fatalf("kept fields lost: %+v", out)
	}
	if len(out.Images) != 1 || out.Images[0].DataURL != "" || out.Images[0].URL != "" {
		t.Fatalf("media payload not stripped: %+v", out.Images)
	}
	if out.Images[0].Role != "reference" || out.Images[0].Name != "a.png" || out.Images[0].Order != 2 {
		t.Fatalf("media metadata lost: %+v", out.Images[0])
	}
	if out.Messages != nil || len(out.Inputs) != 1 || out.Inputs[0].DataURL != "" {
		t.Fatalf("inputs/messages not sanitized: %+v %+v", out.Inputs, out.Messages)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "base64") {
		t.Fatalf("sanitized request still holds base64: %s", raw)
	}
	// original untouched
	if gr.Images[0].DataURL == "" {
		t.Fatal("sanitize mutated the original request")
	}
}
