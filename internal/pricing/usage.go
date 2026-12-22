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
	TrackSeconds      float64 `json:"trackSeconds,omitempty"`
	Tracks            int     `json:"tracks,omitempty"`
	Images            int64   `json:"images,omitempty"`
	Chars             int64   `json:"chars,omitempty"`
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
		u.VideoInSeconds == 0 && u.VideoOutSeconds == 0 &&
		u.TrackSeconds == 0 && u.Tracks == 0 && u.Images == 0 && u.Chars == 0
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
	case "track_seconds":
		return u.TrackSeconds, true
	case "images":
		return float64(u.Images), true
	case "chars":
		return float64(u.Chars), true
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
	if ms, ok := numberAt(raw, "input_video_ms", "video_in_ms"); ok {
		u.VideoInSeconds = ms / 1000
	}
	if v, ok := numberAt(raw, "input_video_seconds", "video_in_seconds"); ok {
		u.VideoInSeconds = v
	}
	if v, ok := numberAt(raw, "output_video_seconds", "video_out_seconds"); ok {
		u.VideoOutSeconds = v
	}
	if v, ok := numberAt(raw, "track_seconds", "audio_track_seconds"); ok {
		u.TrackSeconds = v
	}
	if v, ok := numberAt(raw, "tracks", "audio_tracks"); ok && v > 0 {
		u.Tracks = int(math.Round(v))
	}
	if v, ok := numberAt(raw, "image_count", "images"); ok && v > 0 {
		u.Images = int64(math.Round(v))
	}
	if v, ok := numberAt(raw, "characters", "chars"); ok && v > 0 {
		u.Chars = int64(math.Round(v))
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
