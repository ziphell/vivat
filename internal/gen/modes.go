package gen

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// ModeAuto means "let the caller's flags and the protocol determine the task".
// It is the only mode name accepted by every protocol.
const ModeAuto = "auto"

// ApplyModePreset validates req.Mode against the protocol's selectable modes
// (manifest `modes` entries where Selectable is true or a Preset is declared)
// and applies the selected mode's preset:
//
//   - fields the caller left unset are filled from the preset;
//   - fields the caller set explicitly must agree with the preset, otherwise
//     the request fails before it is built (e.g. "--mode edit requires
//     --aspect-ratio adaptive (got 16:9)");
//   - providerOptions keys in a preset live in the protocol's own namespace.
//
// It returns a human-readable list of the values it filled. "auto" (or empty)
// is a no-op; a protocol without selectable modes only accepts auto.
// Request-derived pricing modes are the same `modes` list with Selectable
// false; ResolveMode evaluates them from the request.
func ApplyModePreset(cfg *config.Config, req *Request) ([]string, error) {
	if req == nil {
		return nil, nil
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" || mode == ModeAuto {
		req.Mode = ""
		return nil, nil
	}
	proto := ""
	if cfg != nil {
		if p, ok := cfg.Providers[req.ProviderID]; ok {
			proto = strings.TrimSpace(p.Protocol)
		}
	}
	if proto == "" {
		proto = req.ProviderID
	}
	adapter, err := LoadAdapter(proto, "")
	if err != nil {
		return nil, err
	}
	md := adapter.Metadata()
	declared, ok := protocol.FindSelectableMode(md.Modes, mode)
	if !ok {
		selectable := protocol.SelectableModeIDs(md.Modes)
		if len(selectable) == 0 {
			return nil, fmt.Errorf("protocol %s declares no selectable modes: --mode %q is not supported (use --mode auto)", md.ID, mode)
		}
		available := append([]string{ModeAuto}, selectable...)
		return nil, fmt.Errorf("protocol %s does not support --mode %q (available: %s)", md.ID, mode, strings.Join(available, " | "))
	}
	req.Mode = strings.TrimSpace(declared.ID)
	preset := declared.Preset
	if preset == nil {
		return nil, nil
	}
	var applied []string
	apply := func(label string) { applied = append(applied, label) }
	if preset.Duration != nil {
		if req.Duration != 0 && req.Duration != *preset.Duration {
			return nil, fmt.Errorf("--mode %s requires --duration %d (got %d)", req.Mode, *preset.Duration, req.Duration)
		}
		if req.Duration == 0 {
			req.Duration = *preset.Duration
			apply(fmt.Sprintf("duration=%d", req.Duration))
		}
	}
	if preset.AspectRatio != "" {
		if got := strings.TrimSpace(req.AspectRatio); got != "" && !strings.EqualFold(got, preset.AspectRatio) {
			return nil, fmt.Errorf("--mode %s requires --aspect-ratio %s (got %s)", req.Mode, preset.AspectRatio, got)
		} else if got == "" {
			req.AspectRatio = preset.AspectRatio
			apply("aspectRatio=" + req.AspectRatio)
		}
	}
	if preset.Resolution != "" {
		if got := strings.TrimSpace(req.Resolution); got != "" && !strings.EqualFold(got, preset.Resolution) {
			return nil, fmt.Errorf("--mode %s requires --resolution %s (got %s)", req.Mode, preset.Resolution, got)
		} else if got == "" {
			req.Resolution = preset.Resolution
			apply("resolution=" + req.Resolution)
		}
	}
	if preset.Quality != "" {
		if got := strings.TrimSpace(req.Quality); got != "" && !strings.EqualFold(got, preset.Quality) {
			return nil, fmt.Errorf("--mode %s requires --quality %s (got %s)", req.Mode, preset.Quality, got)
		} else if got == "" {
			req.Quality = preset.Quality
			apply("quality=" + req.Quality)
		}
	}
	if preset.GenerateAudio != nil {
		want := *preset.GenerateAudio
		if req.GenerateAudio != nil && *req.GenerateAudio != want {
			return nil, fmt.Errorf("--mode %s requires --generate-audio=%v (got %v)", req.Mode, want, *req.GenerateAudio)
		}
		if req.GenerateAudio == nil {
			v := want
			req.GenerateAudio = &v
			apply(fmt.Sprintf("generateAudio=%v", want))
		}
	}
	if preset.Watermark != nil {
		want := *preset.Watermark
		if req.Watermark && !want {
			return nil, fmt.Errorf("--mode %s requires --watermark=false (got true)", req.Mode)
		}
		if !req.Watermark && want {
			req.Watermark = true
			apply("watermark=true")
		}
	}
	if len(preset.ProviderOptions) > 0 {
		ns := md.ID
		if req.ProviderOptions == nil {
			req.ProviderOptions = map[string]map[string]any{}
		}
		if req.ProviderOptions[ns] == nil {
			req.ProviderOptions[ns] = map[string]any{}
		}
		for _, k := range sortedKeys(preset.ProviderOptions) {
			want := preset.ProviderOptions[k]
			if existing, exists := req.ProviderOptions[ns][k]; exists {
				if !presetValuesEqual(existing, want) {
					return nil, fmt.Errorf("--mode %s requires providerOptions.%s.%s=%v (got %v)", req.Mode, ns, k, want, existing)
				}
				continue
			}
			req.ProviderOptions[ns][k] = cloneValue(want)
			apply(fmt.Sprintf("providerOptions.%s.%s=%v", ns, k, want))
		}
	}
	if len(preset.Extra) > 0 {
		if req.Extra == nil {
			req.Extra = map[string]any{}
		}
		for _, k := range sortedKeys(preset.Extra) {
			want := preset.Extra[k]
			if existing, exists := req.Extra[k]; exists {
				if !presetValuesEqual(existing, want) {
					return nil, fmt.Errorf("--mode %s requires extra.%s=%v (got %v)", req.Mode, k, want, existing)
				}
				continue
			}
			req.Extra[k] = cloneValue(want)
			apply(fmt.Sprintf("extra.%s=%v", k, want))
		}
	}
	if len(applied) > 0 {
		req.modeApplied = append(req.modeApplied, applied...)
	}
	return applied, nil
}

func presetValuesEqual(a, b any) bool {
	ab, aerr := json.Marshal(a)
	bb, berr := json.Marshal(b)
	if aerr == nil && berr == nil {
		return string(ab) == string(bb)
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
