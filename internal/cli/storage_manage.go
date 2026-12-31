package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
)

const storageManageUsage = `       vivat storage ls [--backend oss|vivat] [--expired] [--source <text>] [--json]
       vivat storage where <path|sha256|asset:<id>> [--json]
       vivat storage rm <path|sha256|asset:<id>> [--backend oss|vivat] [--json]
       vivat storage verify [--backend oss|vivat|all] [--prune] [--json]

     Verification only checks the vivat-maas metadata database (for the vivat
     backend); OSS is never probed from the CLI because each OSS request is
     billable. OSS entries are reported as skipped.`

func storageLs(e *env, args []string) int {
	fs := newFlagSet("storage ls")
	backend := fs.String("backend", "", "restrict to one backend: oss | vivat")
	expiredOnly := fs.Bool("expired", false, "list only entries past their expiry")
	source := fs.String("source", "", "substring match on the recorded source (path / asset id / ref name)")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage ls [--backend oss|vivat] [--expired] [--source <text>] [--json]")
		return ExitUsage
	}
	views, err := materialize.ReadIndexViews(time.Now())
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	out := make([]materialize.EntryView, 0, len(views))
	for _, v := range views {
		if b := strings.ToLower(strings.TrimSpace(*backend)); b != "" && v.Backend != b {
			continue
		}
		if *expiredOnly && !v.Expired {
			continue
		}
		if s := strings.ToLower(strings.TrimSpace(*source)); s != "" && !strings.Contains(strings.ToLower(v.Source), s) {
			continue
		}
		out = append(out, v)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-ls@1", map[string]any{"ok": true, "count": len(out), "entries": out})
		return ExitOK
	}
	if len(out) == 0 {
		fmt.Fprintln(e.out, "no materialized objects")
		return ExitOK
	}
	for _, v := range out {
		loc := v.Key
		if v.FileID != "" {
			loc = v.FileID
		}
		state := "ok"
		if v.Expired {
			state = "expired"
		}
		exp := "never"
		if v.ExpiresAt != nil {
			exp = v.ExpiresAt.Format(time.RFC3339)
		}
		src := v.Source
		if src == "" {
			src = "-"
		}
		fmt.Fprintf(e.out, "%-8s %-5s %-34s %8s  src=%s  expires=%s\n",
			state, v.Backend, loc, humanBytes(v.Size), src, exp)
	}
	return ExitOK
}

func storageWhere(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat storage where <path|sha256|asset:<id>> [--json]")
		return ExitUsage
	}
	target := strings.TrimSpace(rest[0])
	sha, err := materialize.ResolveTargetSHA(target)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	views, rerr := materialize.ReadIndexViews(time.Now())
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	out := make([]materialize.EntryView, 0)
	for _, v := range views {
		if v.SHA == sha {
			out = append(out, v)
		}
	}
	// Best-effort signed URL enrichment from the active backend uploader.
	var up *materialize.Uploader
	if cfg, cerr := config.Load(); cerr == nil {
		if u, uerr := materialize.New(cfg); uerr == nil {
			up = u
		}
	}
	_ = up
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-where@1", map[string]any{"ok": true, "target": target, "sha256": sha, "count": len(out), "entries": out})
		return ExitOK
	}
	fmt.Fprintf(e.out, "target %s\nsha256 %s\n", target, sha)
	if len(out) == 0 {
		fmt.Fprintln(e.out, "not materialized on any configured backend")
		return ExitOK
	}
	for _, v := range out {
		loc := v.Key
		if v.FileID != "" {
			loc = v.FileID
		}
		state := "ok"
		if v.Expired {
			state = "expired"
		}
		exp := "never"
		if v.ExpiresAt != nil {
			exp = v.ExpiresAt.Format(time.RFC3339)
		}
		fmt.Fprintf(e.out, "  %-8s backend=%s  %s  size=%s  expires=%s  source=%s\n",
			state, v.Backend, loc, humanBytes(v.Size), exp, v.Source)
	}
	return ExitOK
}

// storageUploaderFactories returns factories for the backends selected by
// --backend ("" / all = every configured backend, oss | vivat = that one).
// Management commands must construct one uploader right before using it: each
// uploader keeps the shared index in memory and saves the whole map, so two
// uploaders alive at once would let a stale copy overwrite the other's changes.
func storageUploaderFactories(cfg *config.Config, backend string) []func() (*materialize.Uploader, error) {
	backend = strings.ToLower(strings.TrimSpace(backend))
	newOSS := func() (*materialize.Uploader, error) { return materialize.NewOSS(cfg) }
	newVivat := func() (*materialize.Uploader, error) { return materialize.NewVivat(cfg) }
	switch backend {
	case "oss":
		return []func() (*materialize.Uploader, error){newOSS}
	case "vivat":
		return []func() (*materialize.Uploader, error){newVivat}
	default: // "" / all
		return []func() (*materialize.Uploader, error){newOSS, newVivat}
	}
}

