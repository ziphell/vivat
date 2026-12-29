package pricing

import (
	"strings"
	"time"
)

// Quote status values.
//
//	exact     — a tier matched and every priced component is determined by the
//	            request inputs (input basis); the price is known before running.
//	estimated — a tier matched and at least one component was predicted.
//	partial   — a tier matched but a needed rate or predicted meter is missing;
//	            the amount covers only the priced components.
//	unknown   — an entry exists but no tier matched, or nothing could be priced.
const (
	QuoteExact     = "exact"
	QuoteEstimated = "estimated"
	QuotePartial   = "partial"
	QuoteUnknown   = "unknown"
)

// QuoteInput is the pre-execution prediction for one request.
type QuoteInput struct {
	Mode  string
	Usage Usage
	// Selector carries request-derived facts (vquality, videoSeconds, mode, …)
	// for selector-based tiers (built-in catalog pricing).
	Selector map[string]string
	// Basis maps component meters ("inputPerMillion", "outputPerMillion",
	// "audio_out_seconds", "track_seconds", …) to "input" (fully determined
	// by the request inputs) or "estimated". Unlisted components default to
	// "estimated".
	Basis map[string]string
	// High, when non-nil, is an upper-bound usage vector (e.g. the maximum
	// track count) used to compute the quote's high bound. The central Usage
	// is the low bound.
	High *Usage
	// Unknown names components whose quantity cannot be predicted (e.g.
	// "outputPerMillion" when no max-token limit is given). They are reported
	// in Missing, making the quote partial.
	Unknown []string
}

// QuoteResult is the outcome of an up-front quote, computed before a job runs.
type QuoteResult struct {
	Status           string      `json:"status"` // exact | estimated | partial | unknown
	Currency         string      `json:"currency,omitempty"`
	Microcredits     int64       `json:"microcredits,omitempty"`     // central estimate
	Cost             string      `json:"cost,omitempty"`             // formatted central estimate, e.g. "0.0123"
	LowMicrocredits  int64       `json:"lowMicrocredits,omitempty"`  // central (low) bound
	HighMicrocredits int64       `json:"highMicrocredits,omitempty"` // upper bound when High usage is supplied
	Mode             string      `json:"mode,omitempty"`
	Tier             int         `json:"tier,omitempty"`
	Key              string      `json:"key,omitempty"`
	Pack             string      `json:"pack,omitempty"`
	PriceUpdatedAt   string      `json:"priceUpdatedAt,omitempty"`
	Missing          []string    `json:"missing,omitempty"`
	Components       []Component `json:"components,omitempty"`
	// USDCost/USDMicrocredits mirror the quote in USD (the fixed exchange-rate
	// anchor) when a rate is available.
	USDMicrocredits int64  `json:"usdMicrocredits,omitempty"`
	USDCost         string `json:"usdCost,omitempty"`
	// BaseCurrency/BaseMicrocredits/BaseCost mirror the quote in the user's
	// primary currency (config pricing.currency, default USD) when a rate is
	// available. The native Currency/Cost fields stay authoritative.
	BaseCurrency     string `json:"baseCurrency,omitempty"`
	BaseMicrocredits int64  `json:"baseMicrocredits,omitempty"`
	BaseCost         string `json:"baseCost,omitempty"`
	// EstimateRule is true when the quote came from entry.estimateTiers
	// (estimate-only formula) rather than the cost-settlement tiers.
	EstimateRule bool `json:"estimateRule,omitempty"`
}

func (ix *Index) findEntry(keys []string) (*Pack, *Entry, string) {
	if ix == nil {
		return nil, nil, ""
	}
	// 1) User-installed price packs always win, across every lookup key.
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		for _, pack := range ix.packs {
			if entry, ok := pack.Entries[key]; ok {
				copied := entry
				return pack, &copied, key
			}
		}
	}
	// 2) Built-in provider catalog price tiers as fallback (no install needed).
	if ix.catalog != nil {
		for _, key := range keys {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			if entry, ok := ix.catalog.Entries[key]; ok {
				copied := entry
				return ix.catalog, &copied, key
			}
		}
	}
	return nil, nil, ""
}

// Quote prices a request from predicted usage (before execution). It mirrors
// Evaluate: keys are tried in order across the installed packs and the first
// matching tier wins. It returns nil when no entry matches any key.
func (ix *Index) Quote(keys []string, in QuoteInput, at time.Time) *QuoteResult {
	pack, entry, key := ix.findEntry(keys)
	if pack == nil {
		return nil
	}
	mode := strings.TrimSpace(in.Mode)
	out := &QuoteResult{
		Status:         QuoteUnknown,
		Currency:       pack.Currency,
		Mode:           mode,
		Key:            key,
		Pack:           pack.Name,
		PriceUpdatedAt: pack.UpdatedAt,
	}
	estimateRule := len(entry.EstimateTiers) > 0
	tiers := entry.Tiers
	if estimateRule {
		tiers = entry.EstimateTiers
		out.EstimateRule = true
	}
	for i := range tiers {
		tier := &tiers[i]
		if !tierMatches(tier, mode, at, in.Usage, in.Selector) {
			continue
		}
		components, total, missing := tierBreakdown(tier, in.Usage)
		out.Tier = i + 1
		out.Currency = effectiveTierCurrency(pack.Currency, tier.Currency)
		out.Microcredits = ceilMicrocredits(total)
		out.Missing = append(out.Missing, missing...)
		for _, meter := range in.Unknown {
			present := false
			for _, comp := range components {
				if comp.Meter == meter {
					present = true
					break
				}
			}
			if !present {
				out.Missing = append(out.Missing, meter)
			}
		}
		for j := range components {
			basis := strings.TrimSpace(in.Basis[components[j].Meter])
			if basis == "" {
				basis = "estimated"
			}
			components[j].Basis = basis
		}
		out.Components = components
		out.LowMicrocredits = out.Microcredits
		out.HighMicrocredits = out.Microcredits
		if in.High != nil {
			_, highTotal, _ := tierBreakdown(tier, *in.High)
			if high := ceilMicrocredits(highTotal); high > out.HighMicrocredits {
				out.HighMicrocredits = high
			}
		}
		out.Cost = FormatYuan(out.Microcredits)
		switch {
		case len(out.Missing) > 0:
			out.Status = QuotePartial
		case len(components) == 0:
			out.Status = QuoteUnknown
		default:
			exact := !estimateRule
			for _, comp := range components {
				if comp.Basis != "input" {
					exact = false
					break
				}
			}
			if exact {
				out.Status = QuoteExact
			} else {
				out.Status = QuoteEstimated
			}
		}
		return out
	}
	return out
}
