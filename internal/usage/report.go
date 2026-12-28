// Package usage aggregates the local cost-audit records (job.billing) into a
// per-model report. It powers `vivat usage` and GET /api/usage.
//
// Job costs keep the native currency of the matched price pack. Exchange rates
// are USD-anchored (1 USD = rates[X] X); the report totals are converted into
// the user's primary currency (config pricing.currency, default USD) while the
// per-native-currency breakdown (Totals) and each item's native fields, plus the
// USD anchor equivalents (USD*), stay available.
package usage

import (
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
)

// Item is one provider/model/currency row of the report. Cost fields keep the
// native price-pack currency; USD* fields convert to USD (the rate anchor) and
// Base* fields convert to the report's primary currency when rates exist
// (USDCost/BaseCost are empty otherwise).
type Item struct {
	Key              string `json:"key"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Currency         string `json:"currency"`
	Jobs             int    `json:"jobs"`
	Partial          int    `json:"partial,omitempty"`
	CostMicrocredits int64  `json:"costMicrocredits"`
	Cost             string `json:"cost"`
	USDMicrocredits  int64  `json:"usdMicrocredits"`
	USDCost          string `json:"usdCost,omitempty"`
	BaseMicrocredits int64  `json:"baseMicrocredits"`
	BaseCost         string `json:"baseCost,omitempty"`

	converted bool
}

// CurrencyTotal sums one native currency. USD* fields are the USD anchor
// equivalent and Base* fields the primary-currency equivalent.
type CurrencyTotal struct {
	Currency         string `json:"currency"`
	Microcredits     int64  `json:"microcredits"`
	Cost             string `json:"cost"`
	USDMicrocredits  int64  `json:"usdMicrocredits"`
	USDCost          string `json:"usdCost,omitempty"`
	BaseMicrocredits int64  `json:"baseMicrocredits"`
	BaseCost         string `json:"baseCost,omitempty"`
}

// Report is the aggregated usage report. Currency/TotalCost/TotalMicrocredits
// are in the user's primary currency; Totals keeps the native-currency
// breakdown (currencies without an exchange rate are listed in Unconverted and
// excluded from the total) and Items keep each row's native cost.
type Report struct {
	Window            string          `json:"window"`
	Currency          string          `json:"currency"`
	TotalMicrocredits int64           `json:"totalMicrocredits"`
	TotalCost         string          `json:"totalCost"`
	Totals            []CurrencyTotal `json:"totals"`
	Unconverted       []string        `json:"unconverted,omitempty"`
	Jobs              int             `json:"jobs"`
	Succeeded         int             `json:"succeeded"`
	Priced            int             `json:"priced"`
	Partial           int             `json:"partial"`
	Unpriced          int             `json:"unpriced"`
	Unbilled          int             `json:"unbilled"`
	Items             []Item          `json:"items"`
}

// Options filters the jobs included in the report. Zero times mean unbounded.
type Options struct {
	Window   string
	From     time.Time
	To       time.Time
	Provider string
	Model    string
}

// Build sums the billing records of the jobs under home according to opts.
func Build(home string, opts Options) (*Report, error) {
	list, err := jobs.NewStore(home).List()
	if err != nil {
		return nil, err
	}
	rates := pricing.LoadRates(home)
	primary := rates.Currency()
	byKey := map[string]*Item{}
	microsByCurrency := map[string]int64{}
	var (
		totalJobs, succeeded       int
		priced, partialN, unpriced int
		unbilled                   int
	)
	for _, j := range list {
		if !opts.From.IsZero() && j.CreatedAt.Before(opts.From) {
			continue
		}
		if !opts.To.IsZero() && !j.CreatedAt.Before(opts.To) {
			continue
		}
		if p := strings.TrimSpace(opts.Provider); p != "" && j.Provider != p {
			continue
		}
		if m := strings.TrimSpace(opts.Model); m != "" && j.Model != m {
			continue
		}
		totalJobs++
		if j.Status != jobs.StatusSucceeded {
			continue
		}
		succeeded++
		if j.Billing == nil {
			unbilled++
			continue
		}
		if j.Billing.Status == pricing.StatusUnpriced {
			unpriced++
			continue
		}
		currency := strings.ToUpper(strings.TrimSpace(j.Billing.Currency))
		if currency == "" {
			currency = primary
		}
		microsByCurrency[currency] += j.Billing.CostMicros
		priced++
		key := j.Provider + "/" + j.Model + "\x00" + currency
		item := byKey[key]
		if item == nil {
			item = &Item{
				Key: j.Provider + "/" + j.Model, Provider: j.Provider,
				Model: j.Model, Currency: currency,
			}
			byKey[key] = item
		}
		item.Jobs++
		item.CostMicrocredits += j.Billing.CostMicros
		if j.Billing.Status == pricing.StatusPartial {
			partialN++
			item.Partial++
		}
	}

	totals := make([]CurrencyTotal, 0, len(microsByCurrency))
	var (
		totalBase   int64
		unconverted []string
	)
	for currency, micros := range microsByCurrency {
		t := CurrencyTotal{Currency: currency, Microcredits: micros, Cost: pricing.FormatYuan(micros)}
		usdMicros, usdOK := rates.ConvertTo(micros, currency, pricing.AnchorCurrency)
		baseMicros, baseOK := rates.ConvertTo(micros, currency, primary)
		if usdOK {
			t.USDMicrocredits = usdMicros
			t.USDCost = pricing.FormatYuan(usdMicros)
		}
		if baseOK {
			t.BaseMicrocredits = baseMicros
			t.BaseCost = pricing.FormatYuan(baseMicros)
		}
		if usdOK && baseOK {
			totalBase += baseMicros
		} else {
			unconverted = append(unconverted, currency)
		}
		totals = append(totals, t)
	}
	sort.Slice(totals, func(i, j int) bool {
		a, b := totals[i], totals[j]
		aOK, bOK := a.BaseCost != "", b.BaseCost != ""
		if aOK != bOK {
			return aOK
		}
		if aOK && a.BaseMicrocredits != b.BaseMicrocredits {
			return a.BaseMicrocredits > b.BaseMicrocredits
		}
		return a.Currency < b.Currency
	})
	sort.Strings(unconverted)

	items := make([]Item, 0, len(byKey))
	for _, item := range byKey {
		item.Cost = pricing.FormatYuan(item.CostMicrocredits)
		usdMicros, usdOK := rates.ConvertTo(item.CostMicrocredits, item.Currency, pricing.AnchorCurrency)
		baseMicros, baseOK := rates.ConvertTo(item.CostMicrocredits, item.Currency, primary)
		if usdOK {
			item.USDMicrocredits = usdMicros
			item.USDCost = pricing.FormatYuan(usdMicros)
		}
		if baseOK {
			item.BaseMicrocredits = baseMicros
			item.BaseCost = pricing.FormatYuan(baseMicros)
		}
		item.converted = usdOK && baseOK
		items = append(items, *item)
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.converted != b.converted {
			return a.converted
		}
		if a.converted && a.BaseMicrocredits != b.BaseMicrocredits {
			return a.BaseMicrocredits > b.BaseMicrocredits
		}
		if a.CostMicrocredits != b.CostMicrocredits {
			return a.CostMicrocredits > b.CostMicrocredits
		}
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		return a.Currency < b.Currency
	})
	window := opts.Window
	if window == "" {
		window = "all time"
	}
	return &Report{
		Window:            window,
		Currency:          primary,
		TotalMicrocredits: totalBase,
		TotalCost:         pricing.FormatYuan(totalBase),
		Totals:            totals,
		Unconverted:       unconverted,
		Jobs:              totalJobs,
		Succeeded:         succeeded,
		Priced:            priced,
		Partial:           partialN,
		Unpriced:          unpriced,
		Unbilled:          unbilled,
		Items:             items,
	}, nil
}
