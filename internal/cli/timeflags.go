package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

// EnvTimeZone names the display time zone for human-readable text output when
// no --utc / --timezone flag is given ("local", "utc", or an IANA name).
// Machine output (--json, MCP, records on disk) is always UTC.
const EnvTimeZone = "VIVAT_TZ"

type timeFlags struct {
	utc  bool
	zone string
}

// extractTimeFlags pulls the global display-time flags (--utc, --timezone /
// --tz) out from anywhere on the command line. Arguments after "--" are left
// untouched.
func extractTimeFlags(args []string) (timeFlags, []string) {
	var f timeFlags
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch {
		case a == "--utc":
			f.utc = true
		case a == "--tz" || a == "--timezone":
			if i+1 < len(args) {
				f.zone = strings.TrimSpace(args[i+1])
				i++
			}
		case strings.HasPrefix(a, "--tz="):
			f.zone = strings.TrimSpace(strings.TrimPrefix(a, "--tz="))
		case strings.HasPrefix(a, "--timezone="):
			f.zone = strings.TrimSpace(strings.TrimPrefix(a, "--timezone="))
		default:
			rest = append(rest, a)
		}
	}
	return f, rest
}

// applyTimePolicy resolves the display zone: flag > VIVAT_TZ >
// config.time.timezone > local system zone.
func applyTimePolicy(f timeFlags) error {
	if f.utc && f.zone != "" {
		return fmt.Errorf("--utc and --timezone cannot be combined")
	}
	if f.utc {
		timefmt.Configure(true, time.UTC)
		return nil
	}
	zone, source := f.zone, "--timezone"
	if zone == "" {
		if v := strings.TrimSpace(os.Getenv(EnvTimeZone)); v != "" {
			zone, source = v, EnvTimeZone
		}
	}
	if zone == "" {
		if cfg, err := config.Load(); err == nil {
			if v := strings.TrimSpace(cfg.Time.Timezone); v != "" {
				zone, source = v, "config time.timezone"
			}
		}
	}
	p, err := timefmt.ResolveZone(zone)
	if err != nil {
		return fmt.Errorf("%s: %v", source, err)
	}
	timefmt.Configure(p.UTC, p.Loc)
	return nil
}

// cmdTime reports the CLI's current view of "now": the canonical UTC instant
// and the display zone text output uses. Agents ask this instead of guessing.
func cmdTime(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 0 {
		fmt.Fprintln(e.err, "usage: vivat time [--json]")
		return ExitUsage
	}
	now := time.Now()
	zone := timefmt.ZoneName()
	offset := now.In(timefmt.Location()).Format("-07:00")
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-time@1", map[string]any{
			"now":     timefmt.RFC3339(now),
			"unix":    now.Unix(),
			"zone":    zone,
			"offset":  offset,
			"display": timefmt.Full(now),
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "now %s  (UTC %s)\n", timefmt.Full(now), timefmt.RFC3339(now))
	fmt.Fprintf(e.out, "zone %s  UTC%s\n", zone, offset)
	return ExitOK
}
