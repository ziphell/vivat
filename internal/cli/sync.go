package cli

import (
	"context"
	"fmt"
	pathpkg "path"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/syncdrive"
)

const syncUsage = `vivat sync <command> [flags]

Commands:
  status [--json]           Compare the local library/projects/sessions with the cloud sync drive
  push [--dry-run] [--json] Upload missing local blobs and merge cloud manifests (assets/projects/sessions)
  pull [--dry-run] [--json] Download missing cloud files (never deletes local files)
  rm <project|asset|session> <id|name> [file <relative-path>] --yes   Move a cloud item (or one project file) to the 30-day trash (preview without --yes; local files stay)
  trash list|restore <id>|purge <id> --yes     Inspect/restore/purge cloud trash entries

The sync drive is a private cloud mirror of the local library: content-addressed
assets, project folders (manifest / timelines / shared resources) and session
JSONL files (merged by entry id). Blobs are deduplicated by sha256; manifests use
optimistic concurrency. It needs storage.vivat (or vivat-api provider)
credentials, the same as object storage: ` + "`vivat connect vivat-api`" + `.`

func cmdSync(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(e.out, syncUsage)
		return ExitOK
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		return syncStatus(e, args[1:])
	case "push":
		return syncPush(e, args[1:])
	case "pull":
		return syncPull(e, args[1:])
	case "rm", "delete":
		return syncRemove(e, args[1:])
	case "trash":
		return syncTrash(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprint(e.out, syncUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown sync command %q\n\n%s\n", args[0], syncUsage)
		return ExitUsage
	}
}

func syncSetup(e *env) (*assets.Store, *syncdrive.Client, int) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return nil, nil, ExitError
	}
	client, err := syncdrive.NewClient(cfg)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return nil, nil, ExitCapability
	}
	return assets.NewStore(config.Home()), client, ExitOK
}

func syncStatus(e *env, args []string) int {
	fs := newFlagSet("sync status")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat sync status [--json]")
		return ExitUsage
	}
	store, client, code := syncSetup(e)
	if code != ExitOK {
		return code
	}
	res, err := syncdrive.Status(context.Background(), store, client)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-sync-status@1", map[string]any{"ok": true, "status": res})
		return ExitOK
	}
	fmt.Fprintf(e.out, "local:  assets=%d bytes=%d · projects=%d · sessions=%d\n", res.LocalAssets, res.LocalBytes, res.LocalProjects, res.LocalSessions)
	if res.RemoteManifest {
		fmt.Fprintf(e.out, "cloud:  manifest assets=%d updated=%s · blobs=%d · projects=%d · sessions=%d\n", res.RemoteAssets, res.RemoteUpdatedAt, res.RemoteBlobs, res.RemoteProjects, res.RemoteSessions)
	} else {
		fmt.Fprintf(e.out, "cloud:  no manifest yet · blobs=%d · projects=%d · sessions=%d\n", res.RemoteBlobs, res.RemoteProjects, res.RemoteSessions)
	}
	if res.Storage != nil {
		next := ""
		if res.Storage.NextExpiresAt != nil && *res.Storage.NextExpiresAt != "" {
			next = " · next expiry " + *res.Storage.NextExpiresAt
		}
		fmt.Fprintf(e.out, "quota:  used=%s / total=%s (base=%s + purchased=%s)%s\n",
			humanBytes(res.Storage.UsedBytes), humanBytes(res.Storage.TotalBytes),
			humanBytes(res.Storage.BaseBytes), humanBytes(res.Storage.PurchasedBytes), next)
	}
	fmt.Fprintf(e.out, "pending: upload=%d (%s) · download=%d (%s)\n",
		res.MissingUpload, humanBytes(res.MissingUploadBytes), res.MissingDownload, humanBytes(res.MissingDownloadSize))
	if res.MissingUpload > 0 {
		fmt.Fprintln(e.out, "run `vivat sync push` to upload local assets")
	}
	if res.MissingDownload > 0 {
		fmt.Fprintln(e.out, "run `vivat sync pull` to download cloud assets")
	}
	return ExitOK
}

