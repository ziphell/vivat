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
	// QuoteBilledByUsage means no exact price can be determined from the sale
	// formula and the price pack has no estimateTiers configured for display;
	// the caller should show "billed by actual usage/duration" instead of a
	// numeric estimate.
	QuoteBilledByUsage = "billed_by_usage"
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
	return nil, nil, ""
}

// Quote prices a request from predicted usage (before execution).
//
// Semantics:
//  1. Try the sale/cost tiers first; when every priced component is
//     input-determined the quote is exact and returned as-is.
//  2. If exact is unavailable and the entry configures estimateTiers, use the
//     estimate formula (display-only) and return an estimated quote.
//  3. Otherwise return QuoteBilledByUsage (no numeric amount): the UI should
//     show "billed by actual usage/duration" rather than falling back to the
//     sale formula.
func (ix *Index) Quote(keys []string, in QuoteInput, at time.Time) *QuoteResult {
	pack, entry, key := ix.findEntry(keys)
	if pack == nil {
		return nil
	}
	// 1) Sale tiers: exact only.
	saleRes := quoteWithTiers(pack, entry, key, entry.Tiers, in, at, false)
	if saleRes != nil && saleRes.Status == QuoteExact {
		return saleRes
	}
	// 2) Optional estimate formula for frontend display (never exact).
	if len(entry.EstimateTiers) > 0 {
		if estRes := quoteWithTiers(pack, entry, key, entry.EstimateTiers, in, at, true); estRes != nil && estRes.Tier > 0 && estRes.Status != QuoteUnknown {
			return estRes
		}
	}
	// A request that matched no sale tier at all is unknown (e.g. selector
	// mismatch), not a valid billed-by-usage quote.
	if saleRes != nil && saleRes.Tier == 0 {
		return saleRes
	}
	// 3) Matched sale tier but exact unavailable and no estimate configured:
	// bill by actual usage; do not expose a sale-formula estimate.
	return &QuoteResult{
		Status:         QuoteBilledByUsage,
		Currency:       pack.Currency,
		Mode:           strings.TrimSpace(in.Mode),
		Key:            key,
		Pack:           pack.Name,
		PriceUpdatedAt: pack.UpdatedAt,
	}
}

func quoteWithTiers(pack *Pack, entry *Entry, key string, tiers []Tier, in QuoteInput, at time.Time, estimateRule bool) *QuoteResult {
	mode := strings.TrimSpace(in.Mode)
	out := &QuoteResult{
		Status:         QuoteUnknown,
		Currency:       pack.Currency,
		Mode:           mode,
		Key:            key,
		Pack:           pack.Name,
		PriceUpdatedAt: pack.UpdatedAt,
		EstimateRule:   estimateRule,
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
