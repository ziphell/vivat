package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/vindex"
)

func TestEmbedIndexAndSearchEmptyLibraryCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	runCLI := func(args ...string) (int, string, string) {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		return code, out.String(), errb.String()
	}

	// Index an empty library: nothing to embed, empty index written.
	code, out, errs := runCLI("embed", "index", "--json")
	if code != ExitOK {
		t.Fatalf("embed index: code=%d err=%s", code, errs)
	}
	var idxRes map[string]any
	if err := json.Unmarshal([]byte(out), &idxRes); err != nil {
		t.Fatalf("embed index JSON: %v (%s)", err, out)
	}
	if idxRes["ok"] != true || idxRes["records"].(float64) != 0 || idxRes["model"] != embed.DefaultModel || idxRes["dim"].(float64) != 256 {
		t.Fatalf("embed index result = %v", idxRes)
	}
	if !strings.HasSuffix(idxRes["index"].(string), "assets.idx") {
		t.Fatalf("index path = %v", idxRes["index"])
	}

	// Status shows the index state.
	code, out, _ = runCLI("embed", "status", "--json")
	if code != ExitOK || !strings.Contains(out, `"index"`) || !strings.Contains(out, `"exists": true`) && !strings.Contains(out, `"exists":true`) {
		t.Fatalf("embed status JSON: code=%d out=%s", code, out)
	}

	// Searching an empty index fails with the build hint (no embedding call).
	code, out, errs = runCLI("asset", "search", "红色方块", "--json")
	if code != ExitError || !strings.Contains(out, "vivat embed index") {
		t.Fatalf("asset search empty index: code=%d out=%s err=%s", code, out, errs)
	}
	// Same through `vivat embed search` (non-JSON error goes to stderr).
	if code, _, errs := runCLI("embed", "search", "x"); code != ExitError || !strings.Contains(errs, "vivat embed index") {
		t.Fatalf("embed search empty index: code=%d errs=%s", code, errs)
	}
	// Missing query is a usage error.
	if code, _, errs := runCLI("asset", "search"); code != ExitUsage || !strings.Contains(errs, "usage") {
		t.Fatalf("asset search without query: code=%d errs=%q", code, errs)
	}
	// Out-of-range min-score / mixing text with --image are usage errors.
	if code, _, _ := runCLI("asset", "search", "x", "--min-score", "2"); code != ExitUsage {
		t.Fatalf("asset search --min-score 2: code=%d", code)
	}
	if code, _, _ := runCLI("asset", "search", "x", "--image", "asset:a"); code != ExitUsage {
		t.Fatalf("asset search with query and --image: code=%d", code)
	}
}

func TestEmbedStatusIncludesIndexInfo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	// Sync an empty library (no embedding call) to create an empty index.
	if _, _, err := vindex.Sync(context.Background(), home, func(context.Context, embed.Job, embed.Options) (*embed.Result, error) {
		return nil, errors.New("embedder should not be called for an empty library")
	}, vindex.SyncOptions{}); err != nil {
		t.Fatalf("sync empty library: %v", err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"embed", "status", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("embed status: code=%d err=%s", code, errb.String())
	}
	var payload struct {
		Index vindex.Info `json:"index"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("status JSON: %v (%s)", err, out.String())
	}
	if !payload.Index.Exists || payload.Index.Records != 0 || payload.Index.Dim != 256 {
		t.Fatalf("index info = %+v", payload.Index)
	}
}
