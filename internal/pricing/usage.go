package pricing

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Usage is vivat's normalized usage vector for one job. Token terms are split
// into non-overlapping billable components:
//
//	total input = InputTextTokens + InputAudioTokens + CachedTextTokens + CachedAudioTokens + CacheWriteTokens
//
// Duration/count meters feed unit-priced tiers (audio/video seconds, track
// seconds, items).
type Usage struct {
	InputTextTokens   int64   `json:"inputTextTokens,omitempty"`
	InputAudioTokens  int64   `json:"inputAudioTokens,omitempty"`
	CachedTextTokens  int64   `json:"cachedTextTokens,omitempty"`
	CachedAudioTokens int64   `json:"cachedAudioTokens,omitempty"`
	CacheWriteTokens  int64   `json:"cacheWriteTokens,omitempty"`
	OutputTokens      int64   `json:"outputTokens,omitempty"`
	AudioOutSeconds   float64 `json:"audioOutSeconds,omitempty"`
	AudioInSeconds    float64 `json:"audioInSeconds,omitempty"`
	VideoInSeconds    float64 `json:"videoInSeconds,omitempty"`
	VideoOutSeconds   float64 `json:"videoOutSeconds,omitempty"`
	VideoTotalSeconds float64 `json:"videoTotalSeconds,omitempty"`
	TrackSeconds      float64 `json:"trackSeconds,omitempty"`
	Tracks            int     `json:"tracks,omitempty"`
	Images            int64   `json:"images,omitempty"`
	InputImages       int64   `json:"inputImages,omitempty"`
	Chars             int64   `json:"chars,omitempty"`
	// TTSChars is the weighted TTS character count: Han characters ×2, all
	// other runes ×1 (matching vivat-maas billing unit `ttschar` / TTS 3.0).
	TTSChars int64 `json:"ttsChars,omitempty"`
}

// TotalInputTokens is the token count tier ranges are matched against: every
// input-side token (uncached text/audio plus cache hits and cache writes).
func (u Usage) TotalInputTokens() int64 {
	return u.InputTextTokens + u.InputAudioTokens + u.CachedTextTokens + u.CachedAudioTokens + u.CacheWriteTokens
}

// IsZero reports whether no usage component was recognized.
func (u Usage) IsZero() bool {
	return u.TotalInputTokens() == 0 && u.OutputTokens == 0 &&
		u.AudioOutSeconds == 0 && u.AudioInSeconds == 0 &&
		u.VideoInSeconds == 0 && u.VideoOutSeconds == 0 && u.VideoTotalSeconds == 0 &&
		u.TrackSeconds == 0 && u.Tracks == 0 && u.Images == 0 && u.InputImages == 0 && u.Chars == 0 && u.TTSChars == 0
}

// MeterValue returns the value of a unit-priced meter.
func (u Usage) MeterValue(meter string) (float64, bool) {
	switch meter {
	case "audio_out_seconds":
		return u.AudioOutSeconds, true
	case "audio_in_seconds":
		return u.AudioInSeconds, true
	case "video_in_seconds":
		return u.VideoInSeconds, true
	case "video_out_seconds":
		return u.VideoOutSeconds, true
	case "video_total_seconds":
		if u.VideoTotalSeconds > 0 {
			return u.VideoTotalSeconds, true
		}
		return u.VideoInSeconds + u.VideoOutSeconds, true
	case "track_seconds":
		return u.TrackSeconds, true
	case "images":
		return float64(u.Images), true
	case "chars":
		return float64(u.Chars), true
	case "tts_chars":
		return float64(u.TTSChars), true
	}
	return 0, false
}

// Derive fills meters that can be derived from stored output assets when the
// raw usage does not carry them: the audio track count from the audio assets
// produced, and track_seconds from output audio seconds × tracks (Seed Audio
// 1.5 audio separation bills per track-second).
func (u *Usage) Derive(audioAssets int) {
	if audioAssets > 0 && u.Tracks == 0 {
		u.Tracks = audioAssets
	}
	if u.TrackSeconds == 0 && u.AudioOutSeconds > 0 && u.Tracks > 0 {
		u.TrackSeconds = u.AudioOutSeconds * float64(u.Tracks)
	}
}