func storageVerify(e *env, args []string) int {
	fs := newFlagSet("storage verify")
	backend := fs.String("backend", "all", "oss | vivat | all")
	prune := fs.Bool("prune", false, "drop index entries whose remote object no longer exists")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat storage verify [--backend oss|vivat|all] [--prune] [--json]")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	now := time.Now()
	results := make([]materialize.VerifyResult, 0, 2)
	for _, mk := range storageUploaderFactories(cfg, *backend) {
		up, uerr := mk()
		if uerr != nil {
			continue
		}
		// User-triggered verification only checks the vivat-maas metadata
		// database; it must never cascade into billable OSS probes (maas file
		// rows and OSS objects basically never drift). OSS entries are skipped.
		results = append(results, up.Verify(context.Background(), materialize.VerifyOptions{Prune: *prune, Now: now}))
	}
	if len(results) == 0 {
		fmt.Fprintln(e.err, "no object storage backend is configured (need storage.oss or storage.vivat / vivat-api credentials)")
		return ExitCapability
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-verify@1", map[string]any{"ok": true, "pruned": *prune, "results": results})
		return ExitOK
	}
	for _, res := range results {
		if res.Skipped {
			fmt.Fprintf(e.out, "verify %s: skipped — %s\n", res.Backend, res.Note)
			continue
		}
		fmt.Fprintf(e.out, "verify %s: checked=%d ok=%d missing=%d expired=%d errors=%d pruned=%d\n",
			res.Backend, res.Checked, res.OK, res.Missing, res.Expired, res.Errors, res.Pruned)
		for _, it := range res.Items {
			switch it.Status {
			case "ok":
			case "missing":
				src := it.Source
				if src == "" {
					src = "-"
				}
				fmt.Fprintf(e.out, "  missing  %s  src=%s\n", it.Key, src)
			case "expired":
				fmt.Fprintf(e.out, "  expired  %s  (still on remote — run `vivat storage gc --backend %s`)\n", it.Key, res.Backend)
			case "error":
				fmt.Fprintf(e.out, "  error    %s  %s\n", it.Key, it.Error)
			}
		}
	}
	return ExitOK
}

// storageRm is the explicit delete for materialized copies: it resolves the
// target content (local path / sha256 / asset id) and deletes its remote
// objects + local index entries on the selected backend(s). Since the cli
// namespace no longer expires by default, this (or `vivat storage gc` with an
// opted-in TTL) is how cache objects go away.
func storageRm(e *env, args []string) int {
	fs := newFlagSet("storage rm")
	backend := fs.String("backend", "", "restrict to one backend: oss | vivat (default all configured)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, perr := parseWithLeadingPositional(fs, args)
	if perr != nil {
		fmt.Fprintln(e.err, perr)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat storage rm <path|sha256|asset:<id>> [--backend oss|vivat] [--json]")
		return ExitUsage
	}
	target := strings.TrimSpace(rest[0])
	sha, err := materialize.ResolveTargetSHA(target)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	cfg, cerr := config.Load()
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	type removedItem struct {
		Backend string `json:"backend"`
		Key     string `json:"key"`
	}
	removed := make([]removedItem, 0)
	failed := make([]string, 0)
	configured := 0
	handledProfiles := map[string]bool{}
	for _, mk := range storageUploaderFactories(cfg, *backend) {
		up, uerr := mk()
		if uerr != nil {
			continue
		}
		configured++
		handledProfiles[up.Profile()] = true
		hits, herr := up.Where(target, time.Now())
		if herr != nil {
			continue
		}
		for _, hit := range hits {
			if hit.Backend != up.Mode() {
				continue
			}
			key := hit.Key
			if hit.FileID != "" {
				key = hit.FileID
			}
			if _, derr := up.Delete(key); derr != nil {
				failed = append(failed, up.Mode()+": "+key+": "+derr.Error())
				continue
			}
			removed = append(removed, removedItem{Backend: up.Mode(), Key: key})
		}
	}
	if configured == 0 {
		fmt.Fprintln(e.err, "no object storage backend is configured")
		return ExitCapability
	}
	otherProfiles := make([]string, 0)
	if views, verr := materialize.ReadIndexViews(time.Now()); verr == nil {
		seen := map[string]bool{}
		for _, v := range views {
			if v.SHA == sha && v.Profile != "" && !handledProfiles[v.Profile] && !seen[v.Profile] {
				seen[v.Profile] = true
				otherProfiles = append(otherProfiles, v.Profile)
			}
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-storage-rm@1", map[string]any{"ok": len(failed) == 0, "target": target, "sha256": sha, "removed": removed, "failed": failed, "otherProfiles": otherProfiles})
		if len(failed) > 0 {
			return ExitError
		}
		return ExitOK
	}
	if len(removed) == 0 && len(failed) == 0 && len(otherProfiles) == 0 {
		fmt.Fprintf(e.out, "%s is not materialized on any configured backend\n", target)
		return ExitOK
	}
	for _, it := range removed {
		fmt.Fprintf(e.out, "removed  %-5s %s\n", it.Backend, it.Key)
	}
	if len(otherProfiles) > 0 {
		fmt.Fprintf(e.out, "note: copies also exist under other storage profiles not configured now: %s\n", strings.Join(otherProfiles, ", "))
		fmt.Fprintln(e.out, "      (switch to that backend/bucket/account config to remove them; they were NOT deleted with the current credentials)")
	}
	for _, f := range failed {
		fmt.Fprintln(e.err, "failed:", f)
	}
	if len(failed) > 0 {
		return ExitError
	}
	return ExitOK
}
