package pricing

import (
	"strings"
	"sync"

	"github.com/vivat-ai/vivat/internal/providercatalog"
)

var (
	catalogPackOnce sync.Once
	catalogPack     *Pack
)

// builtinCatalogPack converts the embedded provider catalog's priceTiers into
// a price pack. Entries are keyed "<protocol>/<modelKey>" (and the bare
// "<modelKey>" as a fallback so a provider configured with the same model
// still resolves even when its protocol id differs), and are consulted only
// when no user-installed pack has a matching entry.
func builtinCatalogPack() *Pack {
	catalogPackOnce.Do(func() {
		catalog := providercatalog.Builtin()
		if catalog == nil {
			return
		}
		pack := &Pack{
			SchemaVersion: SchemaVersion,
			Name:          "provider-catalog",
			Currency:      "CNY",
			UpdatedAt:     catalog.UpdatedAt,
			Entries:       map[string]Entry{},
		}
		for _, provider := range catalog.Providers {
			for _, m := range provider.Models {
				tiers := make([]Tier, 0, len(m.PriceTiers))
				for _, pt := range m.PriceTiers {
					if tier, ok := tierFromCatalog(m.Capability, pt); ok {
						tiers = append(tiers, tier)
					}
				}
				if len(tiers) == 0 {
					continue
				}
				entry := Entry{Tiers: tiers}
				protocol := strings.TrimSpace(m.Protocol)
				modelKey := strings.TrimSpace(m.ModelKey)
				if protocol != "" && modelKey != "" {
					key := protocol + "/" + modelKey
					if _, exists := pack.Entries[key]; !exists {
						pack.Entries[key] = entry
					}
				}
				if modelKey != "" {
					if _, exists := pack.Entries[modelKey]; !exists {
						pack.Entries[modelKey] = entry
					}
				}
			}
		}
		if len(pack.Entries) > 0 {
			catalogPack = pack
		}
	})
	return catalogPack
}

// tierFromCatalog maps a catalog price tier (元) onto the local pricing tier.
func tierFromCatalog(capability string, pt providercatalog.PriceTier) (Tier, bool) {
	tier := Tier{}
	if len(pt.Selector) > 0 {
		tier.Selector = make(map[string]string, len(pt.Selector))
		for k, v := range pt.Selector {
			tier.Selector[k] = v
		}
	}
	switch strings.TrimSpace(pt.BillingMode) {
	case "token":
		if pt.InputPerMillion > 0 {
			v := pt.InputPerMillion
			tier.InputPerMillion = &v
		}
		if pt.OutputPerMillion > 0 {
			v := pt.OutputPerMillion
			tier.OutputPerMillion = &v
		}
		if pt.CachedPerMillion > 0 {
			v := pt.CachedPerMillion
			tier.CachedPerMillion = &v
		}
		return tier, tier.InputPerMillion != nil || tier.OutputPerMillion != nil || tier.CachedPerMillion != nil
	case "per_second":
		if pt.Cost <= 0 {
			return tier, false
		}
		v := pt.Cost
		tier.UnitPrice = &v
		tier.Unit = "per_second"
		switch capability {
		case "audio":
			// Audio separation bills per track-second (mode "separate");
			// other audio modes bill output audio seconds.
			if strings.EqualFold(tier.Selector["mode"], "separate") {
				tier.Meter = "track_seconds"
			} else {
				tier.Meter = "audio_out_seconds"
			}
		default:
			tier.Meter = "video_out_seconds"
		}
		return tier, true
	default: // fixed_request
		if pt.Cost <= 0 {
			return tier, false
		}
		v := pt.Cost
		tier.PerRequest = &v
		return tier, true
	}
}
