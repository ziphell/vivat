package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/jobs"
)

func TestDraftCLI(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	work := filepath.Join(t.TempDir(), "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"draft", "show", work, "--json"}, &out, &errb); code != ExitError || !strings.Contains(out.String(), "no draft.json") {
		t.Fatalf("show before init: %d %s", code, out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "init", work, "--name", "cut", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"format": "vivat.draft@1"`) {
		t.Fatalf("init: %d %s %s", code, out.String(), errb.String())
	}
	if _, err := os.Stat(filepath.Join(work, "draft.json")); err != nil {
		t.Fatal(err)
	}

	// add an existing asset
	src := filepath.Join(t.TempDir(), "shot.txt")
	if err := os.WriteFile(src, []byte("hello asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "add", src, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset add: %d %s", code, errb.String())
	}
	var addedAsset struct {
		Asset struct {
			ID string `json:"id"`
		} `json:"asset"`
	}
	if err := json.Unmarshal(out.Bytes(), &addedAsset); err != nil {
		t.Fatal(err)
	}
	assetID := addedAsset.Asset.ID

	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, assetID, "--role", "ref", "--note", "hero", "--select", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("add asset: %d %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `"id": "d1"`) || !strings.Contains(out.String(), `"selected": "d1"`) || !strings.Contains(out.String(), `"note": "hero"`) {
		t.Fatalf("add asset payload = %s", out.String())
	}

	// add a plain file → imported to the asset library, referenced by id
	localFile := filepath.Join(work, "draft-src.txt")
	if err := os.WriteFile(localFile, []byte("from workdir"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, localFile, "--role", "take", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("add file: %d %s %s", code, out.String(), errb.String())
	}
	var filePayload struct {
		Entry struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Asset string `json:"asset"`
		} `json:"entry"`
		Imported struct {
			ID string `json:"id"`
		} `json:"imported"`
	}
	if err := json.Unmarshal(out.Bytes(), &filePayload); err != nil {
		t.Fatal(err)
	}
	if filePayload.Entry.ID != "d2" || filePayload.Entry.Kind != "asset" || filePayload.Entry.Asset == "" || filePayload.Imported.ID != filePayload.Entry.Asset {
		t.Fatalf("file payload = %+v", filePayload)
	}
	// the draft keeps no media copy
	entries, _ := os.ReadDir(work)
	for _, e := range entries {
		if e.Name() != "draft.json" && e.Name() != "draft-src.txt" {
			t.Fatalf("unexpected file in draft dir: %s", e.Name())
		}
	}

	// add a timeline directory (stored relative)
	cut := filepath.Join(work, "cut")
	if err := os.MkdirAll(cut, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cut, "index.tlml.html"), []byte(`<timeline width="64" height="64"></timeline>`), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, cut, "--role", "final", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"path": "cut"`) {
		t.Fatalf("add timeline: %d %s %s", code, out.String(), errb.String())
	}
	// add a job
	jobStore := jobs.NewStore(config.Home())
	jobID := "job_test_1"
	if err := jobStore.Save(jobs.Job{ID: jobID, Kind: "generate", Status: jobs.StatusSucceeded, Assets: []string{assetID}}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, jobID, "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"job": "job_test_1"`) {
		t.Fatalf("add job: %d %s %s", code, out.String(), errb.String())
	}

	// show resolves everything
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "show", work, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("show: %d %s", code, errb.String())
	}
	var shown struct {
		OK       bool   `json:"ok"`
		Selected string `json:"selected"`
		Count    int    `json:"count"`
		Items    []struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			MediaType string `json:"mediaType"`
			JobStatus string `json:"jobStatus"`
			Missing   bool   `json:"missing"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &shown); err != nil {
		t.Fatalf("show json: %v\n%s", err, out.String())
	}
	if !shown.OK || shown.Selected != "d1" || shown.Count != 4 || len(shown.Items) != 4 {
		t.Fatalf("show = %+v", shown)
	}
	if shown.Items[0].MediaType == "" || shown.Items[0].Missing || shown.Items[1].MediaType != "text" || shown.Items[1].Missing {
		t.Fatalf("asset items = %+v", shown.Items[:2])
	}
	if shown.Items[2].Kind != "timeline" || shown.Items[2].Missing || shown.Items[3].JobStatus != "succeeded" || shown.Items[3].Missing {
		t.Fatalf("timeline/job items = %+v", shown.Items[2:])
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "show", work}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "> d1") || !strings.Contains(out.String(), "hero") {
		t.Fatalf("show text: %d %s", code, out.String())
	}

	// pick / rm (asset survives rm)
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "pick", work, "d2", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"selected": "d2"`) {
		t.Fatalf("pick: %d %s", code, out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "rm", work, "d2", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"id": "d2"`) || !strings.Contains(out.String(), `"selected": ""`) {
		t.Fatalf("rm: %d %s", code, out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"asset", "show", filePayload.Entry.Asset, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("asset should survive draft rm: %d %s", code, errb.String())
	}
	// errors
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, "asset_nope"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no asset asset_nope") {
		t.Fatalf("add missing asset: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "add", work, filepath.Join(work, "nope.bin")}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "not an asset id") {
		t.Fatalf("add missing path: %d %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"draft", "pick", work, "d99"}, &out, &errb); code != ExitError || !strings.Contains(errb.String(), "no item") {
		t.Fatalf("pick unknown: %d %s", code, errb.String())
	}
}

func TestTmpAndLocalStorageGC(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"tmp", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("tmp: %d %s", code, errb.String())
	}
	var tmp1 struct {
		Path string `json:"path"`
		Root string `json:"root"`
	}
	if err := json.Unmarshal(out.Bytes(), &tmp1); err != nil || tmp1.Path == "" || !strings.HasPrefix(tmp1.Path, tmp1.Root) {
		t.Fatalf("tmp payload = %+v (%v)", tmp1, err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"tmp"}, &out, &errb); code != ExitOK {
		t.Fatalf("tmp2: %d %s", code, errb.String())
	}
	tmp2 := strings.TrimSpace(out.String())
	if tmp2 == tmp1.Path {
		t.Fatal("each tmp call must create a new run directory")
	}
	// age the first run and put a file in it
	if err := os.WriteFile(filepath.Join(tmp1.Path, "scratch.bin"), bytes.Repeat([]byte("x"), 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(filepath.Join(tmp1.Path, "scratch.bin"), old, old)
	_ = os.Chtimes(tmp1.Path, old, old)

	// an old finished export job and an old running job owned by a live process
	if err := os.MkdirAll(exportjob.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	oldJob := filepath.Join(exportjob.Dir(), "exp-old.json")
	oldLog := filepath.Join(exportjob.Dir(), "exp-old.log")
	if err := exportjob.Save(oldJob, map[string]any{"id": "exp-old", "status": "completed", "preset": "project"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldLog, []byte("log"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(oldJob, old, old)
	_ = os.Chtimes(oldLog, old, old)
	liveJob := filepath.Join(exportjob.Dir(), "exp-live.json")
	if err := exportjob.Save(liveJob, map[string]any{"id": "exp-live", "status": "running", "preset": "project", "pid": os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(liveJob, old, old)

	// dry-run: reports, deletes nothing
	out.Reset()
	errb.Reset()
	if code := run([]string{"storage", "gc", "--dry-run", "--export-jobs-max-age", "24h", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("gc dry-run: %d %s", code, errb.String())
	}
	var gc struct {
		OK     bool `json:"ok"`
		DryRun bool `json:"dryRun"`
		Local  struct {
			TmpRemoved        []string `json:"tmpRemoved"`
			TmpFreedBytes     int64    `json:"tmpFreedBytes"`
			ExportJobsRemoved []string `json:"exportJobsRemoved"`
			ExportJobsSkipped int      `json:"exportJobsSkipped"`
		} `json:"local"`
	}
	if err := json.Unmarshal(out.Bytes(), &gc); err != nil {
		t.Fatalf("gc json: %v\n%s", err, out.String())
	}
	if !gc.OK || !gc.DryRun || len(gc.Local.TmpRemoved) != 1 || gc.Local.TmpRemoved[0] != tmp1.Path || gc.Local.TmpFreedBytes != 1024 {
		t.Fatalf("gc dry-run = %+v", gc)
	}
	if len(gc.Local.ExportJobsRemoved) != 1 || gc.Local.ExportJobsRemoved[0] != "exp-old" || gc.Local.ExportJobsSkipped < 1 {
		t.Fatalf("gc export jobs = %+v", gc.Local)
	}
	if _, err := os.Stat(tmp1.Path); err != nil {
		t.Fatal("dry-run must not delete tmp")
	}
	if _, err := os.Stat(oldJob); err != nil {
		t.Fatal("dry-run must not delete export job")
	}

	// real gc removes the old run + old job files, keeps the fresh run and the running job
	out.Reset()
	errb.Reset()
	if code := run([]string{"storage", "gc", "--export-jobs-max-age", "24h", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("gc: %d %s", code, errb.String())
	}
	if _, err := os.Stat(tmp1.Path); !os.IsNotExist(err) {
		t.Fatalf("old tmp run still exists: %v", err)
	}
	if _, err := os.Stat(tmp2); err != nil {
		t.Fatalf("fresh tmp run must survive: %v", err)
	}
	if _, err := os.Stat(oldJob); !os.IsNotExist(err) {
		t.Fatal("old export job record must be removed")
	}
	if _, err := os.Stat(oldLog); !os.IsNotExist(err) {
		t.Fatal("old export job log must be removed")
	}
	if _, err := os.Stat(liveJob); err != nil {
		t.Fatal("running export job must survive gc")
	}

	// status reports the local section even without object storage
	out.Reset()
	errb.Reset()
	if code := run([]string{"storage", "status", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"local"`) || !strings.Contains(out.String(), `"tmpRuns": 1`) {
		t.Fatalf("status: %d %s", code, out.String())
	}
}
