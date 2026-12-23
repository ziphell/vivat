package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/draft"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/pathx"
)

const draftUsage = `usage: vivat draft init [dir] [--name <name>] [--force] [--json]
       vivat draft show [dir] [--json]
       vivat draft add [dir] <asset:<id>|asset_…|job_…|timeline-dir|file> [--role ref] [--note <text>] [--select] [--json]
       vivat draft pick [dir] <item-id|asset-id|job-id> [--clear] [--json]
       vivat draft rm [dir] <item-id|asset-id|job-id> [--json]`

// cmdDraft manages a draft.json manifest inside a working directory. The draft
// is a plain file beside the work — no registry, no global name: the directory
// is the context and items only reference assets / jobs / timelines.
func cmdDraft(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, draftUsage)
		return ExitUsage
	}
	switch args[0] {
	case "init":
		return draftInit(e, args[1:])
	case "show", "ls", "list", "state":
		return draftShow(e, args[1:])
	case "add":
		return draftAdd(e, args[1:])
	case "pick", "select":
		return draftPick(e, args[1:])
	case "rm", "remove":
		return draftRemove(e, args[1:])
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, draftUsage)
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown draft subcommand %q\n%s\n", args[0], draftUsage)
		return ExitUsage
	}
}

func draftFail(e *env, code int, format, msg string, asJSON bool) int {
	if asJSON {
		_ = writeJSON(e.out, format, map[string]any{"ok": false, "error": msg})
	} else {
		fmt.Fprintln(e.err, msg)
	}
	return code
}

func draftInit(e *env, args []string) int {
	fs := newFlagSet("draft init")
	name := fs.String("name", "", "draft name (default: directory name)")
	force := fs.Bool("force", false, "overwrite an existing draft.json")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 1)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	dir := "."
	if len(rest) == 1 {
		dir = rest[0]
	}
	d, path, ierr := draft.Init(dir, *name, *force)
	if ierr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", ierr.Error(), *asJSON)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-draft@1", map[string]any{"ok": true, "path": path, "draft": d})
		return ExitOK
	}
	fmt.Fprintf(e.out, "draft %q at %s\n", d.Name, path)
	return ExitOK
}

func draftResolveItem(e *env, dir string, item draft.Item) map[string]any {
	out := map[string]any{
		"id": item.ID, "kind": item.Kind, "role": item.Role, "note": item.Note, "addedAt": item.AddedAt,
	}
	switch item.Kind {
	case "asset":
		out["asset"] = item.Asset
		asset, err := assets.NewStore(config.Home()).Get(item.Asset)
		if err != nil {
			out["missing"] = true
		} else {
			out["mediaType"] = asset.MediaType
			out["mime"] = asset.Mime
			out["size"] = asset.Size
		}
	case "job":
		out["job"] = item.Job
		job, err := jobs.NewStore(config.Home()).Load(item.Job)
		if err != nil {
			out["missing"] = true
		} else {
			out["jobStatus"] = job.Status
			out["jobAssets"] = job.Assets
		}
	case "timeline":
		out["path"] = item.Path
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(item.Path))); err != nil {
			out["missing"] = true
		}
	}
	return out
}