func syncPush(e *env, args []string) int {
	fs := newFlagSet("sync push")
	dryRun := fs.Bool("dry-run", false, "report what would be uploaded without changing anything")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat sync push [--dry-run] [--json]")
		return ExitUsage
	}
	store, client, code := syncSetup(e)
	if code != ExitOK {
		return code
	}
	res, err := syncdrive.Push(context.Background(), store, client, *dryRun)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	ok := len(res.Failed) == 0 && len(res.BundleFailed) == 0
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-sync-push@1", map[string]any{"ok": ok, "result": res})
		if !ok {
			return ExitError
		}
		return ExitOK
	}
	mode := "push"
	if res.DryRun {
		mode = "push (dry-run)"
	}
	fmt.Fprintf(e.out, "%s: assets uploaded=%d (%s) already-remote=%d manifest=%d\n",
		mode, res.Uploaded, humanBytes(res.UploadedBytes), res.AlreadyRemote, res.ManifestAssets)
	fmt.Fprintf(e.out, "      projects=%d files-uploaded=%d (%s) · sessions=%d blobs-uploaded=%d (%s)\n",
		res.Projects, res.ProjectFilesUploaded, humanBytes(res.ProjectBytesUploaded), res.Sessions, res.SessionBlobsUploaded, humanBytes(res.SessionBytesUploaded))
	for _, f := range res.Failed {
		fmt.Fprintln(e.err, "failed:", f)
	}
	for _, f := range res.BundleFailed {
		fmt.Fprintln(e.err, "failed:", f)
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

func syncPull(e *env, args []string) int {
	fs := newFlagSet("sync pull")
	dryRun := fs.Bool("dry-run", false, "report what would be downloaded without changing anything")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat sync pull [--dry-run] [--json]")
		return ExitUsage
	}
	store, client, code := syncSetup(e)
	if code != ExitOK {
		return code
	}
	res, err := syncdrive.Pull(context.Background(), store, client, *dryRun)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	ok := len(res.Failed) == 0 && len(res.MissingBlob) == 0 && len(res.BundleFailed) == 0
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-sync-pull@1", map[string]any{"ok": ok, "result": res})
		if !ok {
			return ExitError
		}
		return ExitOK
	}
	mode := "pull"
	if res.DryRun {
		mode = "pull (dry-run)"
	}
	if res.NoManifest {
		fmt.Fprintln(e.out, "assets manifest: none (push from a device with assets first)")
	} else {
		fmt.Fprintf(e.out, "%s: assets remote=%d downloaded=%d (%s) already-local=%d\n",
			mode, res.RemoteAssets, res.Downloaded, humanBytes(res.DownloadedBytes), res.SkippedExisting)
	}
	if res.Projects > 0 || res.ProjectFilesDownloaded > 0 || len(res.ProjectConflicts) > 0 {
		fmt.Fprintf(e.out, "      projects=%d files-downloaded=%d (%s)\n", res.Projects, res.ProjectFilesDownloaded, humanBytes(res.ProjectBytesDownloaded))
	}
	if res.Sessions > 0 || res.SessionBlobsDownloaded > 0 {
		fmt.Fprintf(e.out, "      sessions=%d blobs-downloaded=%d (%s)\n", res.Sessions, res.SessionBlobsDownloaded, humanBytes(res.SessionBytesDownloaded))
	}
	for _, c := range res.ProjectConflicts {
		fmt.Fprintln(e.err, "conflict kept local (+ cloud copy as .conflict-<sha>):", c)
	}
	for _, id := range res.MissingBlob {
		fmt.Fprintln(e.err, "missing cloud blob:", id)
	}
	for _, f := range res.Failed {
		fmt.Fprintln(e.err, "failed:", f)
	}
	for _, f := range res.BundleFailed {
		fmt.Fprintln(e.err, "failed:", f)
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

func syncRemove(e *env, args []string) int {
	fs := newFlagSet("sync rm")
	yes := fs.Bool("yes", false, "confirm moving the cloud item to trash")
	asJSON := fs.Bool("json", false, "JSON output")
	deviceID := fs.String("device", "", "device id recorded on the tombstone")
	reason := fs.String("reason", "", "reason recorded on the tombstone")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() < 2 {
		fmt.Fprintln(e.err, "usage: vivat sync rm <project|asset|session> <id|name> [file <relative-path>] --yes [--device id] [--reason text] [--json]")
		return ExitUsage
	}
	kind := strings.ToLower(strings.TrimSpace(fs.Arg(0)))
	target := strings.TrimSpace(fs.Arg(1))
	if kind != "project" && kind != "asset" && kind != "session" {
		fmt.Fprintln(e.err, "rm kind must be project, asset or session")
		return ExitUsage
	}
	filePart := ""
	if kind == "project" && fs.NArg() >= 4 && strings.EqualFold(strings.TrimSpace(fs.Arg(2)), "file") {
		raw := strings.TrimSpace(strings.Join(fs.Args()[3:], " "))
		raw = strings.ReplaceAll(raw, "\\", "/")
		for strings.HasPrefix(raw, "./") {
			raw = strings.TrimPrefix(raw, "./")
		}
		cleaned := pathpkg.Clean(raw)
		if raw == "" || cleaned == "." || cleaned == "" || strings.HasPrefix(cleaned, "..") || strings.HasPrefix(cleaned, "/") {
			fmt.Fprintln(e.err, "invalid project file path")
			return ExitUsage
		}
		filePart = cleaned
	} else if fs.NArg() != 2 {
		fmt.Fprintln(e.err, "usage: vivat sync rm <project|asset|session> <id|name> [file <relative-path>] --yes [--device id] [--reason text] [--json]")
		return ExitUsage
	}
	resolved := target
	if kind == "project" {
		if projects, _, perr := project.ListProjects(); perr == nil {
			for _, p := range projects {
				if strings.EqualFold(p.Name, target) || p.ID == target {
					resolved = p.ID
					break
				}
			}
		}
	}
	if kind == "asset" {
		resolved = strings.TrimPrefix(resolved, "asset:")
	}

	// Project file deletion: resolve the exact manifest path (case-insensitive
	// unique fallback) and show a preview before requiring --yes.
	if filePart != "" {
		_, client, code := syncSetup(e)
		if code != ExitOK {
			return code
		}
		ctx := context.Background()
		bundle, _, found, gerr := client.GetProject(ctx, resolved)
		if gerr != nil {
			fmt.Fprintln(e.err, gerr)
			return ExitError
		}
		if !found || bundle == nil {
			fmt.Fprintf(e.err, "project %q is not on the cloud\n", resolved)
			return ExitError
		}
		idx := -1
		for i := range bundle.Files {
			if bundle.Files[i].Path == filePart {
				idx = i
				break
			}
		}
		if idx < 0 {
			var candidates []int
			for i := range bundle.Files {
				if strings.EqualFold(bundle.Files[i].Path, filePart) {
					candidates = append(candidates, i)
				}
			}
			if len(candidates) == 1 {
				idx = candidates[0]
			} else if len(candidates) > 1 {
				fmt.Fprintf(e.err, "ambiguous path %q (matches: ", filePart)
				for j, ci := range candidates {
					if j > 0 {
						fmt.Fprint(e.err, ", ")
					}
					fmt.Fprint(e.err, bundle.Files[ci].Path)
				}
				fmt.Fprintln(e.err, "); use the exact path")
				return ExitError
			}
		}
		if idx < 0 {
			fmt.Fprintf(e.err, "file %q is not in cloud project %q (run `vivat sync status` / `vivat sync pull` first)\n", filePart, bundle.Name)
			return ExitError
		}
		exactPath := bundle.Files[idx].Path
		size := bundle.Files[idx].Size
		if !*yes {
			fmt.Fprintf(e.out, "would move cloud project file %q (%s) of project %q to trash (kept 30 days, restorable; local files are NOT changed).\nAdd --yes to confirm.\n", exactPath, humanBytes(size), bundle.Name)
			return ExitUsage
		}
		trashID, purgeAfter, conflict, rerr := client.RemoveProjectFile(ctx, resolved, exactPath, *deviceID, *reason)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return ExitError
		}
		if conflict {
			fmt.Fprintln(e.err, "cloud project changed since it was read; re-run the command to review and confirm again")
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-sync-rm@1", map[string]any{"ok": true, "kind": "project_file", "id": resolved, "path": exactPath, "trashId": trashID, "purgeAfter": purgeAfter})
			return ExitOK
		}
		fmt.Fprintf(e.out, "moved cloud project file %s (project %s) to trash (restore with `vivat sync trash restore %s`; purge after %s)\n", exactPath, bundle.Name, trashID, purgeAfter)
		fmt.Fprintln(e.out, "local files were not changed")
		return ExitOK
	}

	if !*yes {
		fmt.Fprintf(e.out, "would move cloud %s %q to trash (kept 30 days, restorable; local files are NOT changed).\nAdd --yes to confirm.\n", kind, resolved)
		return ExitUsage
	}
	store, client, code := syncSetup(e)
	if code != ExitOK {
		return code
	}
	_ = store
	var trashID, purgeAfter string
	var conflict bool
	var err error
	ctx := context.Background()
	switch kind {
	case "project":
		trashID, purgeAfter, conflict, err = client.RemoveProject(ctx, resolved, *deviceID, *reason)
	case "asset":
		trashID, purgeAfter, conflict, err = client.RemoveAsset(ctx, resolved, *deviceID, *reason)
	case "session":
		trashID, purgeAfter, conflict, err = client.RemoveSession(ctx, resolved, *deviceID, *reason)
	}
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if conflict {
		fmt.Fprintln(e.err, "cloud item changed since it was read; re-run the command to review and confirm again")
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-sync-rm@1", map[string]any{"ok": true, "kind": kind, "id": resolved, "trashId": trashID, "purgeAfter": purgeAfter})
		return ExitOK
	}
	fmt.Fprintf(e.out, "moved cloud %s %s to trash (restore with `vivat sync trash restore %s`; purge after %s)\n", kind, resolved, trashID, purgeAfter)
	fmt.Fprintln(e.out, "local files were not changed")
	return ExitOK
}

