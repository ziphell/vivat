package cli

import (
	"fmt"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

const storageUsage = `usage: vivat storage status [--json]
       vivat storage gc [--dry-run] [--tmp-max-age 24h] [--export-jobs-max-age 168h] [--json]`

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
	local := localStorageStats()
	up, uerr := materialize.New(cfg)
	if uerr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-storage-status@1", map[string]any{
				"configured": false, "reason": uerr.Error(), "local": local,
			})
			return ExitOK
		}
		fmt.Fprintln(e.out, "object storage: not configured —", uerr)
		printLocalStats(e, local)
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
			"local":         local,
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
		fmt.Fprintf(e.out, "  %-9s %s  uploaded %s\n", state, v.Key, timefmt.Full(v.UploadedAt))
	}
	printLocalStats(e, local)
	return ExitOK
}

func printLocalStats(e *env, local map[string]any) {
	fmt.Fprintf(e.out, "assets (资产):     %v item(s) (%s)\n",
		local["assets"], humanBytes(toInt64(local["assetsBytes"])))
	fmt.Fprintf(e.out, "tasks (任务):      %v job(s) · %v export-job(s) (%s)\n",
		local["jobs"], local["exportJobs"], humanBytes(toInt64(local["exportJobsBytes"])))
	fmt.Fprintf(e.out, "resources (资源):  scratch %v run(s) (%s) at %v · models %s · prepared %v (%s) · vectors (%s)\n",
		local["tmpRuns"], humanBytes(toInt64(local["tmpBytes"])), local["tmpDir"],
		humanBytes(toInt64(local["modelsBytes"])),
		local["preparedEntries"], humanBytes(toInt64(local["preparedBytes"])),
		humanBytes(toInt64(local["vectorsBytes"])))
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	}
	return 0
}

func storageGC(e *env, args []string) int {
	fs := newFlagSet("storage gc")
	dryRun := fs.Bool("dry-run", false, "list what would be deleted without deleting anything")
	tmpMaxAge := fs.Duration("tmp-max-age", 24*time.Hour, "remove scratch runs under $VIVAT_HOME/tmp older than this")
	jobsMaxAge := fs.Duration("export-jobs-max-age", 7*24*time.Hour, "remove finished export-job records/logs older than this")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage gc [--dry-run] [--tmp-max-age 24h] [--export-jobs-max-age 168h] [--json]")
		return ExitUsage
	}
	if *tmpMaxAge < 0 || *jobsMaxAge < 0 {
		fmt.Fprintln(e.err, "ages must be >= 0")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	now := time.Now()
	local := gcLocal(now, *dryRun, *tmpMaxAge, *jobsMaxAge)

	up, uerr := materialize.New(cfg)
	if uerr != nil {
		// Local cleanup still happened; object storage is simply not configured.
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-storage-gc@1", map[string]any{
				"ok": true, "dryRun": *dryRun, "configured": false,
				"objectReason": uerr.Error(), "local": local,
			})
			return ExitOK
		}
		mode := "gc"
		if *dryRun {
			mode = "dry-run"
		}
		fmt.Fprintf(e.out, "storage %s (local): tmp removed=%d freed=%s · export-jobs removed=%d freed=%s · frame-previews removed=%d freed=%s\n",
			mode, len(local["tmpRemoved"].([]string)), humanBytes(toInt64(local["tmpFreedBytes"])),
			len(local["exportJobsRemoved"].([]string)), humanBytes(toInt64(local["exportJobsFreed"])),
			len(local["framePreviewsRemoved"].([]string)), humanBytes(toInt64(local["framePreviewsFreedBytes"])))
		fmt.Fprintln(e.out, "object storage: not configured —", uerr)
		if *dryRun && len(local["tmpRemoved"].([]string))+len(local["exportJobsRemoved"].([]string)) > 0 {
			fmt.Fprintln(e.out, "(dry-run: nothing deleted)")
		}
		return ExitOK
	}
	res := up.GC(now, *dryRun)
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
			"local":     local,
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
	fmt.Fprintf(e.out, "storage %s (local): tmp removed=%d freed=%s · export-jobs removed=%d freed=%s · frame-previews removed=%d freed=%s\n",
		mode, len(local["tmpRemoved"].([]string)), humanBytes(toInt64(local["tmpFreedBytes"])),
		len(local["exportJobsRemoved"].([]string)), humanBytes(toInt64(local["exportJobsFreed"])),
		len(local["framePreviewsRemoved"].([]string)), humanBytes(toInt64(local["framePreviewsFreedBytes"])))
	for _, p := range local["framePreviewsRemoved"].([]string) {
		fmt.Fprintf(e.out, "  frame-preview %s\n", p)
	}
	for _, p := range local["tmpRemoved"].([]string) {
		fmt.Fprintf(e.out, "  tmp %s\n", p)
	}
	for _, id := range local["exportJobsRemoved"].([]string) {
		fmt.Fprintf(e.out, "  export-job %s\n", id)
	}
	if res.DryRun && (res.Expired > 0 || len(local["tmpRemoved"].([]string))+len(local["exportJobsRemoved"].([]string)) > 0) {
		fmt.Fprintln(e.out, "(dry-run: nothing deleted)")
	}
	return ExitOK
}
