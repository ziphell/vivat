package gen

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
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

// requestPromptText returns the prompt text used for char/token estimation
// (prompt plus instruction text when present).
func requestPromptText(req Request) string {
	text := strings.TrimSpace(req.Prompt)
	if instr := strings.TrimSpace(req.Instructions); instr != "" {
		if text != "" {
			text += "\n"
		}
		text += instr
	}
	return text
}

// inputDerivedUsage returns meter values determined by the request itself:
// prompt characters (plain and TTS-weighted), requested counts/durations, and
// probed local/inlined input-media durations. Manifest mode `estimate`
// mappings are pre-run predictions only and are applied in estimateRequest;
// they never settle a finished job.
func inputDerivedUsage(req Request) pricing.Usage {
	var u pricing.Usage
	text := requestPromptText(req)
	if text != "" {
		if runes := int64(utf8.RuneCountInString(text)); runes > 0 {
			u.Chars = runes
		}
		if weighted := int64(pricing.CountTTSChars(text)); weighted > 0 {
			u.TTSChars = weighted
		}
	}
	if (req.Capability == protocol.CapabilityImage || req.Capability == protocol.CapabilityVideo) && len(req.Images) > 0 {
		u.InputImages = int64(len(req.Images))
	}
	if req.Capability == protocol.CapabilityVideo && req.Duration > 0 {
		u.VideoOutSeconds = float64(req.Duration)
	}
	videoSeconds := inputMediaSeconds(req.Videos)
	audioSeconds := inputMediaSeconds(req.Audios)
	if videoSeconds > 0 {
		u.VideoInSeconds = videoSeconds
	}
	if audioSeconds > 0 {
		u.AudioInSeconds = audioSeconds
	}
	return u
}

// estimateInputMediaTokens mirrors the gateway's coarse media input token
// estimates (images 520, audio 256, video 8192) so local text quotes include
// input-dependent media usage. Provider usage remains authoritative at billing.
func estimateInputMediaTokens(req Request) int64 {
	return int64(len(req.Images))*520 + int64(len(req.Audios))*256 + int64(len(req.Videos))*8192
}

// effectiveImageModeCount returns the reservation upper bound for layer
// decomposition or sequential group mode, or 0 when neither mode is enabled.
func effectiveImageModeCount(req Request) int64 {
	if req.Capability != protocol.CapabilityImage || req.ImageParameters == nil {
		return 0
	}
	layer, _ := req.ImageParameters["layerDecomposition"].(bool)
	sequential, _ := req.ImageParameters["sequential"].(bool)
	if !layer && !sequential {
		return 0
	}
	switch v := req.ImageParameters["maxImages"].(type) {
	case int:
		if v > 0 {
			return int64(v)
		}
	case int64:
		if v > 0 {
			return v
		}
	case float64:
		if v >= 1 {
			return int64(math.Round(v))
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n > 0 {
			return n
		}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
			return n
		}
	}
	if layer {
		return 30
	}
	return 15
}

