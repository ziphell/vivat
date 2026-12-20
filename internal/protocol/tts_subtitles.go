package protocol

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/subtitles"
)

// streamedSubtitles collects subtitle timing from streamed JSON audio frames.
// Two upstream shapes are supported (word times in seconds):
//
//   - Doubao TTS 2.0 unidirectional sentence:
//     {"sentence":{"text":"…","words":[{"word":"…","startTime":0.1,"endTime":0.3}]}, …}
//   - Doubao TTS 3.0 alignment event:
//     {"event":"alignment","text":"…","words":[{"word":"…","startTime":0.1,"endTime":0.3}]}
type streamedSubtitles struct {
	cues []subtitles.Cue
}

func (c *streamedSubtitles) addFrame(frame map[string]any) {
	if cue, ok := streamedSubtitleCue(frame); ok {
		c.cues = append(c.cues, cue)
	}
}

// reference formats the collected cues as one SRT data URL media reference
// (gen.Run stores it as an application/x-subrip asset).
func (c *streamedSubtitles) reference() (MediaReference, bool) {
	if len(c.cues) == 0 {
		return MediaReference{}, false
	}
	sort.SliceStable(c.cues, func(i, j int) bool {
		if c.cues[i].StartMs != c.cues[j].StartMs {
			return c.cues[i].StartMs < c.cues[j].StartMs
		}
		return c.cues[i].EndMs < c.cues[j].EndMs
	})
	srt := subtitles.FormatSRT(c.cues)
	if srt == "" {
		return MediaReference{}, false
	}
	return MediaReference{
		Kind:     "subtitle",
		MIMEType: "application/x-subrip",
		Name:     "subtitles.srt",
		Role:     "translated",
		DataURL:  "data:application/x-subrip;base64," + base64.StdEncoding.EncodeToString([]byte(srt)),
	}, true
}

func streamedSubtitleCue(frame map[string]any) (subtitles.Cue, bool) {
	event := strings.ToLower(strings.TrimSpace(manifestString(firstNonNilPathValue(frame, "event"))))
	var source map[string]any
	if event == "alignment" {
		source = frame
	} else if raw := pathValue(frame, "sentence"); raw != nil {
		if object, ok := raw.(map[string]any); ok {
			source = object
		}
	}
	if source == nil {
		return subtitles.Cue{}, false
	}
	text := strings.TrimSpace(manifestString(firstNonNilPathValue(source, "text")))
	words := manifestArray(firstNonNilPathValue(source, "words"))
	startMs, endMs := int64(0), int64(0)
	seen := false
	var joined strings.Builder
	for _, raw := range words {
		word, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		joined.WriteString(manifestString(firstNonNilPathValue(word, "word", "text")))
		start, hasStart := wordTimeSeconds(word, "startTime", "start_time")
		end, hasEnd := wordTimeSeconds(word, "endTime", "end_time")
		if !hasStart || !hasEnd {
			continue
		}
		s := int64(math.Round(start * 1000))
		e := int64(math.Round(end * 1000))
		if !seen || s < startMs {
			startMs = s
		}
		if !seen || e > endMs {
			endMs = e
		}
		seen = true
	}
	if text == "" {
		text = strings.TrimSpace(joined.String())
	}
	if !seen || text == "" {
		return subtitles.Cue{}, false
	}
	if endMs <= startMs {
		endMs = startMs + 1
	}
	return subtitles.Cue{StartMs: startMs, EndMs: endMs, Text: text}, true
}

func wordTimeSeconds(word map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		value, exists := word[key]
		if !exists || value == nil {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return typed, true
		case int:
			return float64(typed), true
		case json.Number:
			if f, err := typed.Float64(); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}