func draftShow(e *env, args []string) int {
	fs := newFlagSet("draft show")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 1)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	dir := "."
	if len(rest) == 1 {
		dir = rest[0]
	}
	d, path, lerr := draft.Load(dir)
	if lerr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", lerr.Error(), *asJSON)
	}
	absDir, _ := pathx.Abs(dir)
	items := make([]map[string]any, 0, len(d.Items))
	for _, item := range d.Items {
		items = append(items, draftResolveItem(e, absDir, item))
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-draft@1", map[string]any{
			"ok": true, "path": path, "format": d.Format, "name": d.Name,
			"createdAt": d.CreatedAt, "updatedAt": d.UpdatedAt, "selected": d.Selected,
			"count": len(items), "items": items,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "draft %q (%s) — %d item(s), selected=%s\n", d.Name, path, len(items), defaultDash(d.Selected))
	for _, item := range items {
		mark := " "
		if item["id"] == d.Selected {
			mark = ">"
		}
		target := ""
		switch item["kind"] {
		case "asset":
			target = fmt.Sprintf("%v  %v %v %v bytes", item["asset"], item["mediaType"], item["mime"], item["size"])
		case "job":
			target = fmt.Sprintf("%v  %v  assets=%v", item["job"], item["jobStatus"], item["jobAssets"])
		case "timeline":
			target = fmt.Sprint(item["path"])
		}
		if item["missing"] == true {
			target += "  [missing]"
		}
		line := fmt.Sprintf("%s %-4s %-8s %-6s %s", mark, item["id"], item["kind"], item["role"], target)
		if note, _ := item["note"].(string); note != "" {
			line += "  — " + note
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func defaultDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func draftAdd(e *env, args []string) int {
	fs := newFlagSet("draft add")
	role := fs.String("role", "ref", "role for this item (input|ref|take|final|note …)")
	note := fs.String("note", "", "note for this item")
	selectFlag := fs.Bool("select", false, "make the new item the selected one")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 2)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	dir := "."
	target := ""
	switch len(rest) {
	case 1:
		target = rest[0]
	case 2:
		dir, target = rest[0], rest[1]
	default:
		fmt.Fprintln(e.err, draftUsage)
		return ExitUsage
	}
	absDir, aerr := pathx.Abs(dir)
	if aerr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", aerr.Error(), *asJSON)
	}
	d, path, lerr := draft.Load(absDir)
	if lerr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", lerr.Error(), *asJSON)
	}
	target = strings.TrimSpace(target)
	assetStore := assets.NewStore(config.Home())
	item := draft.Item{Role: strings.TrimSpace(*role), Note: strings.TrimSpace(*note)}
	var imported *assets.Asset
	// 1) asset reference
	if strings.HasPrefix(target, "asset:") || strings.HasPrefix(target, "asset_") {
		id := strings.TrimPrefix(target, "asset:")
		if _, gerr := assetStore.Get(id); gerr != nil {
			return draftFail(e, ExitError, "vivat.cli-draft@1", fmt.Sprintf("no asset %s in the local library", id), *asJSON)
		}
		item.Kind, item.Asset = "asset", id
	} else if strings.HasPrefix(target, "job_") {
		if _, jerr := jobs.NewStore(config.Home()).Load(target); jerr != nil {
			return draftFail(e, ExitError, "vivat.cli-draft@1", fmt.Sprintf("no job %s", target), *asJSON)
		}
		item.Kind, item.Job = "job", target
	} else if st, serr := os.Stat(target); serr == nil {
		if st.IsDir() {
			if _, terr := os.Stat(filepath.Join(target, "index.tlml.html")); terr != nil {
				return draftFail(e, ExitError, "vivat.cli-draft@1", fmt.Sprintf("%s is a directory but not a timeline (no index.tlml.html)", target), *asJSON)
			}
			absTarget, _ := pathx.Abs(target)
			rel, rerr := filepath.Rel(absDir, absTarget)
			if rerr != nil {
				rel = absTarget
			}
			item.Kind, item.Path = "timeline", filepath.ToSlash(rel)
		} else {
			// A plain file: import it into the asset library (explicit promotion),
			// then reference the immutable asset — the draft keeps no media copy.
			f, oerr := os.Open(target)
			if oerr != nil {
				return draftFail(e, ExitError, "vivat.cli-draft@1", oerr.Error(), *asJSON)
			}
			head := make([]byte, 512)
			n, _ := io.ReadFull(f, head)
			head = head[:n]
			mimeType := assets.GuessMime("", head, target)
			asset, perr := assetStore.PutReader(io.MultiReader(bytes.NewReader(head), f), mimeType, assets.Source{Kind: "file", Name: filepath.Base(target)})
			_ = f.Close()
			if perr != nil {
				return draftFail(e, ExitError, "vivat.cli-draft@1", perr.Error(), *asJSON)
			}
			imported = &asset
			item.Kind, item.Asset = "asset", asset.ID
		}
	} else if _, gerr := assetStore.Get(target); gerr == nil && strings.HasPrefix(target, "asset_") {
		item.Kind, item.Asset = "asset", target
	} else {
		return draftFail(e, ExitError, "vivat.cli-draft@1", fmt.Sprintf("%q is not an asset id, a job id, or an existing file/directory", target), *asJSON)
	}
	added := d.AddItem(item)
	if *selectFlag {
		d.Selected = added.ID
	}
	if serr := draft.Save(absDir, d); serr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", serr.Error(), *asJSON)
	}
	if *asJSON {
		payload := map[string]any{"ok": true, "path": path, "entry": added, "selected": d.Selected}
		if imported != nil {
			payload["imported"] = imported
		}
		_ = writeJSON(e.out, "vivat.cli-draft@1", payload)
		return ExitOK
	}
	switch added.Kind {
	case "asset":
		fmt.Fprintf(e.out, "added %s  asset %s  role=%s\n", added.ID, added.Asset, added.Role)
	case "job":
		fmt.Fprintf(e.out, "added %s  job %s  role=%s\n", added.ID, added.Job, added.Role)
	case "timeline":
		fmt.Fprintf(e.out, "added %s  timeline %s  role=%s\n", added.ID, added.Path, added.Role)
	}
	if imported != nil {
		fmt.Fprintf(e.out, "  imported %s into the asset library\n", imported.ID)
	}
	if d.Selected == added.ID {
		fmt.Fprintf(e.out, "  selected %s\n", added.ID)
	}
	return ExitOK
}

