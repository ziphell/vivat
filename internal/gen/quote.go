package gen

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// estimateInput is the predicted usage of one request plus per-component
// basis labels ("input" when fully determined by the request inputs,
// "estimated" otherwise).
type estimateInput struct {
	mode    string
	usage   pricing.Usage
	basis   map[string]string
	high    *pricing.Usage
	unknown []string
}

// estimateRequest predicts the billable usage of a request from its inputs:
// prompt text, requested counts, probed input-media durations and the mode's
// manifest estimate rules. It never calls a provider.
func estimateRequest(req Request, adapter protocol.Adapter) estimateInput {
	md := adapter.Metadata()
	mode, estimate := protocol.ResolveModeWithEstimate(md.Modes, buildGenerationRequest(req, adapter, ""))
	out := estimateInput{mode: mode, basis: map[string]string{}}

	text := strings.TrimSpace(req.Prompt)
	if instr := strings.TrimSpace(req.Instructions); instr != "" {
		if text != "" {
			text += "\n"
		}
		text += instr
	}
	if runes := int64(utf8.RuneCountInString(text)); runes > 0 {
		out.usage.Chars = runes
		out.basis["chars"] = "input"
	}
	if req.Capability == protocol.CapabilityText && text != "" {
		if toks := estimateTextTokens(text); toks > 0 {
			out.usage.InputTextTokens = toks
			out.basis["inputPerMillion"] = "estimated"
		}
		if max := maxTokensHint(req); max > 0 {
			out.usage.OutputTokens = max
			out.basis["outputPerMillion"] = "estimated"
		} else {
			out.unknown = append(out.unknown, "outputPerMillion")
		}
	}
	if req.ImageCount > 0 {
		out.usage.Images = int64(req.ImageCount)
		out.basis["images"] = "input"
	}

	// Input media durations are probed from local/inlined references.
	videoSeconds := inputMediaSeconds(req.Videos)
	audioSeconds := inputMediaSeconds(req.Audios)
	if videoSeconds > 0 {
		out.usage.VideoInSeconds = videoSeconds
		out.basis["video_in_seconds"] = "input"
	}
	if audioSeconds > 0 {
		out.usage.AudioInSeconds = audioSeconds
		out.basis["audio_in_seconds"] = "input"
	}

	// Manifest-declared mode estimates (e.g. dubbing: audio_out_seconds ←
	// video_in_seconds; audio separation: track_seconds ← audio_in_seconds).
	for target, source := range estimate {
		switch {
		case target == "audio_out_seconds" && source == "video_in_seconds" && videoSeconds > 0:
			out.usage.AudioOutSeconds = videoSeconds
			out.basis[target] = "input"
		case target == "audio_out_seconds" && source == "audio_in_seconds" && audioSeconds > 0:
			out.usage.AudioOutSeconds = audioSeconds
			out.basis[target] = "input"
		case target == "track_seconds" && source == "audio_in_seconds" && audioSeconds > 0:
			// Central: one output track; high bound: six tracks (the
			// protocol's documented maximum for audio separation).
			out.usage.AudioOutSeconds = audioSeconds
			out.usage.Tracks = 1
			out.usage.TrackSeconds = audioSeconds
			out.basis[target] = "estimated"
			high := out.usage
			high.Tracks = 6
			high.TrackSeconds = audioSeconds * 6
			out.high = &high
		}
	}

	// Prompt-driven audio generation: estimate spoken duration from the text.
	if req.Capability == protocol.CapabilityAudio && out.usage.AudioOutSeconds == 0 && text != "" {
		out.usage.AudioOutSeconds = estimateSpeechSeconds(text)
		out.basis["audio_out_seconds"] = "estimated"
	}
	return out
}

// quoteKeys returns the price lookup keys for a request in priority order:
// the user's provider id, then the protocol id, then the bare model id.
func quoteKeys(req Request, adapter protocol.Adapter) []string {
	md := adapter.Metadata()
	keys := make([]string, 0, 3)
	if req.ProviderID != "" && req.Model != "" {
		keys = append(keys, req.ProviderID+"/"+req.Model)
	}
	if md.ID != "" && req.Model != "" {
		keys = append(keys, md.ID+"/"+req.Model)
	}
	if req.Model != "" {
		keys = append(keys, req.Model)
	}
	return keys
}

// computeQuote prices a request before it runs, from predicted usage. It
// returns nil when no pack is installed or no entry matches.
func computeQuote(req Request, adapter protocol.Adapter, at time.Time) *pricing.QuoteResult {
	ix := pricing.Load(config.Home())
	if len(ix.Packs()) == 0 {
		return nil
	}
	est := estimateRequest(req, adapter)
	return ix.Quote(quoteKeys(req, adapter), pricing.QuoteInput{
		Mode:    est.mode,
		Usage:   est.usage,
		Basis:   est.basis,
		High:    est.high,
		Unknown: est.unknown,
	}, at)
}