// estimateRequest predicts the billable usage of a request from its inputs:
// prompt text, requested counts, probed input-media durations and the mode's
// manifest estimate rules. It never calls a provider.
func estimateRequest(req Request, adapter protocol.Adapter) estimateInput {
	md := adapter.Metadata()
	mode, estimate := protocol.ResolveModeWithEstimate(md.Modes, buildGenerationRequest(req, adapter, ""))
	out := estimateInput{mode: mode, basis: map[string]string{}}
	out.usage = inputDerivedUsage(req)
	out.basis["perRequest"] = "input"
	if out.usage.Chars > 0 {
		out.basis["chars"] = "input"
	}
	if out.usage.TTSChars > 0 {
		out.basis["tts_chars"] = "input"
	}
	if out.usage.InputImages > 0 {
		out.basis["inputImages"] = "input"
	}
	// Output image count is output-dependent and settled from the response or
	// stored output assets; the request count / maxImages is only a quote
	// prediction and never locks final cost.
	if req.Capability == protocol.CapabilityImage {
		predicted := int64(req.ImageCount)
		if n := effectiveImageModeCount(req); n > 0 {
			predicted = n
		} else if predicted <= 0 {
			predicted = 1
		}
		out.usage.Images = predicted
		out.basis["images"] = "estimated"
	}
	if out.usage.VideoOutSeconds > 0 {
		out.basis["video_out_seconds"] = "input"
	}
	if out.usage.VideoInSeconds > 0 {
		out.basis["video_in_seconds"] = "input"
	}
	if out.usage.AudioInSeconds > 0 {
		out.basis["audio_in_seconds"] = "input"
	}
	// Manifest `estimate` mappings predict output-dependent meters from input
	// media duration for quotes only. They are marked "estimated" so the quote
	// never locks the final cost; settlement uses provider usage / output probe.
	videoSeconds := out.usage.VideoInSeconds
	audioSeconds := out.usage.AudioInSeconds
	for target, source := range estimate {
		switch {
		case target == "audio_out_seconds" && source == "video_in_seconds" && videoSeconds > 0:
			out.usage.AudioOutSeconds = videoSeconds
			out.basis[target] = "estimated"
		case target == "audio_out_seconds" && source == "audio_in_seconds" && audioSeconds > 0:
			out.usage.AudioOutSeconds = audioSeconds
			out.basis[target] = "estimated"
		case target == "video_out_seconds" && source == "video_in_seconds" && videoSeconds > 0 && out.usage.VideoOutSeconds == 0:
			out.usage.VideoOutSeconds = videoSeconds
			out.basis[target] = "estimated"
		case target == "video_out_seconds" && source == "audio_in_seconds" && audioSeconds > 0 && out.usage.VideoOutSeconds == 0:
			out.usage.VideoOutSeconds = audioSeconds
			out.basis[target] = "estimated"
		}
	}
	text := requestPromptText(req)
	if req.Capability == protocol.CapabilityText {
		inputTokens := int64(0)
		if text != "" {
			inputTokens = estimateTextTokens(text)
		}
		// Split audio media tokens from text/image/video input tokens so packs
		// with a dedicated audio-input rate (e.g. Doubao Seed 2.1 Lite) quote it.
		audioMediaTokens := int64(len(req.Audios)) * 256
		inputTokens += estimateInputMediaTokens(req) - audioMediaTokens
		if inputTokens > 0 {
			out.usage.InputTextTokens = inputTokens
			out.basis["inputPerMillion"] = "estimated"
		}
		if audioMediaTokens > 0 {
			out.usage.InputAudioTokens = audioMediaTokens
			out.basis["inputAudioPerMillion"] = "estimated"
		}
		if max := maxTokensHint(req); max > 0 {
			out.usage.OutputTokens = max
			out.basis["outputPerMillion"] = "estimated"
		} else {
			out.unknown = append(out.unknown, "outputPerMillion")
		}
	}

	// Manifest-declared track estimates (audio separation: track_seconds ←
	// audio_in_seconds): central one track, high bound six tracks.
	for target, source := range estimate {
		if target == "track_seconds" && source == "audio_in_seconds" && audioSeconds > 0 {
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

// selectorContext exposes request-derived facts to selector-based price tiers
// (price pack selector: vquality, videoSeconds, mode, …).
func selectorContext(req Request, mode string, adapter protocol.Adapter, usage pricing.Usage) map[string]string {
	ctx := map[string]string{}
	if m := strings.TrimSpace(mode); m != "" {
		ctx["mode"] = m
	}
	if tokens := usage.TotalInputTokens(); tokens > 0 {
		ctx["input_tokens"] = strconv.FormatInt(tokens, 10)
	}
	if hour := time.Now().In(time.FixedZone("CST", 8*3600)).Hour(); hour >= 22 || hour < 6 {
		ctx["time_window"] = "offpeak"
	} else {
		ctx["time_window"] = "peak"
	}
	if req.Capability == protocol.CapabilityImage {
		if px, ok := imageOutputPixels(req, adapter); ok {
			ctx["image_pixels"] = strconv.FormatInt(px, 10)
		}
	}
	if req.Capability == protocol.CapabilityVideo {
		// Video price tiers: Seedance uses content.type, Kling uses settings.*.
		if len(req.Videos) > 0 {
			ctx["content.type"] = "video_url"
			role := strings.ToLower(strings.TrimSpace(req.Videos[0].Role))
			if role == "base_video" || role == "edit_video" {
				ctx["contents.type"] = "base_video"
			} else {
				ctx["contents.type"] = "feature_video"
			}
		}
		audio := "off"
		if req.GenerateAudio != nil && *req.GenerateAudio {
			audio = "native"
		}
		for _, opts := range req.ProviderOptions {
			if v, ok := opts["audio"].(string); ok && strings.TrimSpace(v) != "" {
				audio = strings.ToLower(strings.TrimSpace(v))
				break
			}
		}
		ctx["settings.audio"] = audio
	}
	if req.Capability == protocol.CapabilityVideo && len(req.Videos) > 0 {
		meta := req.Videos[0].Metadata
		if w, okW := metaFloat(meta, protocol.MediaWidthKey); okW && w > 0 {
			if h, okH := metaFloat(meta, protocol.MediaHeightKey); okH && h > 0 {
				shortEdge := w
				if h < shortEdge {
					shortEdge = h
				}
				label := "4k"
				switch {
				case shortEdge <= 720:
					label = "720p"
				case shortEdge <= 1080:
					label = "1080p"
				case shortEdge <= 1440:
					label = "2k"
				}
				ctx["input_resolution"] = label
				ctx["input_width_px"] = strconv.FormatFloat(w, 'f', -1, 64)
				ctx["input_height_px"] = strconv.FormatFloat(h, 'f', -1, 64)
			}
		}
		fps := 0.0
		for _, opts := range req.ProviderOptions {
			if v, ok := metaFloat(opts, "fps"); ok && v > 0 {
				fps = v
				break
			}
		}
		if fps <= 0 {
			if v, ok := metaFloat(meta, protocol.MediaFPSKey); ok && v > 0 {
				fps = v
			}
		}
		if fps > 0 {
			ctx["fps"] = strconv.FormatFloat(fps, 'f', -1, 64)
			ctx["input_fps"] = strconv.FormatFloat(fps, 'f', -1, 64)
		}
	}
	if r := strings.ToLower(strings.TrimSpace(req.Resolution)); r != "" {
		ctx["vquality"] = r
		ctx["resolution"] = r
		ctx["settings.resolution"] = r
	}
	if req.Duration > 0 {
		ctx["videoSeconds"] = strconv.Itoa(req.Duration)
	}
	if q := strings.ToLower(strings.TrimSpace(req.Quality)); q != "" {
		ctx["quality"] = q
	}
	if req.ImageCount > 0 {
		ctx["imageCount"] = strconv.Itoa(req.ImageCount)
	}
	if len(req.Images) > 0 {
		ctx["referenceImages"] = strconv.Itoa(len(req.Images))
	}
	if req.GenerateAudio != nil {
		ctx["videoGenerateAudio"] = strconv.FormatBool(*req.GenerateAudio)
	}
	return ctx
}

// imageOutputPixels predicts the per-image output pixel count of an image
// request from the protocol's actual create body (computed by BuildCreate,
// e.g. Seedream aspect ratio + resolution presets). It never depends on media
// references, so it is safe to call before uploads/materialization.
func imageOutputPixels(req Request, adapter protocol.Adapter) (int64, bool) {
	if req.Capability != protocol.CapabilityImage || adapter == nil {
		return 0, false
	}
	gr := buildGenerationRequest(req, adapter, "")
	gr.Images, gr.Videos, gr.Audios, gr.Subtitles = nil, nil, nil, nil
	gr.Inputs = nil
	spec, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{Request: gr})
	if err != nil {
		return 0, false
	}
	body, ok := spec.Body.(map[string]any)
	if !ok {
		return 0, false
	}
	for _, k := range []string{"size", "image_size", "imageSize", "resolution", "area"} {
		if raw, ok := body[k].(string); ok {
			if px, ok := parseImagePixelsValue(raw); ok {
				return px, true
			}
		}
	}
	if w, ok := numericInt64(body["width"]); ok {
		if h, ok := numericInt64(body["height"]); ok && w > 0 && h > 0 {
			return w * h, true
		}
	}
	return 0, false
}

func parseImagePixelsValue(raw string) (int64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	s = strings.ReplaceAll(s, "×", "x")
	s = strings.ReplaceAll(s, "*", "x")
	parts := strings.Split(s, "x")
	if len(parts) == 2 {
		w, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		h, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err1 == nil && err2 == nil && w > 0 && h > 0 {
			return w * h, true
		}
		return 0, false
	}
	s = strings.TrimSuffix(s, "px")
	switch strings.TrimSpace(s) {
	case "1k", "1.0k":
		return 1024 * 1024, true
	case "1.5k":
		return 1536 * 1536, true
	case "2k", "2.0k":
		return 2048 * 2048, true
	case "4k", "4.0k":
		return 4096 * 4096, true
	}
	return 0, false
}

func numericInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(math.Round(n)), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i, true
		}
		if f, err := n.Float64(); err == nil {
			return int64(math.Round(f)), true
		}
	}
	return 0, false
}

