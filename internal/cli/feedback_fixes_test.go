package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/genbg"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestGenOptValidationAndDryRunNamespaceNotes(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"mm": {Protocol: "vivat-api-minimax-video", APIKey: "k", BaseURL: "https://api.example", Models: []string{"minimax/MiniMax-H3-Max"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	base := []string{"gen", "video", "--dry-run", "--provider", "mm", "--model", "minimax/MiniMax-H3-Max", "--prompt", "a cat", "--duration", "5", "--json"}
	type planPayload struct {
		Plan struct {
			Notes []string       `json:"notes"`
			Body  map[string]any `json:"body"`
		} `json:"plan"`
	}
	runPlan := func(t *testing.T, extraArgs ...string) (int, planPayload, string, string) {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(append(append([]string{}, base...), extraArgs...), &out, &errb)
		var p planPayload
		_ = json.Unmarshal(out.Bytes(), &p)
		return code, p, out.String(), errb.String()
	}

	// Wrong providerOptions namespace: request succeeds but the dry-run plan
	// explains the namespace will be ignored.
	code, wrong, out, errOut := runPlan(t, "--opt", "providerOptions.maas-minimax-video.prompt_expansion_mode=disabled")
	if code != ExitOK {
		t.Fatalf("wrong namespace dry-run: %d out=%s err=%s", code, out, errOut)
	}
	joinedNotes := strings.Join(wrong.Plan.Notes, "\n")
	if !strings.Contains(joinedNotes, "does not match protocol") || !strings.Contains(joinedNotes, "--opt vivat-api-minimax-video.<key>=<value>") {
		t.Fatalf("missing namespace warning note: %q", joinedNotes)
	}
	if extra, _ := wrong.Plan.Body["extra"].(map[string]any); extra != nil && extra["prompt_expansion_mode"] != nil {
		t.Fatalf("wrong namespace should not populate body.extra: %#v", wrong.Plan.Body["extra"])
	}

	// Correct namespace works.
	code, right, out, errOut := runPlan(t, "--opt", "vivat-api-minimax-video.prompt_expansion_mode=disabled")
	if code != ExitOK {
		t.Fatalf("correct namespace dry-run: %d out=%s err=%s", code, out, errOut)
	}
	if extra, _ := right.Plan.Body["extra"].(map[string]any); extra["prompt_expansion_mode"] != "disabled" {
		t.Fatalf("body.extra = %#v", right.Plan.Body["extra"])
	}

	// --extra fallback works and appears in the dry-run wire body.
	code, extraPlan, out, errOut := runPlan(t, "--extra", "prompt_expansion_mode=quality")
	if code != ExitOK {
		t.Fatalf("--extra dry-run: %d out=%s err=%s", code, out, errOut)
	}
	if extra, _ := extraPlan.Plan.Body["extra"].(map[string]any); extra["prompt_expansion_mode"] != "quality" {
		t.Fatalf("--extra body.extra = %#v", extraPlan.Plan.Body["extra"])
	}

	// Bare --opt without namespace is rejected with an actionable message.
	var out2, err2 bytes.Buffer
	code = run(append(append([]string{}, base...), "--opt", "prompt_expansion_mode=disabled"), &out2, &err2)
	if code != ExitUsage || !strings.Contains(err2.String(), "<protocol-id>.<key>=<value>") {
		t.Fatalf("bare --opt: code=%d err=%s", code, err2.String())
	}
}

