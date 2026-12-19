package cli

import (
	"fmt"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
)

const storageUsage = `usage: vivat storage status [--json]
       vivat storage gc [--dry-run] [--json]`

func cmdStorage(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, storageUsage)
		return ExitUsage
	}
	switch args[0] {
	case "status", "show":
		return storageStatus(e, args[1:])
	case "gc", "prune":
		return storageGC(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown storage subcommand %q\n%s\n", args[0], storageUsage)
		return ExitUsage
	}
}

func storageStatus(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage status [--json]")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	up, uerr := materialize.New(cfg)
	if uerr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-storage-status@1", map[string]any{
				"configured": false, "reason": uerr.Error(),
			})
			return ExitOK
		}
		fmt.Fprintln(e.out, "object storage: not configured —", uerr)
		return ExitOK
	}
	now := time.Now()
	entries := up.Entries()
	expired := up.Expired(now)
	type entryView struct {
		Key        string     `json:"key"`
		UploadedAt time.Time  `json:"uploadedAt"`
		ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
		Expired    bool       `json:"expired"`
	}
	views := make([]entryView, 0, len(entries))
	stale := map[string]bool{}
	for _, x := range expired {
		stale[x.Key] = true
	}
	for _, entry := range entries {
		v := entryView{Key: entry.Key, UploadedAt: entry.UploadedAt, Expired: stale[entry.Key]}
		if exp := up.ExpiresAt(entry); !exp.IsZero() {
			e := exp
			v.ExpiresAt = &e
		}
		views = append(views, v)
	}
	ttl := up.ObjectTTL()
	ttlText := "never"
	if ttl > 0 {
		ttlText = ttl.String()
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-status@1", map[string]any{
			"configured":    true,
			"provider":      up.Setting.Provider,
			"bucket":        up.Setting.Bucket,
			"endpoint":      up.Setting.Endpoint,
			"pathPrefix":    up.Setting.PathPrefix,
			"publicBaseUrl": up.Setting.PublicBaseURL,
			"objectTtl":     ttlText,
			"index":         up.IndexPath(),
			"objects":       len(views),
			"expired":       len(expired),
			"entries":       views,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "object storage: %s / %s / %s (prefix %s)\n", up.Setting.Provider, up.Setting.Bucket, up.Setting.Endpoint, up.Setting.PathPrefix)
	fmt.Fprintf(e.out, "objectTtl: %s · objects: %d · expired: %d · index: %s\n", ttlText, len(views), len(expired), up.IndexPath())
	for _, v := range views {
		state := "ok"
		if v.Expired {
			state = "expired"
		}
		fmt.Fprintf(e.out, "  %-9s %s  uploaded %s\n", state, v.Key, v.UploadedAt.Format(time.RFC3339))
	}
	return ExitOK
}

func storageGC(e *env, args []string) int {
	fs := newFlagSet("storage gc")
	dryRun := fs.Bool("dry-run", false, "list expired objects without deleting them")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage gc [--dry-run] [--json]")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	up, uerr := materialize.New(cfg)
	if uerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-storage-gc@1", map[string]any{"ok": false, "error": uerr.Error()})
		} else {
			fmt.Fprintln(e.err, uerr)
		}
		return ExitCapability
	}
	res := up.GC(time.Now(), *dryRun)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-gc@1", map[string]any{
			"ok":        true,
			"dryRun":    res.DryRun,
			"objectTtl": res.ObjectTTL.String(),
			"entries":   res.Entries,
			"expired":   res.Expired,
			"deleted":   res.Deleted,
			"removed":   res.Removed,
			"failed":    res.Failed,
			"keys":      res.Keys,
		})
		return ExitOK
	}
	mode := "gc"
	if res.DryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "storage %s: entries=%d expired=%d deleted=%d removed=%d\n", mode, res.Entries, res.Expired, res.Deleted, res.Removed)
	for _, k := range res.Keys {
		fmt.Fprintf(e.out, "  expired %s\n", k)
	}
	for _, f := range res.Failed {
		fmt.Fprintf(e.err, "warning: delete failed (object left for the bucket lifecycle rule): %s\n", f)
	}
	if res.DryRun && res.Expired > 0 {
		fmt.Fprintln(e.out, "(dry-run: nothing deleted)")
	}
	return ExitOK
}
