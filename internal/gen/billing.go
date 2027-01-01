package gen

import (
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// computeBilling prices a succeeded job against the price packs installed
// under $VIVAT_HOME/prices.
//
// Two pricing paths:
//
//   - Input-locked tiers: when the submission quote is exact (every priced
//     component is determined by the request inputs), the quoted cost is
//     locked at submission and returned as-is; provider usage never reprices
//     it (billing.locked=true).
//   - Usage-settled tiers: output-dependent components (provider token usage,
//     actual audio/video duration, output-derived tracks, …) are settled from
//     provider usage, falling back to the measured duration of stored output
//     assets when usage omits it. Input-determined meters (prompt chars /
//     weighted TTS chars, requested counts/duration, probed input-media
//     durations) stay input-derived even in a mixed tier and do not wait for a
//     provider usage response. Manifest mode `estimate` mappings are quote-only
//     predictions and never settle or lock a finished job. A flat per-request
//     tier is billed even when no usage is reported.
func computeBilling(req Request, adapter protocol.Adapter, job *jobs.Job, usage map[string]any, stored []assets.Asset) *jobs.Billing {
	derived := inputDerivedUsage(req)
	providerUsage := pricing.NormalizeUsage(usage)
	u := mergeUsage(derived, providerUsage)

	if job != nil && job.Quote != nil && job.Quote.Status == pricing.QuoteExact {
		quote := job.Quote
		return &jobs.Billing{
			Status:         pricing.StatusComputed,
			Currency:       quote.Currency,
			CostMicros:     quote.Microcredits,
			Cost:           quote.Cost,
			Mode:           quote.Mode,
			Tier:           quote.Tier,
			PriceKey:       quote.Key,
			Pack:           quote.Pack,
			PriceUpdatedAt: quote.PriceUpdatedAt,
			Usage:          &u,
			Locked:         true,
		}
	}

	var ix *pricing.Index
	if job != nil && job.PriceSnapshot != nil {
		ix = pricing.IndexFromPacks(job.PriceSnapshot)
	} else {
		ix = pricing.Load(config.Home())
	}
	if ix.Empty() {
		return nil
	}
	audioAssets := 0
	for _, a := range stored {
		if a.MediaType == "audio" {
			audioAssets++
		}
	}
	applyStoredOutputUsage(&u, stored)
	if audioAssets > 0 {
		u.Derive(audioAssets)
	}
	md := adapter.Metadata()
	mode := protocol.ResolveMode(md.Modes, buildGenerationRequest(req, adapter, ""))
	keys := quoteKeys(req, adapter)
	at := time.Now()
	if job != nil && !job.CreatedAt.IsZero() {
		at = job.CreatedAt
	}
	res := ix.EvaluateWithContext(keys, mode, at, u, selectorContext(req, mode, adapter, u))
	if res == nil {
		return nil
	}
	// No provider usage and no priced input-derived meter (e.g. a token tier
	// with no actual token counts): do not record a silent zero cost. A flat
	// perRequest tier still produces a positive cost and is billed above.
	if res.Microcredits == 0 && providerUsage.IsZero() && len(usage) == 0 {
		return nil
	}
	return &jobs.Billing{
		Status:         res.Status,
		Currency:       res.Currency,
		CostMicros:     res.Microcredits,
		Cost:           pricing.FormatYuan(res.Microcredits),
		Mode:           res.Mode,
		Tier:           res.Tier,
		PriceKey:       res.Key,
		Pack:           res.Pack,
		PriceUpdatedAt: res.PriceUpdatedAt,
		Missing:        res.Missing,
		Usage:          &u,
	}
}

// mergeUsage combines request-derived and provider-reported usage. Provider
// values supply output-dependent meters (tokens, actual durations, tracks);
// input-determined meters (those derived from the request) are authoritative:
// input-priced components are locked to the submitted request and are never
// repriced by provider usage. Output-dependent audio duration is never taken
// from request estimates (e.g. input video duration); it comes from provider
// usage or the stored output asset probe.
func mergeUsage(derived, provider pricing.Usage) pricing.Usage {
	u := provider
	// Input-determined meters always come from the request when the request
	// determines them.
	if derived.Chars > 0 {
		u.Chars = derived.Chars
	}
	if derived.TTSChars > 0 {
		u.TTSChars = derived.TTSChars
	}
	if derived.InputImages > 0 {
		u.InputImages = derived.InputImages
	}
	if derived.VideoOutSeconds > 0 {
		u.VideoOutSeconds = derived.VideoOutSeconds
	}
	if derived.VideoInSeconds > 0 {
		u.VideoInSeconds = derived.VideoInSeconds
	}
	if derived.AudioInSeconds > 0 {
		u.AudioInSeconds = derived.AudioInSeconds
	}
	return u
}

// applyStoredOutputUsage fills output-dependent meters from stored output
// assets when provider usage omitted them: output image count from stored
// images, and audio/video duration from probed asset metadata. It never falls
// back to input-media estimates.
func applyStoredOutputUsage(u *pricing.Usage, stored []assets.Asset) {
	if u == nil {
		return
	}
	var imageCount int64
	for _, a := range stored {
		if a.MediaType == "image" {
			imageCount++
		}
		if a.Media == nil || a.Media.DurationSeconds == nil || *a.Media.DurationSeconds <= 0 {
			continue
		}
		seconds := *a.Media.DurationSeconds
		switch a.MediaType {
		case "audio":
			if u.AudioOutSeconds == 0 {
				u.AudioOutSeconds = seconds
			}
		case "video":
			if u.VideoOutSeconds == 0 {
				u.VideoOutSeconds = seconds
			}
		}
	}
	if u.Images == 0 && imageCount > 0 {
		u.Images = imageCount
	}
}