// computeQuote prices a request before it runs, from predicted usage. It
// returns nil when no pack is installed or no entry matches.
func computeQuote(req Request, adapter protocol.Adapter, at time.Time) *pricing.QuoteResult {
	q, _ := computeQuoteWithSnapshot(req, adapter, at)
	return q
}

// computeQuoteWithSnapshot prices a request and returns the minimal pack entry
// snapshot matched at the same time. Jobs store the snapshot so post-run local
// billing uses the same locked price version as the pre-run quote.
func computeQuoteWithSnapshot(req Request, adapter protocol.Adapter, at time.Time) (*pricing.QuoteResult, *pricing.Pack) {
	ix := pricing.Load(config.Home())
	if ix.Empty() {
		return nil, nil
	}
	est := estimateRequest(req, adapter)
	keys := quoteKeys(req, adapter)
	if req.Capability == protocol.CapabilityVideo && est.usage.OutputTokens == 0 && packHasOutputTokenTiers(ix, keys) {
		if tokens, ok := estimateVideoOutputTokens(req, est.usage.VideoInSeconds); ok {
			est.usage.OutputTokens = tokens
			est.basis["outputPerMillion"] = "estimated"
		}
	}
	q := ix.Quote(keys, pricing.QuoteInput{
		Mode:     est.mode,
		Usage:    est.usage,
		Basis:    est.basis,
		High:     est.high,
		Unknown:  est.unknown,
		Selector: selectorContext(req, est.mode, adapter, est.usage),
	}, at)
	applyBaseQuote(q, pricing.LoadRates(config.Home()))
	return q, ix.SnapshotFor(keys)
}

