package timefmt

import (
	"strings"
	"testing"
	"time"
)

func withPolicy(t *testing.T, p Policy) {
	t.Helper()
	prev := Snapshot()
	Configure(p.UTC, p.Loc)
	t.Cleanup(func() { Restore(prev) })
}

func TestParseAcceptsExplicitOffsets(t *testing.T) {
	cases := map[string]string{
		"2026-12-29T15:00:00+08:00":  "2026-12-29T07:00:00Z",
		"2026-12-29T07:00:00Z":       "2026-12-29T07:00:00Z",
		"2026-12-29T07:00:00z":       "2026-12-29T07:00:00Z",
		"2026-12-29 15:00:00 +08:00": "2026-12-29T07:00:00Z",
		"2026-12-29 15:00:00+08:00":  "2026-12-29T07:00:00Z",
		"2026-12-29 15:00 +08:00":    "2026-12-29T07:00:00Z",
		"2026-12-29T15:00+08:00":     "2026-12-29T07:00:00Z",
		"2026-12-29T15:00:00+0800":   "2026-12-29T07:00:00Z",
		"2026-12-29T02:00:00-05:00":  "2026-12-29T07:00:00Z",
		" 2026-12-29T07:00:00.5Z ":   "2026-12-29T07:00:00.5Z",
		"2026-12-29T07:00:00+00:00":  "2026-12-29T07:00:00Z",
		"2026-12-29T05:30:45+05:45":  "2026-12-28T23:45:45Z",
	}
	for in, want := range cases {
		if want == "" {
			continue
		}
		got, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", in, err)
		}
		if got.Location() != time.UTC {
			t.Fatalf("Parse(%q) location = %v, want UTC", in, got.Location())
		}
		wt, _ := time.Parse(time.RFC3339Nano, want)
		if !got.Equal(wt) {
			t.Fatalf("Parse(%q) = %s, want %s", in, got, wt)
		}
	}
}

func TestParseRejectsBareTimes(t *testing.T) {
	for _, in := range []string{
		"",
		"2026-12-29",
		"2026-12-29 15:00",
		"2026-12-29T15:00",
		"2026-12-29 15:00:00",
		"2026-12-29T15:00:00",
		"15:00",
		"yesterday",
		"2026-12-29T15:00:00+0800x",
	} {
		_, err := Parse(in)
		if err == nil {
			t.Fatalf("Parse(%q) succeeded, want error", in)
		}
		if in != "" && !strings.Contains(err.Error(), "UTC offset") {
			t.Fatalf("Parse(%q) error = %v, want an offset hint", in, err)
		}
	}
}

func TestDisplayFormattingFollowsPolicy(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Skipf("Asia/Shanghai unavailable: %v", err)
	}
	instant := time.Date(2026, 12, 29, 7, 4, 5, 0, time.UTC)

	withPolicy(t, Policy{Loc: shanghai})
	if got := Short(instant); got != "2026-12-29 15:04" {
		t.Fatalf("Short local = %q", got)
	}
	if got := Clock(instant); got != "15:04:05" {
		t.Fatalf("Clock local = %q", got)
	}
	if got := Full(instant); got != "2026-12-29 15:04:05 +08:00" {
		t.Fatalf("Full local = %q", got)
	}
	if got := ZoneName(); got != "Asia/Shanghai" {
		t.Fatalf("ZoneName = %q", got)
	}
	// Full's text form round-trips through Parse to the same instant.
	back, perr := Parse(Full(instant))
	if perr != nil || !back.Equal(instant) {
		t.Fatalf("Parse(Full()) = %s, %v; want %s", back, perr, instant)
	}

	withPolicy(t, Policy{UTC: true, Loc: shanghai})
	if got := Short(instant); got != "2026-12-29 07:04" {
		t.Fatalf("Short --utc = %q", got)
	}
	if got := Full(instant); got != "2026-12-29 07:04:05 +00:00" {
		t.Fatalf("Full --utc = %q", got)
	}
	if got := ZoneName(); got != "UTC" {
		t.Fatalf("ZoneName --utc = %q", got)
	}
	if got := RFC3339(instant.In(shanghai)); got != "2026-12-29T07:04:05Z" {
		t.Fatalf("RFC3339 = %q", got)
	}
}

func TestZeroTimesRenderEmpty(t *testing.T) {
	var z time.Time
	if Short(z) != "" || Clock(z) != "" || Full(z) != "" {
		t.Fatalf("zero time should render empty")
	}
}

func TestResolveZone(t *testing.T) {
	p, err := ResolveZone("")
	if err != nil || p.UTC {
		t.Fatalf("ResolveZone(\"\") = %+v, %v", p, err)
	}
	p, err = ResolveZone("local")
	if err != nil || p.UTC {
		t.Fatalf("ResolveZone(local) = %+v, %v", p, err)
	}
	for _, name := range []string{"utc", "UTC", "Z"} {
		p, err = ResolveZone(name)
		if err != nil || !p.UTC || p.Loc != time.UTC {
			t.Fatalf("ResolveZone(%q) = %+v, %v", name, p, err)
		}
	}
	p, err = ResolveZone("Asia/Shanghai")
	if err != nil || p.UTC || p.Loc.String() != "Asia/Shanghai" {
		t.Fatalf("ResolveZone(Asia/Shanghai) = %+v, %v", p, err)
	}
	if _, err := ResolveZone("Mars/Olympus"); err == nil {
		t.Fatalf("unknown zone should error")
	}
}
