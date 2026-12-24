package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/update"
	"github.com/vivat-ai/vivat/internal/version"
)

// cmdUpdate checks the release channel served from dl.vivat-ai.com and, unless
// --check is given, replaces the running binary with the newer build.
//
//	vivat update [--check] [--channel stable|next] [--base-url URL] [--json]
func cmdUpdate(e *env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			printUpdateHelp(e.out)
			return ExitOK
		}
	}
	fs := newFlagSet("update")
	checkOnly := fs.Bool("check", false, "report whether an update is available without installing it")
	channel := fs.String("channel", "", "release channel: stable | next (default: next for prerelease builds, stable otherwise)")
	baseURL := fs.String("base-url", "", "distribution base URL (default https://dl.vivat-ai.com or $VIVAT_UPDATE_BASE_URL)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		printUpdateHelp(e.err)
		return ExitUsage
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(e.err, "unexpected positional arguments: %s\n", strings.Join(fs.Args(), " "))
		return ExitUsage
	}

	current := version.Version
	ch := strings.TrimSpace(*channel)
	if ch == "" {
		ch = strings.TrimSpace(os.Getenv(update.EnvChannel))
	}
	if ch == "" {
		ch = update.DefaultChannel(current)
	}
	base := update.BaseURL(*baseURL)
	client := update.DefaultClient()

	ctx := context.Background()
	res, err := update.Check(ctx, client, base, ch, current)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-update@1", map[string]any{
				"current": current, "channel": ch, "updated": false, "error": err.Error(),
			})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return exitForUpdateError(err)
	}

	out := map[string]any{
		"current":     res.Current,
		"channel":     res.Channel,
		"latest":      res.Latest,
		"available":   res.Available,
		"platform":    res.Platform,
		"manifestUrl": res.ManifestURL,
		"updated":     false,
	}
	if res.Notes != "" {
		out["notes"] = res.Notes
	}
	if res.Asset != nil {
		out["asset"] = map[string]any{"url": update.ResolveURL(base, res.Asset.URL), "sha256": res.Asset.SHA256, "size": res.Asset.Size}
	}

	if !res.Available {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-update@1", out)
			return ExitOK
		}
		fmt.Fprintf(e.out, "vivat %s is up to date (%s channel, latest %s)\n", res.Current, res.Channel, res.Latest)
		return ExitOK
	}

	if *checkOnly {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-update@1", out)
			return ExitOK
		}
		fmt.Fprintf(e.out, "update available: %s → %s (%s channel)\n", res.Current, res.Latest, res.Channel)
		fmt.Fprintf(e.out, "  platform %s\n  download %s\n  run `vivat update` to install\n", res.Platform, update.ResolveURL(base, res.Asset.URL))
		return ExitOK
	}

	if !*asJSON {
		fmt.Fprintf(e.out, "updating vivat %s → %s (%s channel)\n", res.Current, res.Latest, res.Channel)
	}
	dest, err := update.Install(ctx, client, base, *res.Asset)
	if err != nil {
		if *asJSON {
			out["error"] = err.Error()
			_ = writeJSON(e.out, "vivat.cli-update@1", out)
		} else {
			fmt.Fprintln(e.err, err)
		}
		return exitForUpdateError(err)
	}
	out["updated"] = true
	out["exe"] = dest
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-update@1", out)
		return ExitOK
	}
	fmt.Fprintf(e.out, "updated to vivat %s → %s\n", res.Latest, dest)
	return ExitOK
}

// exitForUpdateError maps update failures: a missing channel manifest or a
// missing platform build is a capability gap, anything else a plain error.
func exitForUpdateError(err error) int {
	msg := err.Error()
	if strings.Contains(msg, "HTTP 404") || strings.Contains(msg, "no build for") {
		return ExitCapability
	}
	return ExitError
}

func printUpdateHelp(w io.Writer) {
	fmt.Fprint(w, `usage: vivat update [--check] [--channel stable|next] [--base-url URL] [--json]

Self-update from vivat's own distribution domain (default https://dl.vivat-ai.com).
  --check     report whether a newer build exists; do not install
  --channel   stable | next (default: next on prerelease builds such as 0.1.0-dev,
              stable otherwise; env VIVAT_UPDATE_CHANNEL)
  --base-url  override the distribution origin (env VIVAT_UPDATE_BASE_URL)

The channel manifest (update/<channel>.json) lists each platform build with its
SHA-256; the download is verified before the running binary is replaced in place.
`)
}