// packHasOutputTokenTiers reports whether the matched pack entry prices video
// output by token (Seedance-style outputPerMillion tiers), so the quote can
// predict output tokens from duration/resolution/ratio.
func packHasOutputTokenTiers(ix *pricing.Index, keys []string) bool {
	if ix == nil {
		return false
	}
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		for _, view := range ix.FindEntries(key) {
			if !strings.EqualFold(view.Key, key) {
				continue
			}
			for _, t := range view.Entry.Tiers {
				if t.OutputPerMillion != nil {
					return true
				}
			}
		}
	}
	return false
}

// estimateVideoOutputTokens mirrors the gateway's Seedance token formula:
// ceil((outputSeconds + referenceVideoSeconds) × width × height × 24 / 1024).
// Quotes are estimates; settlement uses provider-reported completion_tokens.
func estimateVideoOutputTokens(req Request, inputVideoSeconds float64) (int64, bool) {
	if req.Capability != protocol.CapabilityVideo {
		return 0, false
	}
	seconds := float64(req.Duration)
	if seconds <= 0 {
		seconds = 5
	}
	if inputVideoSeconds > 0 {
		seconds += inputVideoSeconds
	}
	var pixels int64
	aspect := strings.TrimSpace(req.AspectRatio)
	if parts := strings.SplitN(strings.ToLower(aspect), "x", 2); len(parts) == 2 {
		w, errW := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		h, errH := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if errW == nil && errH == nil && w > 0 && h > 0 {
			pixels = w * h
		}
	}
	if pixels <= 0 {
		shortEdge := int64(720)
		switch strings.ToLower(strings.TrimSpace(req.Resolution)) {
		case "480", "480p":
			shortEdge = 480
		case "720", "720p":
			shortEdge = 720
		case "1080", "1080p":
			shortEdge = 1080
		case "2k", "1440p":
			shortEdge = 1440
		case "4k", "2160p":
			shortEdge = 2160
		}
		ratio := 16.0 / 9.0
		if parts := strings.SplitN(aspect, ":", 2); len(parts) == 2 {
			w, errW := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
			h, errH := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
			if errW == nil && errH == nil && w > 0 && h > 0 {
				ratio = w / h
			}
		}
		if ratio <= 0 {
			ratio = 16.0 / 9.0
		}
		var width, height int64
		if ratio >= 1 {
			height = shortEdge
			width = int64(math.Round(float64(shortEdge) * ratio))
		} else {
			width = shortEdge
			height = int64(math.Round(float64(shortEdge) / ratio))
		}
		pixels = width * height
	}
	if pixels <= 0 {
		return 0, false
	}
	tokens := int64(math.Ceil(seconds * float64(pixels) * 24 / 1024))
	if tokens < 1 {
		tokens = 1
	}
	return tokens, true
}

