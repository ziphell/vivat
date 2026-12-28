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
// under $VIVAT_HOME/prices. It returns nil when no pack is installed, the
// provider returned no usage, or no pack entry matches the job's
// provider/protocol/model.
func computeBilling(req Request, adapter protocol.Adapter, job *jobs.Job, usage map[string]any, stored []assets.Asset) *jobs.Billing {
	if len(usage) == 0 {
		return nil
	}
	ix := pricing.Load(config.Home())
	if ix.Empty() {
		return nil
	}
	u := pricing.NormalizeUsage(usage)
	if req.Capability == protocol.CapabilityVideo && u.VideoOutSeconds == 0 && req.Duration > 0 {
		u.VideoOutSeconds = float64(req.Duration)
	}
	if u.IsZero() {
		return nil
	}
	audioAssets := 0
	for _, a := range stored {
		if a.MediaType == "audio" {
			audioAssets++
		}
	}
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
	res := ix.EvaluateWithContext(keys, mode, at, u, selectorContext(req, mode))
	if res == nil {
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
