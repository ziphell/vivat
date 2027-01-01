package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func TestEditCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	replies := []string{
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"CLI Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Renamed from CLI."}}`,
	}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := replies[idx]
		if idx < len(replies)-1 {
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}}}})
	}))
	defer srv.Close()
	if err := config.Save(&config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	p, err := project.CreateNamed("CLIEdit", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := p.Timeline(p.DefaultTimelineID())
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIBuf("edit", ref.SourcePath, "rename", "it", "--json")
	if code != ExitOK {
		t.Fatalf("edit exit=%d stderr=%s out=%s", code, errOut, out)
	}
	var payload struct {
		OK      bool   `json:"ok"`
		Status  string `json:"status"`
		Summary string `json:"summary"`
		Thread  string `json:"thread"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("edit json: %v\n%s", err, out)
	}
	if !payload.OK || payload.Status != "succeeded" || payload.Thread == "" || !strings.Contains(payload.Summary, "Renamed from CLI") {
		t.Fatalf("edit payload = %+v (%s)", payload, out)
	}
	doc, _, err := timeline.Load(ref.SourcePath)
	if err != nil || doc.Name != "CLI Cut" || doc.Revision != 2 {
		t.Fatalf("edited timeline: %+v err=%v", doc, err)
	}
}

func TestEditCLICreatesNewTimelineInProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	replies := []string{
		`{"tool":"timeline_apply","args":{"expected_revision":1,"ops":[{"op":"rename","name":"CLI New Cut"}]}}`,
		`{"tool":"timeline_check","args":{}}`,
		`{"final":{"summary":"Created a new timeline via CLI."}}`,
	}
	idx := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := replies[idx]
		if idx < len(replies)-1 {
			idx++
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}}}})
	}))
	defer srv.Close()
	if err := config.Save(&config.Config{
		Models: config.Models{Defaults: map[string]string{"text": "ds/deepseek-chat"}},
		Providers: map[string]config.Provider{
			"ds": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"deepseek-chat"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	p, err := project.CreateNamed("CLIProject", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLIBuf("edit", "--project", p.Manifest.Name, "--timeline", "新的一集", "新建时间线", "--json")
	if code != ExitOK {
		t.Fatalf("edit create exit=%d stderr=%s out=%s", code, errOut, out)
	}
	var payload struct {
		OK       bool   `json:"ok"`
		Created  bool   `json:"created"`
		Timeline string `json:"timeline"`
		Path     string `json:"path"`
		Thread   string `json:"thread"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("edit create json: %v\n%s", err, out)
	}
	if !payload.OK || !payload.Created || payload.Timeline != "新的一集" || payload.Path == "" || payload.Thread == "" {
		t.Fatalf("edit create payload = %+v (%s)", payload, out)
	}
	reloaded, err := project.ResolveStoredProject(p.Manifest.Name)
	if err != nil || len(reloaded.Info().Timelines) != 2 {
		t.Fatalf("project timelines = %+v err=%v", reloaded, err)
	}
	doc, _, err := timeline.Load(payload.Path)
	if err != nil || doc.Name != "CLI New Cut" || doc.Revision != 2 {
		t.Fatalf("created timeline = %+v err=%v", doc, err)
	}
}