// applyBaseQuote attaches the USD-anchor and primary-currency equivalents of a
// quote so agents can compare across providers regardless of each pack's
// currency.
func applyBaseQuote(q *pricing.QuoteResult, rates pricing.Rates) {
	if q == nil {
		return
	}
	q.BaseCurrency = rates.Currency()
	if q.Status == pricing.QuoteUnknown || q.Status == pricing.QuoteBilledByUsage {
		return
	}
	if usd, ok := rates.ConvertTo(q.Microcredits, q.Currency, pricing.AnchorCurrency); ok {
		q.USDMicrocredits = usd
		q.USDCost = pricing.FormatYuan(usd)
	}
	if base, ok := rates.Convert(q.Microcredits, q.Currency); ok {
		q.BaseMicrocredits = base
		q.BaseCost = pricing.FormatYuan(base)
	}
}

// checkBudget enforces a --max-cost limit against the pre-run quote. The limit
// is expressed in limitCurrency when given (any currency with a USD-anchored
// rate) or in the user's primary currency (config pricing.currency, default
// USD) otherwise; the quote keeps the native pack currency and is converted to
// the limit currency through the USD anchor before comparing. The gate only
// trusts complete quotes: exact or estimated.
func checkBudget(quote *pricing.QuoteResult, limitMicros int64, limitCurrency string, rates pricing.Rates) error {
	if limitMicros <= 0 {
		return nil
	}
	primary := rates.Currency()
	target := strings.ToUpper(strings.TrimSpace(limitCurrency))
	if target == "" {
		target = primary
	}
	if _, ok := rates.Rate(target); !ok {
		return fmt.Errorf("--max-cost: %s", rateError(target, target, primary))
	}
	if quote == nil || quote.Status == pricing.QuoteUnknown || quote.Status == pricing.QuoteBilledByUsage {
		return fmt.Errorf("--max-cost: no usable cost quote for this request (install a price pack with `vivat price add` and make sure the model/mode matches a tier, or omit --max-cost)")
	}
	if quote.Status == pricing.QuotePartial {
		return fmt.Errorf("--max-cost: price quote is incomplete (missing %s); cannot guarantee the cost stays under %s %s (complete the price pack or omit --max-cost)", strings.Join(quote.Missing, ", "), pricing.FormatYuan(limitMicros), target)
	}
	native := quote.Currency
	if native == "" {
		native = primary
	}
	estimate, ok := rates.ConvertTo(quote.Microcredits, quote.Currency, target)
	if !ok {
		return fmt.Errorf("--max-cost: %s", rateError(native, target, primary))
	}
	if quote.HighMicrocredits > quote.Microcredits {
		high, ok := rates.ConvertTo(quote.HighMicrocredits, quote.Currency, target)
		if !ok {
			return fmt.Errorf("--max-cost: %s", rateError(native, target, primary))
		}
		if high > estimate {
			estimate = high
		}
	}
	if estimate > limitMicros {
		if native == target {
			return fmt.Errorf("--max-cost: estimated cost %s %s exceeds the limit %s %s (%s)", pricing.FormatYuan(quote.Microcredits), native, pricing.FormatYuan(limitMicros), target, quote.Status)
		}
		return fmt.Errorf("--max-cost: estimated cost %s %s (≈ %s %s) exceeds the limit %s %s (%s)", pricing.FormatYuan(quote.Microcredits), native, pricing.FormatYuan(estimate), target, pricing.FormatYuan(limitMicros), target, quote.Status)
	}
	return nil
}

// rateError explains a missing exchange rate for currency (needed to compare a
// quote in another currency against target). It never assumes parity; rates are
// always expressed per 1 USD.
func rateError(currency, target, primary string) string {
	msg := fmt.Sprintf("no exchange rate for %s (rates are USD-based: 1 USD = ? %s)", currency, currency)
	if target != "" && target != primary && currency != target {
		msg += fmt.Sprintf(" needed to compare with the %s limit", target)
	}
	return msg + fmt.Sprintf("; configure it with `vivat price rate %s <units per USD>` in %s", currency, config.Path())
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
	if ref.Metadata != nil {
		if v, ok := ref.Metadata[protocol.MediaDurationSecondsKey].(float64); ok && v > 0 {
			return v, true
		}
	}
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
// other script ≈ 4 characters per token). Shared with text token estimation.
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