func syncTrash(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat sync trash list [--json] | restore <trashId> [--json] | purge <trashId> --yes [--json]")
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		fs := newFlagSet("sync trash list")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if fs.NArg() != 0 {
			fmt.Fprintln(e.err, "usage: vivat sync trash list [--json]")
			return ExitUsage
		}
		_, client, code := syncSetup(e)
		if code != ExitOK {
			return code
		}
		items, err := client.ListTrash(context.Background())
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-sync-trash@1", map[string]any{"ok": true, "items": items})
			return ExitOK
		}
		if len(items) == 0 {
			fmt.Fprintln(e.out, "trash is empty")
			return ExitOK
		}
		for _, it := range items {
			fmt.Fprintf(e.out, "%s  %-7s %-32s deleted=%s purge=%s\n", it.ID, it.Kind, it.ObjectID, it.DeletedAt, it.PurgeAfter)
		}
		return ExitOK
	case "restore":
		fs := newFlagSet("sync trash restore")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(e.err, "usage: vivat sync trash restore <trashId> [--json]")
			return ExitUsage
		}
		_, client, code := syncSetup(e)
		if code != ExitOK {
			return code
		}
		id := strings.TrimSpace(fs.Arg(0))
		if err := client.RestoreTrash(context.Background(), id); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-sync-trash-restore@1", map[string]any{"ok": true, "trashId": id})
			return ExitOK
		}
		fmt.Fprintf(e.out, "restored %s (run `vivat sync pull` on devices to fetch it again)\n", id)
		return ExitOK
	case "purge":
		fs := newFlagSet("sync trash purge")
		yes := fs.Bool("yes", false, "confirm permanent purge")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		if fs.NArg() != 1 {
			fmt.Fprintln(e.err, "usage: vivat sync trash purge <trashId> --yes [--json]")
			return ExitUsage
		}
		id := strings.TrimSpace(fs.Arg(0))
		if !*yes {
			fmt.Fprintf(e.out, "would permanently purge trash item %s (unreferenced cloud blobs are deleted).\nAdd --yes to confirm.\n", id)
			return ExitUsage
		}
		_, client, code := syncSetup(e)
		if code != ExitOK {
			return code
		}
		if err := client.PurgeTrash(context.Background(), id); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-sync-trash-purge@1", map[string]any{"ok": true, "trashId": id})
			return ExitOK
		}
		fmt.Fprintf(e.out, "purged %s\n", id)
		return ExitOK
	default:
		fmt.Fprintln(e.err, "unknown trash command (list|restore|purge)")
		return ExitUsage
	}
}

var _ = time.Now