// checkBudget enforces a --max-cost limit (microcredits) against the pre-run
// quote. The gate only trusts complete quotes: exact or estimated.
func checkBudget(quote *pricing.QuoteResult, limitMicros int64) error {
	if limitMicros <= 0 {
		return nil
	}
	if quote == nil || quote.Status == pricing.QuoteUnknown {
		return fmt.Errorf("--max-cost: no usable cost quote for this request (install a price pack with `vivat price add` and make sure the model/mode matches a tier, or omit --max-cost)")
	}
	if quote.Status == pricing.QuotePartial {
		return fmt.Errorf("--max-cost: price quote is incomplete (missing %s); cannot guarantee the cost stays under %s (complete the price pack or omit --max-cost)", strings.Join(quote.Missing, ", "), pricing.FormatYuan(limitMicros))
	}
	estimate := quote.Microcredits
	if quote.HighMicrocredits > estimate {
		estimate = quote.HighMicrocredits
	}
	if estimate > limitMicros {
		return fmt.Errorf("--max-cost: estimated cost %s %s (%s) exceeds the limit %s %s", pricing.FormatYuan(estimate), quote.Currency, quote.Status, pricing.FormatYuan(limitMicros), quote.Currency)
	}
	return nil
}

// inputMediaSeconds sums the durations of local references whose container
// headers can be probed. Remote URLs are not fetched for a quote.
func inputMediaSeconds(refs []protocol.MediaReference) float64 {
	var total float64
	for _, ref := range refs {
		if seconds, ok := probeRefSeconds(ref); ok {
			total += seconds
		}
	}
	return total
}

func probeRefSeconds(ref protocol.MediaReference) (float64, bool) {
	if !strings.HasPrefix(ref.DataURL, "data:") {
		return 0, false
	}
	_, payload, ok := strings.Cut(ref.DataURL, ",")
	if !ok {
		return 0, false
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return 0, false
	}
	f, err := os.CreateTemp("", "vivat-quote-*")
	if err != nil {
		return 0, false
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return 0, false
	}
	if err := f.Close(); err != nil {
		return 0, false
	}
	info := timeline.ProbeFile(name)
	if info.Duration == nil {
		return 0, false
	}
	return *info.Duration, true
}

// estimateTextTokens approximates a token count from text: CJK characters ≈
// 1 token each, other non-space characters ≈ 4 per token. It is deliberately
// simple — quotes are estimates; billing always uses the provider's usage.
// EstimateTextTokens approximates a token count for text (CJK ≈ 1 per rune,
// other script ≈ 4 characters per token). Shared with the built-in agent's
// usage estimation.
func EstimateTextTokens(text string) int64 { return estimateTextTokens(text) }

func estimateTextTokens(text string) int64 {
	cjk, other := countScriptRunes(text)
	if cjk == 0 && other == 0 {
		return 0
	}
	return int64(math.Ceil(float64(cjk) + float64(other)/4.0))
}

// estimateSpeechSeconds estimates spoken audio duration: CJK ≈ 4 chars/s,
// other characters ≈ 15 chars/s, minimum 1s for non-empty text.
func estimateSpeechSeconds(text string) float64 {
	cjk, other := countScriptRunes(text)
	if cjk == 0 && other == 0 {
		return 0
	}
	sec := float64(cjk)/4.0 + float64(other)/15.0
	if sec < 1 {
		sec = 1
	}
	return math.Round(sec*10) / 10
}

func countScriptRunes(text string) (cjk, other int) {
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r):
			cjk++
		case unicode.IsSpace(r):
		default:
			other++
		}
	}
	return cjk, other
}

// maxTokensHint returns a caller-supplied output-token limit from extra or
// provider options (maxTokens / max_tokens / maxOutputTokens), if any.
func maxTokensHint(req Request) int64 {
	if v, ok := numericHint(req.Extra); ok {
		return v
	}
	for _, opts := range req.ProviderOptions {
		if v, ok := numericHint(opts); ok {
			return v
		}
	}
	return 0
}

func numericHint(values map[string]any) (int64, bool) {
	for k, v := range values {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "maxtokens", "max_tokens", "maxoutputtokens", "max_output_tokens":
			switch t := v.(type) {
			case float64:
				if t > 0 {
					return int64(math.Round(t)), true
				}
			case int:
				if t > 0 {
					return int64(t), true
				}
			case int64:
				if t > 0 {
					return t, true
				}
			case json.Number:
				if n, err := t.Int64(); err == nil && n > 0 {
					return n, true
				}
			}
		}
	}
	return 0, false
}
