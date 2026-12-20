// Package subtitles parses and formats SubRip (.srt) subtitle files.
//
// Cue times are milliseconds since the start of the media, matching the
// transcription protocol result and timeline overlay positions.
package subtitles

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Cue is one subtitle entry.
type Cue struct {
	Index   int    `json:"index,omitempty"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Text    string `json:"text"`
}

// ParseSRT parses a SubRip document. It tolerates a UTF-8 BOM, CRLF/CR line
// endings, a missing numeric index line, '.' or ',' as the millisecond
// separator, and SRT positioning settings after the end timestamp. Cues with
// empty text are dropped.
func ParseSRT(input string) ([]Cue, error) {
	s := strings.TrimPrefix(input, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	cues := make([]Cue, 0, 8)
	// Blocks are separated by one or more blank lines.
	for blockIndex, block := range splitBlocks(s) {
		lines := strings.Split(block, "\n")
		timing := 0
		first := strings.TrimSpace(lines[0])
		if len(lines) > 1 && isDigits(first) && strings.Contains(lines[1], "-->") {
			timing = 1
		}
		if !strings.Contains(lines[timing], "-->") {
			return nil, fmt.Errorf("srt block %d: missing timing line (%q)", blockIndex+1, first)
		}
		startMs, endMs, err := parseTimingLine(lines[timing])
		if err != nil {
			return nil, fmt.Errorf("srt block %d: %w", blockIndex+1, err)
		}
		textLines := make([]string, 0, len(lines)-timing-1)
		for _, line := range lines[timing+1:] {
			textLines = append(textLines, strings.TrimRight(line, " \t"))
		}
		text := strings.Join(textLines, "\n")
		text = strings.Trim(text, "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		cues = append(cues, Cue{Index: len(cues) + 1, StartMs: startMs, EndMs: endMs, Text: text})
	}
	return cues, nil
}

// FormatSRT renders cues as a SubRip document (numbered from 1, blank line
// between cues, trailing newline). Empty cues are skipped; negative starts
// clamp to 0 and non-positive durations become 1 ms so the output stays valid.
func FormatSRT(cues []Cue) string {
	var b strings.Builder
	n := 0
	for _, cue := range cues {
		text := normalizeCueText(cue.Text)
		if text == "" {
			continue
		}
		start, end := cue.StartMs, cue.EndMs
		if start < 0 {
			start = 0
		}
		if end <= start {
			end = start + 1
		}
		n++
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", n, FormatTimestamp(start), FormatTimestamp(end), text)
	}
	return b.String()
}

// FormatTimestamp renders milliseconds as HH:MM:SS,mmm.
func FormatTimestamp(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	hours := ms / 3600000
	ms %= 3600000
	minutes := ms / 60000
	ms %= 60000
	seconds := ms / 1000
	millis := ms % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", hours, minutes, seconds, millis)
}

// ParseTimestamp parses HH:MM:SS,mmm, HH:MM:SS.mmm or MM:SS,mmm into
// milliseconds.
func ParseTimestamp(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, errors.New("empty timestamp")
	}
	s = strings.ReplaceAll(s, ",", ".")
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("invalid timestamp %q", value)
	}
	var hours, minutes int
	var err error
	if len(parts) == 3 {
		if hours, err = parseNonNegative(parts[0]); err != nil {
			return 0, fmt.Errorf("invalid timestamp %q", value)
		}
		minutes, err = parseNonNegative(parts[1])
	} else {
		minutes, err = parseNonNegative(parts[0])
	}
	if err != nil || minutes > 59 {
		return 0, fmt.Errorf("invalid timestamp %q", value)
	}
	seconds, millis, err := parseSeconds(parts[len(parts)-1])
	if err != nil || seconds > 59 {
		return 0, fmt.Errorf("invalid timestamp %q", value)
	}
	return int64(hours)*3600000 + int64(minutes)*60000 + int64(seconds)*1000 + int64(millis), nil
}

// PlainText returns the cue texts, one per line, in cue order.
func PlainText(cues []Cue) string {
	lines := make([]string, 0, len(cues))
	for _, cue := range cues {
		if text := strings.TrimSpace(normalizeCueText(cue.Text)); text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, "\n")
}

// SingleLine returns the cue text flattened to one line (newlines become
// spaces), as timeline caption overlays store their text.
func SingleLine(text string) string {
	lines := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	parts := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, " ")
}

func normalizeCueText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue // a blank line would end the cue block
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func splitBlocks(s string) []string {
	lines := strings.Split(s, "\n")
	blocks := make([]string, 0, 8)
	cur := make([]string, 0, 4)
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, strings.Join(cur, "\n"))
			cur = cur[:0]
		}
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return blocks
}

func parseTimingLine(line string) (int64, int64, error) {
	left, right, ok := strings.Cut(line, "-->")
	if !ok {
		return 0, 0, fmt.Errorf("invalid timing line %q", line)
	}
	start, err := ParseTimestamp(left)
	if err != nil {
		return 0, 0, err
	}
	// Positioning settings (e.g. "align:start position:0%") may follow the end time.
	endField := ""
	if fields := strings.Fields(right); len(fields) > 0 {
		endField = fields[0]
	}
	end, err := ParseTimestamp(endField)
	if err != nil {
		return 0, 0, err
	}
	if end < start {
		return 0, 0, fmt.Errorf("cue ends before it starts (%s)", strings.TrimSpace(line))
	}
	return start, end, nil
}

func parseNonNegative(s string) (int, error) {
	if s == "" || !isDigits(s) {
		return 0, errors.New("not a number")
	}
	return strconv.Atoi(s)
}

func parseSeconds(s string) (int, int, error) {
	whole, frac, hasFrac := strings.Cut(s, ".")
	if !isDigits(whole) {
		return 0, 0, errors.New("not a number")
	}
	seconds, err := strconv.Atoi(whole)
	if err != nil {
		return 0, 0, err
	}
	if !hasFrac {
		return seconds, 0, nil
	}
	if frac == "" || !isDigits(frac) {
		return 0, 0, errors.New("not a fraction")
	}
	for len(frac) < 3 {
		frac += "0"
	}
	if len(frac) > 3 {
		frac = frac[:3]
	}
	millis, err := strconv.Atoi(frac)
	if err != nil {
		return 0, 0, err
	}
	return seconds, millis, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