func TestBackgroundQuietPrintsOnlyJobID(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Setenv("VIVAT_GEN_INLINE", "")
	t.Setenv("VIVAT_TEST_HELPER", "1")
	oldExec := genbg.Executable
	genbg.Executable = os.Executable
	t.Cleanup(func() { genbg.Executable = oldExec })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"bg ok"}}],"usage":{"total_tokens":3}}`))
	}))
	defer srv.Close()
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := run([]string{"gen", "text", "--provider", "ds", "--model", "deepseek-chat", "--prompt", "hi", "--background", "--quiet"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("background quiet: code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	jobID := strings.TrimSpace(out.String())
	if !strings.HasPrefix(jobID, "job_") || strings.ContainsAny(jobID, " \t\r\n:") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("background --quiet should print only the job id, got %q", out.String())
	}
	if errb.Len() != 0 {
		t.Fatalf("background --quiet wrote stderr: %q", errb.String())
	}
	// Wait for the detached helper so the test leaves no running task behind.
	store := jobs.NewStore(config.Home())
	deadline := time.Now().Add(3 * time.Second)
	for {
		job, err := store.Load(jobID)
		if err == nil && job.Status == jobs.StatusSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("background job did not finish: %+v (%v)", job, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTaskListFiltersLimitAndShowTopLevel(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := jobs.NewStore(config.Home())
	base := time.Now().UTC()
	for _, j := range []jobs.Job{
		{ID: "job_f1", Kind: "generate", Status: jobs.StatusRunning, Provider: "p1", Model: "m1", Capability: "video", CreatedAt: base.Add(-3 * time.Minute)},
		{ID: "job_f2", Kind: "generate", Status: jobs.StatusSucceeded, Provider: "p1", Model: "m2", Capability: "video", CreatedAt: base.Add(-2 * time.Minute)},
		{ID: "job_f3", Kind: "generate", Status: jobs.StatusFailed, Provider: "p2", Model: "m1", Capability: "image", CreatedAt: base.Add(-1 * time.Minute)},
	} {
		if err := store.Save(j); err != nil {
			t.Fatal(err)
		}
	}
	var out, errb bytes.Buffer
	code := run([]string{"task", "list", "--provider", "p1", "--status", "running,succeeded", "--limit", "1", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("task list filtered: %d %s %s", code, out.String(), errb.String())
	}
	var list struct {
		Count int        `json:"count"`
		Total int        `json:"total"`
		Tasks []jobs.Job `json:"tasks"`
	}
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Count != 1 || list.Total != 2 || len(list.Tasks) != 1 || list.Tasks[0].ID != "job_f2" {
		t.Fatalf("filtered list = %+v", list)
	}
	out.Reset()
	errb.Reset()
	code = run([]string{"task", "list", "--capability", "image", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("capability filter = %d %s %s", code, out.String(), errb.String())
	}
	var capList struct {
		Count int        `json:"count"`
		Total int        `json:"total"`
		Tasks []jobs.Job `json:"tasks"`
	}
	if err := json.Unmarshal(out.Bytes(), &capList); err != nil || capList.Count != 1 || capList.Total != 1 || len(capList.Tasks) != 1 || capList.Tasks[0].ID != "job_f3" {
		t.Fatalf("capability filter = %d %s %s (%v)", code, out.String(), errb.String(), err)
	}

	// task show --json exposes id/status at the top level as well as inside task.
	out.Reset()
	errb.Reset()
	code = run([]string{"task", "show", "job_f3", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("task show: %d %s", code, errb.String())
	}
	var show map[string]any
	if err := json.Unmarshal(out.Bytes(), &show); err != nil {
		t.Fatal(err)
	}
	if show["id"] != "job_f3" || show["status"] != string(jobs.StatusFailed) || show["provider"] != "p2" {
		t.Fatalf("task show top-level = %#v", show)
	}
	taskObj, _ := show["task"].(map[string]any)
	if taskObj["id"] != "job_f3" || taskObj["status"] != string(jobs.StatusFailed) {
		t.Fatalf("task show nested task = %#v", taskObj)
	}
}

func TestAssetCLISortAndTraceMediaFlag(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	store := assets.NewStore(config.Home())
	a1, err := store.PutBytes([]byte("first"), "image/png", assets.Source{Kind: "upload", Name: "a.png"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	a2, err := store.PutBytes([]byte("second"), "image/png", assets.Source{Kind: "upload", Name: "b.png"})
	if err != nil {
		t.Fatal(err)
	}
	firstID := func(args ...string) string {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		if code != ExitOK {
			t.Fatalf("asset ls %v: %d %s %s", args, code, out.String(), errb.String())
		}
		var payload struct {
			Sort   string         `json:"sort"`
			Assets []assets.Asset `json:"assets"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Assets) != 1 {
			t.Fatalf("asset ls %v = %s", args, out.String())
		}
		return payload.Assets[0].ID
	}
	if got := firstID("asset", "ls", "--sort", "oldest", "--limit", "1", "--json"); got != a1.ID {
		t.Fatalf("oldest first = %s, want %s", got, a1.ID)
	}
	if got := firstID("asset", "ls", "--sort", "newest", "--limit", "1", "--json"); got != a2.ID {
		t.Fatalf("newest first = %s, want %s", got, a2.ID)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"asset", "ls", "--sort", "bogus", "--json"}, &out, &errb); code != ExitUsage {
		t.Fatalf("bogus sort: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"gen", "text", "--prompt", "hi", "--trace-media", "bogus"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "--trace-media must be") {
		t.Fatalf("bogus trace-media: code=%d err=%s", code, errb.String())
	}
}
