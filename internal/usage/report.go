// Package usage aggregates the local cost-audit records (job.billing) into a
// per-model report. It powers `vivat usage` and GET /api/usage.
package usage

import (
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
)

// Item is one provider/model row of the report.
type Item struct {
	Key              string `json:"key"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Jobs             int    `json:"jobs"`
	Partial          int    `json:"partial,omitempty"`
	CostMicrocredits int64  `json:"costMicrocredits"`
	Cost             string `json:"cost"`
}

// Report is the aggregated usage report.
type Report struct {
	Window            string `json:"window"`
	Currency          string `json:"currency"`
	TotalMicrocredits int64  `json:"totalMicrocredits"`
	TotalCost         string `json:"totalCost"`
	Jobs              int    `json:"jobs"`
	Succeeded         int    `json:"succeeded"`
	Priced            int    `json:"priced"`
	Partial           int    `json:"partial"`
	Unpriced          int    `json:"unpriced"`
	Unbilled          int    `json:"unbilled"`
	Items             []Item `json:"items"`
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
	byKey := map[string]*Item{}
	var (
		totalJobs, succeeded       int
		priced, partialN, unpriced int
		unbilled                   int
		totalMicros                int64
		currency                   string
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
		if j.Billing.Currency != "" {
			currency = j.Billing.Currency
		}
		totalMicros += j.Billing.CostMicros
		priced++
		key := j.Provider + "/" + j.Model
		item := byKey[key]
		if item == nil {
			item = &Item{Key: key, Provider: j.Provider, Model: j.Model}
			byKey[key] = item
		}
		item.Jobs++
		item.CostMicrocredits += j.Billing.CostMicros
		if j.Billing.Status == pricing.StatusPartial {
			partialN++
			item.Partial++
		}
	}

	items := make([]Item, 0, len(byKey))
	for _, item := range byKey {
		item.Cost = pricing.FormatYuan(item.CostMicrocredits)
		items = append(items, *item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CostMicrocredits != items[j].CostMicrocredits {
			return items[i].CostMicrocredits > items[j].CostMicrocredits
		}
		return items[i].Key < items[j].Key
	})
	if currency == "" {
		currency = "CNY"
	}
	window := opts.Window
	if window == "" {
		window = "all time"
	}
	return &Report{
		Window:            window,
		Currency:          currency,
		TotalMicrocredits: totalMicros,
		TotalCost:         pricing.FormatYuan(totalMicros),
		Jobs:              totalJobs,
		Succeeded:         succeeded,
		Priced:            priced,
		Partial:           partialN,
		Unpriced:          unpriced,
		Unbilled:          unbilled,
		Items:             items,
	}, nil
}
