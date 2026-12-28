package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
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
		Currency          string `json:"currency"`
		TotalMicrocredits int64  `json:"totalMicrocredits"`
		TotalCost         string `json:"totalCost"`
		Totals            []struct {
			Currency         string `json:"currency"`
			Microcredits     int64  `json:"microcredits"`
			Cost             string `json:"cost"`
			BaseMicrocredits int64  `json:"baseMicrocredits"`
			BaseCost         string `json:"baseCost"`
		} `json:"totals"`
		Unconverted []string `json:"unconverted"`
		Jobs        int      `json:"jobs"`
		Succeeded   int      `json:"succeeded"`
		Priced      int      `json:"priced"`
		Partial     int      `json:"partial"`
		Unpriced    int      `json:"unpriced"`
		Unbilled    int      `json:"unbilled"`
		Items       []struct {
			Key              string `json:"key"`
			Currency         string `json:"currency"`
			Jobs             int    `json:"jobs"`
			CostMicrocredits int64  `json:"costMicrocredits"`
			Cost             string `json:"cost"`
			BaseMicrocredits int64  `json:"baseMicrocredits"`
			BaseCost         string `json:"baseCost"`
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
	// 总计按端侧基准币种 USD 汇总：2.5 CNY / 7.2 ≈ 0.347222 USD；item 保留原生 CNY。
	if payload.Currency != "USD" {
		t.Fatalf("currency = %q, want USD", payload.Currency)
	}
	if payload.TotalMicrocredits != 347222 || payload.TotalCost != "0.347222" {
		t.Fatalf("total = %d %q, want 347222 0.347222", payload.TotalMicrocredits, payload.TotalCost)
	}
	if len(payload.Totals) != 1 || payload.Totals[0].Currency != "CNY" || payload.Totals[0].Microcredits != 2500000 || payload.Totals[0].Cost != "2.5" || payload.Totals[0].BaseCost != "0.347222" {
		t.Fatalf("totals = %+v", payload.Totals)
	}
	if len(payload.Items) != 3 || payload.Items[0].Key != "ark-main/doubao-seed-audio-1-5" || payload.Items[0].Jobs != 2 || payload.Items[0].CostMicrocredits != 2000000 {
		t.Fatalf("items = %+v", payload.Items)
	}
	if payload.Items[0].Currency != "CNY" || payload.Items[0].Cost != "2" || payload.Items[0].BaseMicrocredits != 277778 || payload.Items[0].BaseCost != "0.277778" {
		t.Fatalf("first item = %+v", payload.Items[0])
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
	if payload.TotalMicrocredits != 55556 || payload.Priced != 1 || payload.Jobs != 1 {
		t.Fatalf("provider filter = %+v", payload)
	}

	// month filter
	out.Reset()
	if code := run([]string{"usage", "--month", "2026-11", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage month filter exit = %d", code)
	}
	payload = usagePayload{}
	_ = json.Unmarshal(out.Bytes(), &payload)
	if payload.TotalMicrocredits != 277778 || payload.Jobs != 1 {
		t.Fatalf("month filter = %+v", payload)
	}

	// text output
	out.Reset()
	if code := run([]string{"usage", "--month", "2026-12"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage text exit = %d: %s", code, errb.String())
	}
	text := out.String()
	for _, want := range []string{"usage 2026-12", "0.347222 USD", "2 CNY (≈ 0.277778 USD)", "ark-main/doubao-seed-audio-1-5", "unpriced: 1", "partial: 1", "no billing record: 1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("usage text missing %q:\n%s", want, text)
		}
	}
}

func TestUsageCommandMixedCurrencies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	store := jobs.NewStore(home)
	dec := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local).UTC()
	save := func(id, provider, model, currency string, micros int64) {
		t.Helper()
		job := jobs.Job{
			ID: id, Kind: "generate", Capability: "text", Status: jobs.StatusSucceeded,
			Provider: provider, Model: model, CreatedAt: dec,
			Billing: &jobs.Billing{Status: pricing.StatusComputed, Currency: currency, CostMicros: micros},
		}
		if err := store.Save(job); err != nil {
			t.Fatal(err)
		}
	}
	save("u1", "vivat-api", "text-model", "USD", 1_000_000)
	save("c1", "ark-main", "audio-model", "CNY", 720_000)
	save("e1", "eu-provider", "eu-model", "EUR", 500_000)

	var out, errb bytes.Buffer
	if code := run([]string{"usage", "--month", "2026-12", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage exit = %d: %s", code, errb.String())
	}
	var payload struct {
		Currency          string   `json:"currency"`
		TotalMicrocredits int64    `json:"totalMicrocredits"`
		TotalCost         string   `json:"totalCost"`
		Unconverted       []string `json:"unconverted"`
		Totals            []struct {
			Currency     string `json:"currency"`
			Cost         string `json:"cost"`
			BaseCost     string `json:"baseCost"`
			Microcredits int64  `json:"microcredits"`
		} `json:"totals"`
		Items []struct {
			Key      string `json:"key"`
			Currency string `json:"currency"`
			Cost     string `json:"cost"`
			BaseCost string `json:"baseCost"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	if payload.Currency != "USD" || payload.TotalMicrocredits != 1_100_000 || payload.TotalCost != "1.1" {
		t.Fatalf("mixed total = %+v", payload)
	}
	if len(payload.Unconverted) != 1 || payload.Unconverted[0] != "EUR" {
		t.Fatalf("unconverted = %v", payload.Unconverted)
	}
	if len(payload.Totals) != 3 {
		t.Fatalf("totals = %+v", payload.Totals)
	}
	for _, item := range payload.Items {
		switch item.Key {
		case "vivat-api/text-model":
			if item.Currency != "USD" || item.Cost != "1" || item.BaseCost != "1" {
				t.Fatalf("usd item = %+v", item)
			}
		case "ark-main/audio-model":
			if item.Currency != "CNY" || item.Cost != "0.72" || item.BaseCost != "0.1" {
				t.Fatalf("cny item = %+v", item)
			}
		case "eu-provider/eu-model":
			if item.Currency != "EUR" || item.Cost != "0.5" || item.BaseCost != "" {
				t.Fatalf("eur item = %+v", item)
			}
		default:
			t.Fatalf("unexpected item %+v", item)
		}
	}

	out.Reset()
	if code := run([]string{"usage", "--month", "2026-12"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage text exit = %d: %s", code, errb.String())
	}
	text := out.String()
	for _, want := range []string{"1.1 USD", "0.72 CNY (≈ 0.1 USD)", "0.5 EUR (no rate to USD)", "unconverted: EUR"} {
		if !strings.Contains(text, want) {
			t.Fatalf("mixed usage text missing %q:\n%s", want, text)
		}
	}

	// A local override in config.json changes the conversion.
	cfg := &config.Config{Pricing: config.PricingConfig{Currency: "USD", Rates: map[string]float64{"CNY": 6.0}}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"usage", "--month", "2026-12", "--provider", "ark-main", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage override exit = %d: %s", code, errb.String())
	}
	var overridden struct {
		TotalCost string `json:"totalCost"`
	}
	_ = json.Unmarshal(out.Bytes(), &overridden)
	if overridden.TotalCost != "0.12" { // 0.72 CNY / 6.0 = 0.12 USD
		t.Fatalf("override total = %q, want 0.12", overridden.TotalCost)
	}
}

func TestUsageCommandPrimaryCurrencyCNY(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{Pricing: config.PricingConfig{Currency: "CNY"}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	store := jobs.NewStore(home)
	dec := time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local).UTC()
	save := func(id, provider, model, currency string, micros int64) {
		t.Helper()
		job := jobs.Job{
			ID: id, Kind: "generate", Capability: "text", Status: jobs.StatusSucceeded,
			Provider: provider, Model: model, CreatedAt: dec,
			Billing: &jobs.Billing{Status: pricing.StatusComputed, Currency: currency, CostMicros: micros},
		}
		if err := store.Save(job); err != nil {
			t.Fatal(err)
		}
	}
	save("u1", "vivat-api", "text-model", "USD", 1_000_000) // $1 = ¥7.2
	save("c1", "ark-main", "audio-model", "CNY", 720_000)   // ¥0.72

	var out, errb bytes.Buffer
	if code := run([]string{"usage", "--month", "2026-12", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage exit = %d: %s", code, errb.String())
	}
	var payload struct {
		Currency     string `json:"currency"`
		BaseCurrency string `json:"baseCurrency"`
		TotalCost    string `json:"totalCost"`
		Items        []struct {
			Key      string `json:"key"`
			Currency string `json:"currency"`
			Cost     string `json:"cost"`
			USDCost  string `json:"usdCost"`
			BaseCost string `json:"baseCost"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode usage: %v\n%s", err, out.String())
	}
	if payload.Currency != "CNY" || payload.BaseCurrency != "CNY" || payload.TotalCost != "7.92" {
		t.Fatalf("CNY primary payload = %+v", payload)
	}
	for _, item := range payload.Items {
		switch item.Key {
		case "vivat-api/text-model":
			if item.Currency != "USD" || item.Cost != "1" || item.USDCost != "1" || item.BaseCost != "7.2" {
				t.Fatalf("USD item = %+v", item)
			}
		case "ark-main/audio-model":
			if item.Currency != "CNY" || item.Cost != "0.72" || item.USDCost != "0.1" || item.BaseCost != "0.72" {
				t.Fatalf("CNY item = %+v", item)
			}
		default:
			t.Fatalf("unexpected item %+v", item)
		}
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"usage", "--month", "2026-12"}, &out, &errb); code != ExitOK {
		t.Fatalf("usage text exit = %d: %s", code, errb.String())
	}
	text := out.String()
	for _, want := range []string{"7.92 CNY", "1 USD (≈ 7.2 CNY)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("CNY usage text missing %q:\n%s", want, text)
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
