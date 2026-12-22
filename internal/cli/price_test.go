package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
)

const cliPricePack = `{
  "schemaVersion": 1,
  "name": "volcengine-ark-seed-audio",
  "currency": "CNY",
  "updatedAt": "2026-12-21",
  "entries": {
    "volcengine-ark-audio/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": ["t2a", "ta2a", "ti2a"]}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 1.0},
        {"match": {"mode": "video_ref"}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 6.0}
      ]
    },
    "volcengine-ark-audio-separate/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": "separate"}, "meter": "track_seconds", "unit": "per_minute", "unitPrice": 0.35}
      ]
    }
  }
}`

func TestPriceCommands(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	src := filepath.Join(t.TempDir(), "seed-audio.json")
	if err := os.WriteFile(src, []byte(cliPricePack), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	if code := run([]string{"price", "validate", src, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("validate exit %d: %s", code, errb.String())
	}
	var validated struct {
		OK    bool `json:"ok"`
		Packs []struct {
			Name  string `json:"name"`
			Tiers int    `json:"tiers"`
		} `json:"packs"`
	}
	if err := json.Unmarshal(out.Bytes(), &validated); err != nil || !validated.OK || len(validated.Packs) != 1 || validated.Packs[0].Tiers != 3 {
		t.Fatalf("validate payload = %s (err %v)", out.String(), err)
	}

	out.Reset()
	if code := run([]string{"price", "add", src, "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("add exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `"ok": true`) {
		t.Fatalf("add payload = %s", out.String())
	}

	out.Reset()
	if code := run([]string{"price", "list", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("list exit %d", code)
	}
	if !strings.Contains(out.String(), "volcengine-ark-seed-audio") {
		t.Fatalf("list payload = %s", out.String())
	}

	out.Reset()
	if code := run([]string{"price", "show", "volcengine-ark-audio-separate", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("show exit %d", code)
	}
	if !strings.Contains(out.String(), "track_seconds") {
		t.Fatalf("show payload = %s", out.String())
	}

	out.Reset()
	if code := run([]string{
		"price", "test", "volcengine-ark-audio/doubao-seed-audio-1-5-261128",
		"--usage", `{"duration_ms":90000}`, "--mode", "video_ref", "--json",
	}, &out, &errb); code != ExitOK {
		t.Fatalf("test exit %d: %s", code, errb.String())
	}
	var tested struct {
		OK     bool `json:"ok"`
		Result struct {
			Status       string `json:"status"`
			Microcredits int64  `json:"microcredits"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &tested); err != nil || !tested.OK || tested.Result.Status != "computed" || tested.Result.Microcredits != 9000000 {
		t.Fatalf("test payload = %s (err %v)", out.String(), err)
	}

	out.Reset()
	if code := run([]string{"price", "remove", "volcengine-ark-seed-audio", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("remove exit %d: %s", code, errb.String())
	}
	out.Reset()
	if code := run([]string{"price", "list", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"count": 0`) {
		t.Fatalf("list after remove = %s", out.String())
	}
}

func TestPriceValidateRejectsBrokenPack(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"schemaVersion":1,"name":"bad","entries":{"a/b":{"tiers":[{"unitPrice":1}]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"price", "validate", bad, "--json"}, &out, &errb); code != ExitError {
		t.Fatalf("exit = %d, want %d (out=%s err=%s)", code, ExitError, out.String(), errb.String())
	}
}

func TestTaskShowDisplaysBilling(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := jobs.NewStore(home)
	job := jobs.Job{
		ID: "job_cost", Kind: "generate", Capability: "audio", Status: jobs.StatusSucceeded,
		Provider: "ark-main", Model: "doubao-seed-audio-1-5-261128", CreatedAt: time.Now().UTC(),
		Billing: &jobs.Billing{Status: "computed", Currency: "CNY", CostMicros: 1500000, Cost: "1.5", Mode: "t2a", Pack: "volcengine-ark-seed-audio"},
	}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"task", "show", "job_cost"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	text := out.String()
	if !strings.Contains(text, "billing:") || !strings.Contains(text, "1.5 CNY") || !strings.Contains(text, "mode t2a") {
		t.Fatalf("task show = %s", text)
	}
	out.Reset()
	if code := run([]string{"task", "list"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), "cost=1.5 CNY") {
		t.Fatalf("task list = %s", out.String())
	}
}
