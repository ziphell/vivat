// Package timefmt centralizes how vivat renders and parses timestamps.
//
// Two planes, one rule each:
//
//   - Machine plane (--json, MCP results, records on disk): always UTC, RFC 3339
//     with a Z suffix. Nothing here changes that.
//   - Human plane (text tables and listings): rendered in the display zone —
//     the process's local zone by default, UTC with --utc, or the zone named by
//     --timezone / VIVAT_TZ / config.time.timezone — with the numeric offset
//     spelled out so the value can be copied straight back into a flag.
//
// Parsing is strict about zones: timestamps must carry an explicit UTC offset
// ("Z" or "+08:00"). A bare wall-clock time is refused, because guessing the
// zone is how agents silently end up eight hours off.
package timefmt

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Policy is the display zone for human-readable output.
type Policy struct {
	// UTC forces the display zone to UTC (the --utc flag / timezone "utc").
	UTC bool
	// Loc is the display location when UTC is false.
	Loc *time.Location
}

var (
	mu  sync.RWMutex
	cur = Policy{Loc: time.Local}
)

// Snapshot returns the active policy (for save/restore around one invocation).
func Snapshot() Policy {
	mu.RLock()
	defer mu.RUnlock()
	return cur
}

// Configure sets the display policy. A nil loc means time.Local.
func Configure(utc bool, loc *time.Location) {
	if loc == nil {
		loc = time.Local
	}
	mu.Lock()
	cur = Policy{UTC: utc, Loc: loc}
	mu.Unlock()
}

// Restore puts back a policy captured with Snapshot.
func Restore(p Policy) { Configure(p.UTC, p.Loc) }

// Reset returns to the default (local zone).
func Reset() { Configure(false, time.Local) }

// Location is the zone text output is rendered in.
func Location() *time.Location {
	mu.RLock()
	defer mu.RUnlock()
	if cur.UTC {
		return time.UTC
	}
	if cur.Loc == nil {
		return time.Local
	}
	return cur.Loc
}

// IsUTC reports whether text output is pinned to UTC.
func IsUTC() bool {
	mu.RLock()
	defer mu.RUnlock()
	return cur.UTC
}

// ZoneName is the display zone's IANA-style name ("UTC", "Local", "Asia/Shanghai").
func ZoneName() string {
	if IsUTC() {
		return "UTC"
	}
	return Location().String()
}

// ResolveZone maps a zone setting to a policy: "" or "local" is the system
// zone, "utc" pins UTC, anything else must be an IANA name.
func ResolveZone(name string) (Policy, error) {
	z := strings.TrimSpace(name)
	switch strings.ToLower(z) {
	case "", "local":
		return Policy{Loc: time.Local}, nil
	case "utc", "z":
		return Policy{UTC: true, Loc: time.UTC}, nil
	}
	loc, err := time.LoadLocation(z)
	if err != nil {
		return Policy{}, fmt.Errorf("unknown time zone %q (use local, utc, or an IANA name like Asia/Shanghai)", z)
	}
	return Policy{Loc: loc}, nil
}

// In converts t into the display zone.
func In(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.In(Location())
}

// Short renders a list/table timestamp: "2026-12-29 15:04" in the display zone.
func Short(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return In(t).Format("2006-01-02 15:04")
}

// Clock renders a time-of-day only: "15:04:05".
func Clock(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return In(t).Format("15:04:05")
}

// Full renders a detail timestamp with its numeric offset, e.g.
// "2026-12-29 15:48:43 +08:00" — readable by a person and accepted back by Parse.
func Full(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return In(t).Format("2006-01-02 15:04:05 -07:00")
}

// RFC3339 renders the canonical machine form: UTC, "Z" suffix.
func RFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// Normalize returns t in UTC, the only form records on disk should carry.
func Normalize(t time.Time) time.Time { return t.UTC() }

var (
	offsetSpaceRE = regexp.MustCompile(`(\d) +([+-]\d{2}:?\d{2})$`)
	zoneSuffixRE  = regexp.MustCompile(`(?i)(Z|[+-]\d{2}:?\d{2})$`)
)

// Parse reads a timestamp that carries an explicit UTC offset — RFC 3339, plus
// the relaxed text forms Full produces ("2026-12-29 15:48:43 +08:00") and
// minute precision. It returns the instant in UTC. A bare wall-clock time
// (no Z / no offset) or a bare date is refused with an explanatory error.
func Parse(s string) (time.Time, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return time.Time{}, errors.New("empty time: want RFC 3339 with a UTC offset, e.g. 2026-01-02T15:04:05+08:00 or 2026-01-02T07:04:05Z")
	}
	norm := raw
	if len(norm) > 10 && norm[10] == ' ' {
		norm = norm[:10] + "T" + strings.TrimSpace(norm[11:])
	}
	norm = offsetSpaceRE.ReplaceAllString(norm, "$1$2")
	if strings.HasSuffix(norm, "z") {
		norm = norm[:len(norm)-1] + "Z"
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z0700",
		"2006-01-02T15:04Z07:00",
		"2006-01-02T15:04Z0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, norm); err == nil {
			return t.UTC(), nil
		}
	}
	if !hasExplicitOffset(raw) {
		return time.Time{}, fmt.Errorf("invalid time %q: missing UTC offset — give an RFC 3339 timestamp with a zone, e.g. 2026-01-02T15:04:05+08:00 or 2026-01-02T07:04:05Z", raw)
	}
	return time.Time{}, fmt.Errorf("invalid time %q: want RFC 3339 with a UTC offset, e.g. 2026-01-02T15:04:05+08:00 or 2026-01-02T07:04:05Z", raw)
}

// hasExplicitOffset reports whether raw carries a clock with a zone designator
// (so a bare date like "2026-12-29" or a bare clock like "2026-12-29 15:00"
// does not count).
func hasExplicitOffset(raw string) bool {
	if len(raw) <= 10 || (raw[10] != ' ' && raw[10] != 'T' && raw[10] != 't') {
		return false
	}
	clock := raw[11:]
	if !strings.Contains(clock, ":") {
		return false
	}
	return zoneSuffixRE.MatchString(strings.TrimSpace(raw))
}