func draftPick(e *env, args []string) int {
	fs := newFlagSet("draft pick")
	clear := fs.Bool("clear", false, "clear the selection")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 2)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	var dir, ref string
	switch len(rest) {
	case 1:
		dir, ref = ".", rest[0]
	case 2:
		dir, ref = rest[0], rest[1]
	case 0:
		if !*clear {
			fmt.Fprintln(e.err, draftUsage)
			return ExitUsage
		}
		dir = "."
	default:
		fmt.Fprintln(e.err, draftUsage)
		return ExitUsage
	}
	d, path, lerr := draft.Load(dir)
	if lerr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", lerr.Error(), *asJSON)
	}
	if *clear {
		d.Selected = ""
	} else {
		idx, ferr := d.Find(ref)
		if ferr != nil {
			return draftFail(e, ExitError, "vivat.cli-draft@1", ferr.Error(), *asJSON)
		}
		d.Selected = d.Items[idx].ID
	}
	if serr := draft.Save(dir, d); serr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", serr.Error(), *asJSON)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-draft@1", map[string]any{"ok": true, "path": path, "selected": d.Selected})
		return ExitOK
	}
	if d.Selected == "" {
		fmt.Fprintln(e.out, "selection cleared")
	} else {
		fmt.Fprintf(e.out, "selected %s\n", d.Selected)
	}
	return ExitOK
}

func draftRemove(e *env, args []string) int {
	fs := newFlagSet("draft rm")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseLeadingOptionalPositionals(fs, args, 2)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	var dir, ref string
	switch len(rest) {
	case 1:
		dir, ref = ".", rest[0]
	case 2:
		dir, ref = rest[0], rest[1]
	default:
		fmt.Fprintln(e.err, draftUsage)
		return ExitUsage
	}
	d, path, lerr := draft.Load(dir)
	if lerr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", lerr.Error(), *asJSON)
	}
	idx, ferr := d.Find(ref)
	if ferr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", ferr.Error(), *asJSON)
	}
	removed := d.Remove(idx)
	if serr := draft.Save(dir, d); serr != nil {
		return draftFail(e, ExitError, "vivat.cli-draft@1", serr.Error(), *asJSON)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-draft@1", map[string]any{"ok": true, "path": path, "removed": removed, "selected": d.Selected})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed %s (the %s stays where it lives; nothing was deleted)\n", removed.ID, removed.Kind)
	return ExitOK
}