// NormalizeUsage maps a raw provider usage object onto the normalized Usage
// vector. It understands the common shapes: OpenAI-style prompt_tokens /
// completion_tokens (with prompt_tokens_details), Anthropic-style input/output
// tokens with cache_read / cache_creation tokens, DeepSeek-style
// prompt_cache_hit/miss tokens, and the duration fields used by audio/video
// providers (duration_ms). Unknown fields are ignored; unrecognized usage
// yields the zero Usage.
func NormalizeUsage(raw map[string]any) Usage {
	var u Usage
	if len(raw) == 0 {
		return u
	}

	// Durations. Seed Audio 1.5 reports billable audio length as
	// usage.duration_ms (milliseconds of model output audio).
	if ms, ok := numberAt(raw, "duration_ms", "output_audio_ms", "audio_out_ms"); ok {
		u.AudioOutSeconds = ms / 1000
	}
	if v, ok := numberAt(raw, "output_audio_seconds", "audio_out_seconds"); ok {
		u.AudioOutSeconds = v
	}
	if ms, ok := numberAt(raw, "input_audio_ms", "audio_in_ms"); ok {
		u.AudioInSeconds = ms / 1000
	}
	if v, ok := numberAt(raw, "input_audio_seconds", "audio_in_seconds"); ok {
		u.AudioInSeconds = v
	}
	var vin, vout, vtotal float64
	vinKnown, voutKnown, totalKnown := false, false, false
	if ms, ok := numberAt(raw, "input_video_ms", "video_in_ms"); ok && ms > 0 {
		vin, vinKnown = ms/1000, true
	}
	if v, ok := numberAt(raw, "input_video_seconds", "video_in_seconds", "input_video_duration", "input_seconds"); ok && v > 0 {
		vin, vinKnown = v, true
	}
	if ms, ok := numberAt(raw, "output_video_ms", "video_out_ms"); ok && ms > 0 {
		vout, voutKnown = ms/1000, true
	}
	if v, ok := numberAt(raw, "output_video_seconds", "video_out_seconds", "output_video_duration", "output_seconds"); ok && v > 0 {
		vout, voutKnown = v, true
	}
	if v, ok := numberAt(raw, "total_seconds"); ok && v > 0 {
		vtotal, totalKnown = v, true
	}
	// DashScope video usage reports `duration` as the billable total seconds
	// (input reference video + output). Only treat bare `duration` as video
	// when the usage carries other video markers; audio usage uses duration_ms.
	videoMarkers := vinKnown || voutKnown || totalKnown
	if _, ok := numberAt(raw, "video_count"); ok {
		videoMarkers = true
	}
	if v, ok := numberAt(raw, "duration"); ok && v > 0 && videoMarkers && !totalKnown {
		vtotal, totalKnown = v, true
	}
	if vinKnown {
		u.VideoInSeconds = vin
	}
	if voutKnown {
		u.VideoOutSeconds = vout
	}
	switch {
	case totalKnown:
		u.VideoTotalSeconds = vtotal
		if !vinKnown && !voutKnown {
			u.VideoOutSeconds = vtotal
		} else if vinKnown && !voutKnown && vtotal > vin {
			u.VideoOutSeconds = vtotal - vin
		} else if !vinKnown && voutKnown && vtotal > vout {
			u.VideoInSeconds = vtotal - vout
		}
	case vinKnown && voutKnown:
		u.VideoTotalSeconds = vin + vout
	}
	if v, ok := numberAt(raw, "track_seconds", "audio_track_seconds"); ok {
		u.TrackSeconds = v
	}
	if v, ok := numberAt(raw, "tracks", "audio_tracks"); ok && v > 0 {
		u.Tracks = int(math.Round(v))
	}
	if v, ok := numberAt(raw, "generated_images", "generatedImages"); ok && v > 0 {
		u.Images = int64(math.Round(v))
	} else if v, ok := numberAt(raw, "image_count", "images"); ok && v > 0 {
		u.Images = int64(math.Round(v))
	}
	if v, ok := numberAt(raw, "input_images", "inputImages", "input_image_count", "inputImageCount"); ok && v > 0 {
		u.InputImages = int64(math.Round(v))
	}
	if v, ok := numberAt(raw, "characters", "chars"); ok && v > 0 {
		u.Chars = int64(math.Round(v))
	}
	if v, ok := numberAt(raw, "tts_characters", "tts_chars", "weighted_characters", "weighted_chars"); ok && v > 0 {
		u.TTSChars = int64(math.Round(v))
	}

	// Token usage.
	if v, ok := numberAt(raw, "prompt_tokens"); ok {
		normalizeOpenAIStyle(&u, raw, v)
	} else if hit, ok := numberAt(raw, "prompt_cache_hit_tokens"); ok {
		miss, _ := numberAt(raw, "prompt_cache_miss_tokens")
		normalizeOpenAIStyle(&u, raw, hit+miss)
	} else if v, ok := numberAt(raw, "input_tokens"); ok {
		normalizeAnthropicStyle(&u, raw, v)
	}
	// Video providers may report only output tokens (completion_tokens) or a
	// single total_tokens field with no prompt/input counterpart.
	if u.OutputTokens == 0 {
		if v, ok := numberAt(raw, "completion_tokens", "completionTokens"); ok && v > 0 {
			u.OutputTokens = int64(math.Round(v))
		} else if u.TotalInputTokens() == 0 {
			if v, ok := numberAt(raw, "total_tokens", "totalTokens"); ok && v > 0 {
				u.OutputTokens = int64(math.Round(v))
			}
		}
	}
	return u
}

