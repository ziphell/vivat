package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetDeleteCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hello asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"asset", "add", file, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add: %d %s", code, errb.String())
	}
	var added struct {
		Asset struct {
			ID string `json:"id"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &added); err != nil || added.Asset.ID == "" {
		t.Fatalf("asset add JSON = %s (%v)", out.String(), err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "delete", added.Asset.ID, "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"ok": true`) {
		t.Fatalf("asset delete: %d %s %s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "show", added.Asset.ID, "--json"}, &out, &errb); code == ExitOK {
		t.Fatalf("asset still present after delete: %s", out.String())
	}
}
