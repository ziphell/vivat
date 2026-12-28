package pricing

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestBuildRatesDefaults(t *testing.T) {
	r := BuildRates("", nil)
	if r.Currency() != "USD" {
		t.Fatalf("default primary = %q, want USD", r.Currency())
	}
	if rate, ok := r.Rate("USD"); !ok || rate != 1 {
		t.Fatalf("USD rate = %v %v, want 1", rate, ok)
	}
	if rate, ok := r.Rate("CNY"); !ok || rate != DefaultUSDCNY {
		t.Fatalf("CNY rate = %v %v, want %v", rate, ok, DefaultUSDCNY)
	}
	if base, ok := r.Convert(7_200_000, "CNY"); !ok || base != 1_000_000 {
		t.Fatalf("Convert 7.2 CNY to primary USD = %d %v, want 1000000", base, ok)
	}
	if base, ok := r.Convert(1_000_000, ""); !ok || base != 1_000_000 {
		t.Fatalf("empty currency should mean primary: %d %v", base, ok)
	}
	if _, ok := r.Rate("EUR"); ok {
		t.Fatal("EUR should have no built-in rate")
	}
}

func TestPrimaryCurrencyDoesNotChangeRates(t *testing.T) {
	cny := BuildRates("cny", nil)
	if cny.Currency() != "CNY" {
		t.Fatalf("primary = %q, want CNY", cny.Currency())
	}
	// Rates stay USD-anchored: 1 USD is still 7.2 CNY, never inverted to 0.1388.
	if rate, ok := cny.Rate("CNY"); !ok || rate != DefaultUSDCNY {
		t.Fatalf("CNY per USD = %v %v, want %v", rate, ok, DefaultUSDCNY)
	}
	if rate, ok := cny.Rate("USD"); !ok || rate != 1 {
		t.Fatalf("USD per USD = %v %v, want 1", rate, ok)
	}
	if got, ok := cny.ConvertTo(1_000_000, "USD", "CNY"); !ok || got != 7_200_000 {
		t.Fatalf("ConvertTo $1 → CNY = %d %v, want 7200000", got, ok)
	}
	if got, ok := cny.Convert(1_000_000, "USD"); !ok || got != 7_200_000 {
		t.Fatalf("Convert $1 to primary CNY = %d %v, want 7200000", got, ok)
	}
	if got, ok := cny.Convert(7_200_000, "CNY"); !ok || got != 7_200_000 {
		t.Fatalf("Convert CNY to primary CNY = %d %v, want identity", got, ok)
	}
}

func TestBuildRatesOverridesUSDAnchored(t *testing.T) {
	o := BuildRates("CNY", map[string]float64{"cny": 7.0, "EUR": 0.9, "USD": 5, "BAD": -1})
	if rate, _ := o.Rate("USD"); rate != 1 {
		t.Fatalf("USD anchor must not be overridden, got %v", rate)
	}
	if rate, _ := o.Rate("CNY"); rate != 7.0 {
		t.Fatalf("CNY override = %v, want 7", rate)
	}
	if rate, _ := o.Rate("EUR"); rate != 0.9 {
		t.Fatalf("EUR override = %v, want 0.9", rate)
	}
	if _, ok := o.Rate("BAD"); ok {
		t.Fatal("non-positive override should be ignored")
	}
	if got, ok := o.ConvertTo(7_000_000, "CNY", "USD"); !ok || got != 1_000_000 {
		t.Fatalf("ConvertTo 7 CNY with override = %d %v, want 1000000 USD", got, ok)
	}
}

func TestZeroValueRatesUseDefaults(t *testing.T) {
	var r Rates
	if r.Currency() != "USD" {
		t.Fatalf("zero-value primary = %q, want USD", r.Currency())
	}
	if got, ok := r.Convert(7_200_000, "CNY"); !ok || got != 1_000_000 {
		t.Fatalf("zero-value Convert = %d %v, want 1000000", got, ok)
	}
}

func TestConvertToThroughUSBAnchor(t *testing.T) {
	r := BuildRates("USD", map[string]float64{"EUR": 0.9})
	cases := []struct {
		micros   int64
		from, to string
		want     int64
		wantOK   bool
	}{
		{7_200_000, "CNY", "USD", 1_000_000, true},
		{1_000_000, "USD", "CNY", 7_200_000, true},
		{7_200_000, "CNY", "CNY", 7_200_000, true},
		{1_000_000, "USD", "EUR", 900_000, true},
		{900_000, "EUR", "USD", 1_000_000, true},
		{7_200_000, "CNY", "EUR", 900_000, true}, // via USD anchor
		{1_000_000, "USD", "JPY", 0, false},
		{1_000_000, "JPY", "USD", 0, false},
	}
	for _, tc := range cases {
		got, ok := r.ConvertTo(tc.micros, tc.from, tc.to)
		if ok != tc.wantOK || (ok && got != tc.want) {
			t.Errorf("ConvertTo(%d %s→%s) = %d %v, want %d %v", tc.micros, tc.from, tc.to, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestLoadRatesFromConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if rates := LoadRates(home); rates.Currency() != "USD" {
		t.Fatalf("default primary = %q, want USD", rates.Currency())
	}
	cfg := &config.Config{Pricing: config.PricingConfig{
		Currency: "CNY", Rates: map[string]float64{"CNY": 7.0, "EUR": 0.9},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	rates := LoadRates(home)
	if rates.Currency() != "CNY" {
		t.Fatalf("configured primary = %q, want CNY", rates.Currency())
	}
	if rate, _ := rates.Rate("CNY"); rate != 7.0 {
		t.Fatalf("config CNY rate = %v, want 7 (USD-anchored, not inverted)", rate)
	}
	if got, ok := rates.Convert(1_000_000, "USD"); !ok || got != 7_000_000 {
		t.Fatalf("Convert $1 to primary CNY = %d %v, want 7000000", got, ok)
	}
	if got, ok := rates.ConvertTo(7_000_000, "CNY", "EUR"); !ok || got != 900_000 {
		t.Fatalf("ConvertTo 7 CNY → EUR = %d %v, want 900000", got, ok)
	}
	if got, ok := rates.ConvertTo(1_000_000, "EUR", "USD"); !ok || got != 1_111_111 {
		t.Fatalf("ConvertTo EUR → USD = %d %v, want 1111111", got, ok)
	}
}
