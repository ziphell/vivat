package pricing

import (
	"math"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

const (
	// AnchorCurrency is the fixed currency all exchange rates are expressed
	// against: rating is always "1 USD = rates[X] X".
	AnchorCurrency = "USD"
	// DefaultUSDCNY is the built-in reference rate: 1 USD = 7.2 CNY.
	DefaultUSDCNY = 7.2
)

// DefaultCurrency is the default primary currency for budget gates
// (--max-cost / max_cost), quote display equivalents and aggregated usage
// totals when the config does not set pricing.currency. It is a variable so
// regional builds can preset it (-ldflags -X .../pricing.DefaultCurrency=CNY).
var DefaultCurrency = "USD"

// Rates converts amounts between currencies for budget gates and aggregated
// reports. Exchange rates are always USD-anchored (1 USD = PerUSD[X] X), so
// changing the primary currency never redefines or inverts a rate. Price packs
// and job billing records keep their native currency; conversion never rewrites
// a recorded cost.
type Rates struct {
	// Primary is the user's primary currency (default USD) used for default
	// budgets, quote/usage display equivalents and aggregated totals.
	Primary string
	// PerUSD maps a currency code to how many units of that currency equal
	// 1 USD (e.g. {"USD": 1, "CNY": 7.2}). USD is always 1.
	PerUSD map[string]float64
}

// BuildRates builds a USD-anchored rate table with the built-in reference rate
// (1 USD = 7.2 CNY) and local overrides (units of a currency per 1 USD).
func BuildRates(currency string, overrides map[string]float64) Rates {
	primary := normalizeCurrency(currency)
	if primary == "" {
		primary = DefaultCurrency
	}
	r := Rates{Primary: primary, PerUSD: map[string]float64{
		AnchorCurrency: 1,
		"CNY":          DefaultUSDCNY,
	}}
	for code, rate := range overrides {
		code = normalizeCurrency(code)
		if code == "" || code == AnchorCurrency || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
			continue
		}
		r.PerUSD[code] = rate
	}
	return r
}

// LoadRates reads the local pricing config from home/config.json. A missing or
// unreadable config yields the built-in defaults (primary USD, 1 USD = 7.2 CNY).
func LoadRates(home string) Rates {
	cfg, err := config.LoadAt(home)
	if err != nil || cfg == nil {
		return BuildRates("", nil)
	}
	return BuildRates(cfg.Pricing.Currency, cfg.Pricing.Rates)
}

// normalized applies defaults to a zero-value Rates (so a runner built without
// explicit rates still converts correctly) and guarantees the USD anchor.
func (r Rates) normalized() Rates {
	primary := normalizeCurrency(r.Primary)
	if primary == "" {
		primary = DefaultCurrency
	}
	if len(r.PerUSD) == 0 {
		return BuildRates(primary, nil)
	}
	if _, ok := r.PerUSD[AnchorCurrency]; ok {
		if r.Primary == primary {
			return r
		}
		return Rates{Primary: primary, PerUSD: r.PerUSD}
	}
	merged := make(map[string]float64, len(r.PerUSD)+1)
	for k, v := range r.PerUSD {
		merged[k] = v
	}
	merged[AnchorCurrency] = 1
	return Rates{Primary: primary, PerUSD: merged}
}

// Currency returns the effective primary currency code.
func (r Rates) Currency() string { return r.normalized().Primary }

// Rate returns how many units of currency equal 1 USD. Empty currency means the
// primary currency; USD always has rate 1.
func (r Rates) Rate(currency string) (float64, bool) {
	n := r.normalized()
	code := normalizeCurrency(currency)
	if code == "" {
		code = n.Primary
	}
	if code == AnchorCurrency {
		return 1, true
	}
	rate, ok := n.PerUSD[code]
	if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
		return 0, false
	}
	return rate, true
}

// Convert converts microcredits from a native currency into the primary
// currency, rounding to the nearest microcredit. An empty currency means the
// primary currency. ok is false when a needed rate is missing.
func (r Rates) Convert(micros int64, currency string) (int64, bool) {
	return r.ConvertTo(micros, currency, "")
}

// ConvertTo converts microcredits from one currency into another through the USD
// anchor, rounding to the nearest microcredit. Empty currency codes mean the
// primary currency. ok is false when a rate needed for the conversion is
// missing (and no silent 1:1 fallback is applied).
func (r Rates) ConvertTo(micros int64, from, to string) (int64, bool) {
	n := r.normalized()
	fromCode := normalizeCurrency(from)
	if fromCode == "" {
		fromCode = n.Primary
	}
	toCode := normalizeCurrency(to)
	if toCode == "" {
		toCode = n.Primary
	}
	if fromCode == toCode {
		return micros, true
	}
	fromRate := 1.0
	if fromCode != AnchorCurrency {
		rate, ok := n.PerUSD[fromCode]
		if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
			return 0, false
		}
		fromRate = rate
	}
	toRate := 1.0
	if toCode != AnchorCurrency {
		rate, ok := n.PerUSD[toCode]
		if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
			return 0, false
		}
		toRate = rate
	}
	// PerUSD rate = units of the currency per 1 USD:
	// amount in USD = micros / fromRate; amount in target = USD * toRate.
	return int64(math.Round(float64(micros) / fromRate * toRate)), true
}

// ValidCurrencyCode reports whether code looks like an ISO-style currency code
// (2-8 ASCII letters; callers normalize to upper case).
func ValidCurrencyCode(code string) bool {
	code = normalizeCurrency(code)
	if len(code) < 2 || len(code) > 8 {
		return false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func normalizeCurrency(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
