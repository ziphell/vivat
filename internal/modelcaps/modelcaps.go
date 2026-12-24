// Package modelcaps resolves the input capabilities (image / audio / video) and
// media budgets of a configured cloud model. Declared protocol metadata
// (the manifest's provider-level referenceInputs) is used first; protocol
// defaults are deliberately conservative; config.models.capabilities can
// override per <provider>/<model>, <model> or protocol id.
package modelcaps

import (
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
)

// Caps is the resolved capability set of one model.
type Caps struct {
	Text          bool     `json:"text"`
	Image         bool     `json:"image"`
	Audio         bool     `json:"audio"`
	Video         bool     `json:"video"`
	Inputs        []string `json:"inputs"`
	MaxImages     int      `json:"maxImages,omitempty"`
	AudioMaxBytes int64    `json:"audioMaxBytes,omitempty"`
	AudioMaxMs    int64    `json:"audioMaxMs,omitempty"`
	Source        string   `json:"source,omitempty"`
}

// Default budgets (used when an override does not set them). MaxImages is
// intentionally 0 (unknown/omitted): model image limits differ widely and a
// made-up universal cap misleads callers; set it via models.capabilities.
const (
	DefaultAudioMaxBytes = 14 << 20 // conservative cloud request audio payload
	DefaultAudioMaxMs    = 20 * 60 * 1000
)

// Resolve returns capabilities for providerID/modelID (protocolID is the
// adapter id, e.g. "gemini" or "deepseek-chat").
func Resolve(cfg *config.Config, providerID, modelID, protocolID string) Caps {
	return ResolveWithInputs(cfg, providerID, modelID, protocolID, nil)
}

// ResolveWithInputs is Resolve with the protocol manifest's declared
// referenceInputs (image / video / audio) applied as the base capability set.
// Config overrides in models.capabilities still take precedence.
func ResolveWithInputs(cfg *config.Config, providerID, modelID, protocolID string, referenceInputs []string) Caps {
	base := Caps{
		Text:          true,
		Image:         true, // cloud text models commonly accept images; override to disable
		AudioMaxBytes: DefaultAudioMaxBytes,
		AudioMaxMs:    DefaultAudioMaxMs,
	}
	source := "protocol-default"
	if len(referenceInputs) > 0 {
		base.Text, base.Image, base.Audio, base.Video = true, false, false, false
		for _, in := range referenceInputs {
			switch strings.ToLower(strings.TrimSpace(in)) {
			case "image", "images":
				base.Image = true
			case "audio":
				base.Audio = true
			case "video":
				base.Video = true
			case "text":
				base.Text = true
			}
		}
		source = "manifest:" + strings.TrimSpace(protocolID)
		if strings.TrimSpace(protocolID) == "" {
			source = "manifest"
		}
	}
	if cfg != nil && len(cfg.Models.Capabilities) > 0 {
		keys := []string{
			strings.TrimSpace(providerID) + "://" + strings.TrimSpace(modelID),
			strings.TrimSpace(providerID) + "/" + strings.TrimSpace(modelID),
			strings.TrimSpace(modelID),
			strings.TrimSpace(protocolID),
		}
		for _, key := range keys {
			if key == "" || key == "/" {
				continue
			}
			override, ok := cfg.Models.Capabilities[key]
			if !ok {
				continue
			}
			base = applyOverride(base, override)
			source = "config:" + key
			break
		}
	}
	base.Inputs = inputsOf(base)
	base.Source = source
	return base
}

func applyOverride(base Caps, o config.ModelCapabilities) Caps {
	if len(o.Inputs) > 0 {
		base.Text, base.Image, base.Audio, base.Video = false, false, false, false
		for _, in := range o.Inputs {
			switch strings.ToLower(strings.TrimSpace(in)) {
			case "text":
				base.Text = true
			case "image", "images":
				base.Image = true
			case "audio":
				base.Audio = true
			case "video":
				base.Video = true
			}
		}
	}
	if o.MaxImages > 0 {
		base.MaxImages = o.MaxImages
	}
	if o.AudioMaxBytes > 0 {
		base.AudioMaxBytes = o.AudioMaxBytes
	}
	if o.AudioMaxMs > 0 {
		base.AudioMaxMs = o.AudioMaxMs
	}
	return base
}

func inputsOf(c Caps) []string {
	out := make([]string, 0, 4)
	if c.Text {
		out = append(out, "text")
	}
	if c.Image {
		out = append(out, "image")
	}
	if c.Audio {
		out = append(out, "audio")
	}
	if c.Video {
		out = append(out, "video")
	}
	sort.Strings(out)
	return out
}