// normalizeOpenAIStyle handles prompt_tokens / completion_tokens shapes where
// prompt_tokens already includes cache hits (and possibly audio tokens).
func normalizeOpenAIStyle(u *Usage, raw map[string]any, promptTokens float64) {
	if v, ok := numberAt(raw, "completion_tokens"); ok {
		u.OutputTokens = int64(math.Round(v))
	}
	cached, _ := numberAt(raw,
		"prompt_tokens_details.cached_tokens",
		"input_tokens_details.cached_tokens",
		"prompt_cache_hit_tokens",
		"cached_tokens",
		"cache_read_tokens",
	)
	audio, _ := numberAt(raw,
		"prompt_tokens_details.audio_tokens",
		"input_tokens_details.audio_tokens",
		"audio_tokens",
	)
	cachedAudio, _ := numberAt(raw,
		"prompt_tokens_details.cached_audio_tokens",
		"input_tokens_details.cached_audio_tokens",
		"cached_audio_tokens",
	)
	write, _ := numberAt(raw,
		"prompt_tokens_details.cache_write_tokens",
		"input_tokens_details.cache_write_tokens",
		"cache_write_tokens",
		"cache_creation_input_tokens",
	)
	assignTokens(u, promptTokens, cached, cachedAudio, audio, write)
}

// normalizeAnthropicStyle handles input_tokens / output_tokens shapes where
// input_tokens excludes cache reads and cache writes.
func normalizeAnthropicStyle(u *Usage, raw map[string]any, inputTokens float64) {
	if v, ok := numberAt(raw, "output_tokens"); ok {
		u.OutputTokens = int64(math.Round(v))
	}
	read, _ := numberAt(raw,
		"cache_read_input_tokens",
		"cache_read_tokens",
		"cached_tokens",
	)
	write, _ := numberAt(raw,
		"cache_creation_input_tokens",
		"cache_creation_tokens",
		"cache_write_tokens",
	)
	assignTokens(u, inputTokens+read+write, read, 0, 0, write)
}

// assignTokens splits a total input count into non-overlapping components.
// cached is a subset of totalInput, cachedAudio is a subset of cached, audio
// (total audio input) is a subset of totalInput, and write is a subset of
// totalInput disjoint from cached/audio.
func assignTokens(u *Usage, totalInput, cached, cachedAudio, audio, write float64) {
	t := nonNegative(totalInput)
	c := clamp(nonNegative(cached), 0, t)
	ca := clamp(nonNegative(cachedAudio), 0, c)
	a := clamp(nonNegative(audio), 0, t)
	ca = clamp(ca, 0, a)
	w := clamp(nonNegative(write), 0, t)
	if c+w > t {
		w = t - c
	}
	u.CachedAudioTokens = ca
	u.CachedTextTokens = c - ca
	u.InputAudioTokens = a - ca
	text := t - a - (c - ca) - w
	if text < 0 {
		text = 0
	}
	u.InputTextTokens = text
	u.CacheWriteTokens = w
}

func nonNegative(v float64) int64 {
	if v <= 0 || math.IsNaN(v) {
		return 0
	}
	return int64(math.Round(v))
}

func clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func numberAt(m map[string]any, paths ...string) (float64, bool) {
	for _, path := range paths {
		if v, ok := lookupPath(m, path); ok {
			if f, ok := toFloat(v); ok {
				return f, true
			}
		}
	}
	return 0, false
}

func lookupPath(root any, path string) (any, bool) {
	cur := root
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok || cur == nil {
			return nil, false
		}
	}
	return cur, true
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

// isHan reports whether r is a Han ideograph (the weighting set used by
// vivat-maas CountTts3Chars: CJK Unified Ideographs + extensions A–G and
// compatibility ideographs).
func isHan(r rune) bool {
	return r >= 0x3400 && r <= 0x4dbf || r >= 0x4e00 && r <= 0x9fff || r >= 0xf900 && r <= 0xfaff ||
		r >= 0x20000 && r <= 0x2ebef || r >= 0x30000 && r <= 0x323af
}

// CountTTSChars counts TTS-weighted characters: every Han character counts 2,
// every other rune counts 1 (matching Doubao TTS 3.0 billing and vivat-maas
// billing unit ttschar).
func CountTTSChars(text string) int {
	n := 0
	for _, r := range text {
		if isHan(r) {
			n += 2
		} else {
			n++
		}
	}
	return n
}
