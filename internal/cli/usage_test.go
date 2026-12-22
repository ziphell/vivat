package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
)

func TestUsageCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := jobs.NewStore(home)
	dec := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local).UTC()
	nov := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local).UTC()
	save := func(id, status, provider, model string, created time.Time, billing *jobs.Billing) {
		t.Helper()
		job := jobs.Job{
			ID: id, Kind: "generate", Capability: "audio", Status: status,
			Provider: provider, Model: model, CreatedAt: created, Billing: billing,
		}
		if err := store.Save(job); err != nil {
			t.Fatal(err)
		}
	}
	save("j1", jobs.StatusSucceeded, "ark-main", "doubao-seed-audio-1-5", dec, &jobs.Billing{Status: pricing.StatusComputed, Currency: "CNY", CostMicros: 1500000, Cost: "1.5"})
	save("j2", jobs.StatusSucceeded, "ark-main", "doubao-seed-audio-1-5", dec, &jobs.Billing{Status: pricing.StatusComputed, Currency: "CNY", CostMicros: 500000, Cost: "0.5"})
	save("j3", jobs.StatusSucceeded, "ark-main", "other-model", dec, &jobs.Billing{Status: pricing.StatusPartial, Currency: "CNY", CostMicros: 100000, Cost: "0.1", Missing: []string{"outputPerMillion"}})
	save("j4", jobs.StatusSucceeded, "ark-main", "other-model", dec, &jobs.Billing{Status: pricing.StatusUnpriced})
	save("j5", jobs.StatusSucceeded, "ark-main", "no-price-model", dec, nil)
	save("j6", jobs.StatusFailed, "ark-main", "doubao-seed-audio-1-5", dec, nil)
	save("j7", jobs.StatusSucceeded, "ark-main", "doubao-seed-audio-1-5", nov, &jobs.Billing{Status: pricing.StatusComputed, Currency: "CNY", CostMicros: 2000000, Cost: "2"})
	save("j8", jobs.StatusSucceeded, "other-provider", "m", dec, &jobs.Billing{Status: pricing.StatusComputed, Currency: "CNY", CostMicros: 400000, Cost: "0.4"})

	type usagePayload struct {
		TotalMicrocredits int64  `json:"totalMicrocredits"`
		TotalCost         string `json:"totalCost"`
		Jobs              int    `json:"jobs"`
		Succeeded         int    `json:"succeeded"`
		Priced            int    `json:"priced"`
		Partial           int    `json:"partial"`
		Unpriced          int    `json:"unpriced"`
		Unbilled          int    `json:"unbilled"`
		Items             []struct {
			Key              string `json:"key"`
			Jobs             int    `json:"jobs"`
			CostMicrocredits int64  `json:"costMicrocredits"`
			Partial          int    `json:"partial"`
		} `json:"items"`
	}

	var out, errb bytes.Buffer
	if code := run([]string{"usage", "--month", "2026-12", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage exit = %d: %s", code, errb.String())
	}
	var payload usagePayload
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode usage: %v\n%s", err, out.String())
	}
	if payload.Jobs != 7 || payload.Succeeded != 6 || payload.Priced != 4 || payload.Partial != 1 || payload.Unpriced != 1 || payload.Unbilled != 1 {
		t.Fatalf("counts = %+v", payload)
	}
	if payload.TotalMicrocredits != 2500000 || payload.TotalCost != "2.5" {
		t.Fatalf("total = %d %q, want 2500000 2.5", payload.TotalMicrocredits, payload.TotalCost)
	}
	if len(payload.Items) != 3 || payload.Items[0].Key != "ark-main/doubao-seed-audio-1-5" || payload.Items[0].Jobs != 2 || payload.Items[0].CostMicrocredits != 2000000 {
		t.Fatalf("items = %+v", payload.Items)
	}
	// partial model item is flagged
	foundPartial := false
	for _, item := range payload.Items {
		if item.Key == "ark-main/other-model" && item.Partial == 1 {
			foundPartial = true
		}
	}
	if !foundPartial {
		t.Fatalf("partial item missing: %+v", payload.Items)
	}

	// provider filter
	out.Reset()
	if code := run([]string{"usage", "--month", "2026-12", "--provider", "other-provider", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage provider filter exit = %d", code)
	}
	payload = usagePayload{}
	_ = json.Unmarshal(out.Bytes(), &payload)
	if payload.TotalMicrocredits != 400000 || payload.Priced != 1 || payload.Jobs != 1 {
		t.Fatalf("provider filter = %+v", payload)
	}

	// month filter
	out.Reset()
	if code := run([]string{"usage", "--month", "2026-11", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage month filter exit = %d", code)
	}
	payload = usagePayload{}
	_ = json.Unmarshal(out.Bytes(), &payload)
	if payload.TotalMicrocredits != 2000000 || payload.Jobs != 1 {
		t.Fatalf("month filter = %+v", payload)
	}

	// text output
	out.Reset()
	if code := run([]string{"usage", "--month", "2026-12"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage text exit = %d: %s", code, errb.String())
	}
	text := out.String()
	for _, want := range []string{"usage 2026-12", "2.5 CNY", "ark-main/doubao-seed-audio-1-5", "unpriced: 1", "partial: 1", "no billing record: 1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("usage text missing %q:\n%s", want, text)
		}
	}
}

func TestUsageCommandRejectsBadFlags(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	var out, errb bytes.Buffer
	if code := run([]string{"usage", "--month", "2026-12", "--since", "2026-12-01"}, &out, &errb); code != ExitUsage {
		t.Fatalf("month+since exit = %d, want %d", code, ExitUsage)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"usage", "--month", "2026-13"}, &out, &errb); code != ExitUsage {
		t.Fatalf("bad month exit = %d, want %d", code, ExitUsage)
	}
}
