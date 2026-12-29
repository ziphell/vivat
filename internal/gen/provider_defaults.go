package gen

import (
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

// ApplyRequestDefaults applies the selected task mode's preset (--mode) and
// then overlays providers.<id>.requestDefaults onto req, filling only fields
// the caller left unset (explicit arguments always win). Nested maps
// (providerOptions namespaces, extra) are merged recursively with caller
// values winning; defaults are deep-copied so the config is never mutated
// through the request.
func ApplyRequestDefaults(cfg *config.Config, req *Request) error {
	if cfg == nil || req == nil || req.ProviderID == "" {
		return nil
	}
	if _, err := ApplyModePreset(cfg, req); err != nil {
		return err
	}
	p, ok := cfg.Providers[req.ProviderID]
	if !ok || p.RequestDefaults == nil {
		return nil
	}
	d := p.RequestDefaults
	if req.AspectRatio == "" {
		req.AspectRatio = d.AspectRatio
	}
	if req.Resolution == "" {
		req.Resolution = d.Resolution
	}
	if req.Quality == "" {
		req.Quality = d.Quality
	}
	if req.Duration == 0 {
		req.Duration = d.Duration
	}
	if req.ImageCount == 0 {
		req.ImageCount = d.Count
	}
	if req.GenerateAudio == nil && d.GenerateAudio != nil {
		v := *d.GenerateAudio
		req.GenerateAudio = &v
	}
	if req.Timeout == 0 && d.TimeoutSeconds > 0 {
		req.Timeout = time.Duration(d.TimeoutSeconds) * time.Second
	}
	if len(d.ProviderOptions) > 0 {
		merged := map[string]map[string]any{}
		for ns, inner := range d.ProviderOptions {
			cp := map[string]any{}
			for k, v := range inner {
				cp[k] = cloneValue(v)
			}
			merged[ns] = cp
		}
		for ns, inner := range req.ProviderOptions {
			if merged[ns] == nil {
				merged[ns] = map[string]any{}
			}
			for k, v := range inner {
				merged[ns][k] = v
			}
		}
		req.ProviderOptions = merged
	}
	if len(d.Extra) > 0 {
		merged := map[string]any{}
		for k, v := range d.Extra {
			merged[k] = cloneValue(v)
		}
		for k, v := range req.Extra {
			if dv, ok := merged[k]; ok {
				if dm, ok1 := dv.(map[string]any); ok1 {
					if rm, ok2 := v.(map[string]any); ok2 {
						merged[k] = mergeMap(dm, rm)
						continue
					}
				}
			}
			merged[k] = v
		}
		req.Extra = merged
	}
	return nil
}

// mergeMap merges override over base recursively; override values win.
func mergeMap(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = cloneValue(v)
	}
	for k, v := range override {
		if bv, ok := out[k]; ok {
			if bm, ok1 := bv.(map[string]any); ok1 {
				if om, ok2 := v.(map[string]any); ok2 {
					out[k] = mergeMap(bm, om)
					continue
				}
			}
		}
		out[k] = v
	}
	return out
}

func cloneValue(v any) any {
	switch vv := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(vv))
		for k, item := range vv {
			out[k] = cloneValue(item)
		}
		return out
	case []any:
		out := make([]any, len(vv))
		for i, item := range vv {
			out[i] = cloneValue(item)
		}
		return out
	default:
		return v
	}
}
