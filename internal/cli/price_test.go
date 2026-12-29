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
    },
    "volcengine-ark-video-dubbing/doubao-seed-audio-1-5-261128": {
      "tiers": [
        {"match": {"mode": "dubbing"}, "meter": "audio_out_seconds", "unit": "per_minute", "unitPrice": 4.0}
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
	if err := json.Unmarshal(out.Bytes(), &validated); err != nil || !validated.OK || len(validated.Packs) != 1 || validated.Packs[0].Tiers != 4 {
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

func TestPriceRateCommands(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	type ratesPayload struct {
		AnchorCurrency string `json:"anchorCurrency"`
		Currency       string `json:"currency"`
		CurrencySource string `json:"currencySource"`
		Rates          []struct {
			Currency string  `json:"currency"`
			PerUSD   float64 `json:"perUSD"`
			Source   string  `json:"source"`
		} `json:"rates"`
	}
	readRates := func(t *testing.T) ratesPayload {
		t.Helper()
		var out, errb bytes.Buffer
		if code := run([]string{"price", "rates", "--json"}, &out, &errb); code != ExitOK {
			t.Fatalf("price rates exit %d: %s", code, errb.String())
		}
		var p ratesPayload
		if err := json.Unmarshal(out.Bytes(), &p); err != nil {
			t.Fatalf("decode rates: %v\n%s", err, out.String())
		}
		return p
	}
	p := readRates(t)
	if p.AnchorCurrency != "USD" || p.Currency != "USD" || p.CurrencySource != "default" ||
		len(p.Rates) != 1 || p.Rates[0].Currency != "CNY" || p.Rates[0].PerUSD != 7.2 || p.Rates[0].Source != "builtin" {
		t.Fatalf("default rates = %+v", p)
	}

	var out, errb bytes.Buffer
	if code := run([]string{"price", "rate", "CNY", "7.0", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("rate set exit %d: %s", code, errb.String())
	}
	p = readRates(t)
	if p.Rates[0].PerUSD != 7.0 || p.Rates[0].Source != "config" {
		t.Fatalf("configured rates = %+v", p)
	}

	for _, args := range [][]string{
		{"price", "rate", "USD", "1"},
		{"price", "rate", "CNY", "0"},
		{"price", "rate", "cny1", "7"},
	} {
		out.Reset()
		errb.Reset()
		if code := run(args, &out, &errb); code != ExitUsage {
			t.Fatalf("%v exit = %d, want %d", args, code, ExitUsage)
		}
	}

	// Setting the primary currency requires an existing rate for that currency.
	out.Reset()
	errb.Reset()
	if code := run([]string{"price", "currency", "EUR"}, &out, &errb); code != ExitError {
		t.Fatalf("EUR currency without rate exit = %d, want %d", code, ExitError)
	}
	if !strings.Contains(errb.String(), "price rate EUR") {
		t.Fatalf("EUR currency error = %s", errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"price", "rate", "EUR", "0.9", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("EUR rate set exit %d: %s", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"price", "currency", "EUR", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("EUR currency set exit %d: %s", code, errb.String())
	}
	p = readRates(t)
	if p.Currency != "EUR" || p.CurrencySource != "config" {
		t.Fatalf("primary after change = %+v", p)
	}
	perUSD := map[string]float64{}
	for _, row := range p.Rates {
		perUSD[row.Currency] = row.PerUSD
	}
	// Rates stay USD-anchored (not inverted) when the primary currency changes.
	if perUSD["CNY"] != 7.0 || perUSD["EUR"] != 0.9 {
		t.Fatalf("rates after primary change = %v", perUSD)
	}

	// CNY (built-in rate) can be selected as primary out of the box.
	out.Reset()
	errb.Reset()
	if code := run([]string{"price", "currency", "CNY", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("CNY currency set exit %d: %s", code, errb.String())
	}
	p = readRates(t)
	if p.Currency != "CNY" || p.CurrencySource != "config" {
		t.Fatalf("primary after CNY change = %+v", p)
	}
	if p.Rates[0].PerUSD <= 0 || p.Rates[len(p.Rates)-1].PerUSD <= 0 {
		t.Fatalf("rates invalid: %+v", p.Rates)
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
