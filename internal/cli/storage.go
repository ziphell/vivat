package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/timefmt"
)

const storageUsage = `usage: vivat storage status [--json]
       vivat storage gc [--dry-run] [--backend oss|vivat|all] [--tmp-max-age 24h] [--export-jobs-max-age 168h] [--json]
       vivat storage ls [--backend oss|vivat] [--expired] [--source <text>] [--json]
       vivat storage where <path|sha256|asset:<id>> [--json]
       vivat storage rm <path|sha256|asset:<id>> [--backend oss|vivat] [--json]
       vivat storage verify [--backend oss|vivat|all] [--prune] [--json]`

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
	case "ls", "list", "objects":
		return storageLs(e, args[1:])
	case "where":
		return storageWhere(e, args[1:])
	case "rm", "remove", "delete":
		return storageRm(e, args[1:])
	case "verify":
		return storageVerify(e, args[1:])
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
	} else if up.Mode() == "vivat" {
		ttlText = "server-managed"
	}
	if asJSON {
		payload := map[string]any{
			"configured":    true,
			"mode":          up.Mode(),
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
		}
		if up.Mode() == "vivat" {
			payload["baseUrl"] = up.BackendURL()
		}
		_ = writeJSON(e.out, "vivat.cli-storage-status@1", payload)
		return ExitOK
	}
	if up.Mode() == "vivat" {
		fmt.Fprintf(e.out, "object storage: vivat (vivat-maas Files API) / %s (server-managed expiry)\n", up.BackendURL())
	} else {
		fmt.Fprintf(e.out, "object storage: %s / %s / %s (prefix %s)\n", up.Setting.Provider, up.Setting.Bucket, up.Setting.Endpoint, up.Setting.PathPrefix)
	}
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
	backend := fs.String("backend", "", "which storage backend to clean: oss | vivat | all (default: the active backend)")
	tmpMaxAge := fs.Duration("tmp-max-age", 24*time.Hour, "remove scratch runs under $VIVAT_HOME/tmp older than this")
	jobsMaxAge := fs.Duration("export-jobs-max-age", 7*24*time.Hour, "remove finished export-job records/logs older than this")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage gc [--dry-run] [--backend oss|vivat|all] [--tmp-max-age 24h] [--export-jobs-max-age 168h] [--json]")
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
	// Staging attachments (uploaded but never sent to a session) expire after
	// DefaultStagingAttachmentTTL; session-bound attachments are never touched.
	if stgDeleted, stgFreed, stgErr := assets.NewStore(config.Home()).CleanupStagingAttachments(now, assets.DefaultStagingAttachmentTTL, *dryRun); stgErr == nil {
		local["stagingAttachmentsDeleted"] = stgDeleted
		local["stagingAttachmentsFreedBytes"] = stgFreed
	}

	res := materialize.GCResult{DryRun: *dryRun}
	backends := make([]string, 0, 2)
	var factories []func() (*materialize.Uploader, error)
	switch b := strings.ToLower(strings.TrimSpace(*backend)); b {
	case "oss", "vivat", "all":
		factories = storageUploaderFactories(cfg, b)
	default:
		// "" / auto: the single configured backend (storage.backend).
		factories = []func() (*materialize.Uploader, error){
			func() (*materialize.Uploader, error) { return materialize.New(cfg) },
		}
	}
	// Build each backend uploader only when its turn comes: an uploader holds
	// the shared index in memory and saves the whole map, so constructing them
	// all up front would let a stale copy overwrite the other backend's changes.
	for _, mk := range factories {
		up, e := mk()
		if e != nil {
			continue
		}
		backends = append(backends, up.Mode())
		r := up.GC(now, *dryRun)
		res.ObjectTTL = r.ObjectTTL
		res.Entries += r.Entries
		res.Expired += r.Expired
		res.Deleted += r.Deleted
		res.Removed += r.Removed
		res.Failed = append(res.Failed, r.Failed...)
		res.Keys = append(res.Keys, r.Keys...)
	}
	if len(backends) == 0 {
		// Object storage is not configured (local cleanup still happened).
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-storage-gc@1", map[string]any{
				"ok": true, "dryRun": *dryRun, "configured": false,
				"objectReason": materialize.ErrNotConfigured.Error(), "local": local,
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
		fmt.Fprintln(e.out, "object storage: not configured —", materialize.ErrNotConfigured)
		if *dryRun && len(local["tmpRemoved"].([]string))+len(local["exportJobsRemoved"].([]string)) > 0 {
			fmt.Fprintln(e.out, "(dry-run: nothing deleted)")
		}
		return ExitOK
	}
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
			"backends":  backends,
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
