package cli

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestStoryCreateExpressionCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "ep01")
	code, out, errOut := runCLI(t, "story", "create", dir, "--name", "别关机", "--expression", "删除一个东西，和失去一个人不是一回事。", "--json")
	if code != ExitOK {
		t.Fatalf("create exit = %d stderr = %s", code, errOut)
	}
	var created struct {
		OK         bool   `json:"ok"`
		Expression string `json:"expression"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil || !created.OK || created.Expression == "" {
		t.Fatalf("create payload = %s (%v)", out, err)
	}
	code, out, errOut = runCLI(t, "story", "show", dir, "--json")
	if code != ExitOK {
		t.Fatalf("show exit = %d stderr = %s", code, errOut)
	}
	var shown struct {
		Expression string `json:"expression"`
	}
	if err := json.Unmarshal([]byte(out), &shown); err != nil || shown.Expression != "删除一个东西，和失去一个人不是一回事。" {
		t.Fatalf("show expression = %s (%v)", out, err)
	}
	// set_meta updates it through apply.
	if code, _, errOut := runCLI(t, "story", "apply", dir, "--ops", `{"op":"set_meta","expression":"改写成一句更狠的。"}`, "--json"); code != ExitOK {
		t.Fatalf("set_meta expression exit = %d stderr = %s", code, errOut)
	}
	code, out, _ = runCLI(t, "story", "show", dir, "--full", "--json")
	var full struct {
		Document struct {
			Expression string `json:"expression"`
		} `json:"document"`
	}
	if err := json.Unmarshal([]byte(out), &full); err != nil || full.Document.Expression != "改写成一句更狠的。" {
		t.Fatalf("full document expression = %s (%v)", out, err)
	}
}
