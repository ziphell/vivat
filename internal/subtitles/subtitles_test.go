package subtitles

import (
	"strings"
	"testing"
)

func TestFormatAndParseRoundTrip(t *testing.T) {
	cues := []Cue{
		{StartMs: 0, EndMs: 2015, Text: "大家好"},
		{StartMs: 3723004, EndMs: 3725000, Text: "第二句\n换行了"},
	}
	srt := FormatSRT(cues)
	want := "1\n00:00:00,000 --> 00:00:02,015\n大家好\n\n2\n01:02:03,004 --> 01:02:05,000\n第二句\n换行了\n\n"
	if srt != want {
		t.Fatalf("FormatSRT =\n%q\nwant\n%q", srt, want)
	}
	parsed, err := ParseSRT(srt)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed) != 2 {
		t.Fatalf("parsed = %+v", parsed)
	}
	if parsed[0].StartMs != 0 || parsed[0].EndMs != 2015 || parsed[0].Text != "大家好" {
		t.Fatalf("cue 0 = %+v", parsed[0])
	}
	if parsed[1].StartMs != 3723004 || parsed[1].EndMs != 3725000 || parsed[1].Text != "第二句\n换行了" {
		t.Fatalf("cue 1 = %+v", parsed[1])
	}
	if parsed[0].Index != 1 || parsed[1].Index != 2 {
		t.Fatalf("indices = %d,%d", parsed[0].Index, parsed[1].Index)
	}
}

func TestParseTolerance(t *testing.T) {
	// BOM, CRLF, '.' separator, missing index, positioning settings, blank trailing lines.
	input := "\ufeff00:00:01.500 --> 00:00:03.000 align:start position:0%\r\nHello\r\n\r\n2\r\n00:04,000 --> 00:05,250\r\n  Two lines  \r\nline two\r\n\r\n"
	cues, err := ParseSRT(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 2 {
		t.Fatalf("cues = %+v", cues)
	}
	if cues[0].StartMs != 1500 || cues[0].EndMs != 3000 || cues[0].Text != "Hello" {
		t.Fatalf("cue 0 = %+v", cues[0])
	}
	// MM:SS,mmm form and trailing-space trim (leading spaces preserved)
	if cues[1].StartMs != 4000 || cues[1].EndMs != 5250 || cues[1].Text != "  Two lines\nline two" {
		t.Fatalf("cue 1 = %+v", cues[1])
	}
}

func TestParseSkipsEmptyTextAndEmptyInput(t *testing.T) {
	if cues, err := ParseSRT("  \n\n"); err != nil || len(cues) != 0 {
		t.Fatalf("empty input: cues=%v err=%v", cues, err)
	}
	cues, err := ParseSRT("1\n00:00:00,000 --> 00:00:01,000\n\n2\n00:00:01,000 --> 00:00:02,000\nkept\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(cues) != 1 || cues[0].Text != "kept" {
		t.Fatalf("cues = %+v", cues)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"missing timing":    "1\nno timing here\n",
		"bad start":         "1\n00:00:xx,000 --> 00:00:01,000\nhi\n",
		"end before start":  "1\n00:00:05,000 --> 00:00:01,000\nhi\n",
		"bad separator":     "1\n00:00:01:000 --> 00:00:02,000\nhi\n",
		"minutes out range": "1\n00:99:00,000 --> 00:99:01,000\nhi\n",
	}
	for name, input := range cases {
		if _, err := ParseSRT(input); err == nil {
			t.Fatalf("%s: expected error for %q", name, input)
		}
	}
}

func TestTimestamps(t *testing.T) {
	cases := []struct {
		ms   int64
		text string
	}{
		{0, "00:00:00,000"},
		{1, "00:00:00,001"},
		{999, "00:00:00,999"},
		{61001, "00:01:01,001"},
		{3661001, "01:01:01,001"},
		{360000000, "100:00:00,000"},
		{-5, "00:00:00,000"},
	}
	for _, tc := range cases {
		if got := FormatTimestamp(tc.ms); got != tc.text {
			t.Fatalf("FormatTimestamp(%d) = %q, want %q", tc.ms, got, tc.text)
		}
		if tc.ms >= 0 {
			back, err := ParseTimestamp(tc.text)
			if err != nil || back != tc.ms {
				t.Fatalf("ParseTimestamp(%q) = %d, %v", tc.text, back, err)
			}
		}
	}
	for _, bad := range []string{"", "12", "aa:bb:cc,ddd", "00:00:00,", "00:00:00,abcd", "-1:00:00,000"} {
		if _, err := ParseTimestamp(bad); err == nil {
			t.Fatalf("ParseTimestamp(%q) expected error", bad)
		}
	}
}

func TestFormatNormalizationAndPlainText(t *testing.T) {
	srt := FormatSRT([]Cue{
		{StartMs: -100, EndMs: -50, Text: "clamped"},
		{StartMs: 1000, EndMs: 1000, Text: "zero length"},
		{StartMs: 2000, EndMs: 3000, Text: "  \n  "},
		{StartMs: 4000, EndMs: 5000, Text: "line one\n\nline two"},
	})
	if strings.Contains(srt, "clamped") == false {
		t.Fatalf("clamped cue missing: %s", srt)
	}
	if !strings.Contains(srt, "1\n00:00:00,000 --> 00:00:00,001\nclamped") {
		t.Fatalf("clamp/zero-length normalization wrong:\n%s", srt)
	}
	if !strings.Contains(srt, "2\n00:00:01,000 --> 00:00:01,001\nzero length") {
		t.Fatalf("zero-length normalization wrong:\n%s", srt)
	}
	if strings.Contains(srt, "4\n00:00:04,000") {
		t.Fatalf("empty cue should not consume a number:\n%s", srt)
	}
	if !strings.Contains(srt, "3\n00:00:04,000 --> 00:00:05,000\nline one\nline two") {
		t.Fatalf("blank line inside cue should be dropped:\n%s", srt)
	}
	if got := PlainText([]Cue{{Text: " a "}, {Text: ""}, {Text: "b\nc"}}); got != "a\nb\nc" {
		t.Fatalf("PlainText = %q", got)
	}
	if got := SingleLine("  line one\n\n line two "); got != "line one line two" {
		t.Fatalf("SingleLine = %q", got)
	}
}
