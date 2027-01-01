package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/project"
	"github.com/vivat-ai/vivat/internal/story"
)

const projectUsage = `usage: vivat project create <name> [--width 1920 --height 1080 --fps 30] [--json]
       vivat project list [--json]
       vivat project show <name> [--json]
       vivat project rename <name> --name <new-name> [--json]
       vivat project timeline list <name> [--json]
       vivat project timeline create <name> [--name N] [--width W --height H --fps F] [--json]
       vivat project timeline duplicate <name> <from> [--name N] [--json]
       vivat project timeline rename <name> <id|name> --name N [--json]
       vivat project timeline remove <name> <id|name> [--json]
       vivat project timeline move <name> <id|name> --to <index> [--json]
       vivat project timeline reproject <name> <id|name> [--story S] [--refs auto|off] [--shot-seconds S] [--width W] [--height H] [--fps F] [--force] [--json]
       vivat project story list <name> [--json]
       vivat project story create <name> [--name N] [--form script|novel|storyboard] [--expression <text>] [--json]
       vivat project story rename <name> <id|name> --name N [--json]
       vivat project story remove <name> <id|name> [--json]
       vivat project media list <name> [--json]
       vivat project media add <name> <file...> [--json]
       vivat project media rm <name> <asset:<id>|id> [--json]
       vivat project media replace <name> <from> <to> [--json]
       vivat project export <name> <timeline...> [--all] [--container mp4|webm|mp3|gif|webp] [--preset project|vertical|vertical-lite|square|landscape|sticker|sticker-small] [--loudness LUFS] [--transparent] [--out PATH] [--background] [--json]

Projects live in $VIVAT_HOME/projects and are addressed only by their name or id:
--project <name>, project timeline ... <name>, project export <name> ..., MCP project: "<name>",
and the WebUI project list. "vivat project list" lists all projects.
Timelines are ordered; the first timeline in the project is its default. Every timeline can be
renamed (name) and reordered; only the last remaining timeline cannot be removed.
"project rename <name> --name <new-name>" renames a project; its id stays the same and names are
unique case-insensitively across the project store.
"project timeline move <name> <id|name> --to 0" makes that timeline the default.
Timeline ids are generated automatically as opaque short strings and never change; names are
editable and need not be unique. Create/duplicate only take a name (--name is optional: the
next unused "时间线 NN" is used). Other timeline commands take an id or a unique name.
--all exports every timeline; with several timelines or presets --out is a directory and files
are named <id>[-<preset>].<ext>.`

// parseProjectFlags parses flags anywhere among positionals (supports
// --key value, --key=value and boolean --flag).
func parseProjectFlags(args []string, valueFlags map[string]bool, boolFlags map[string]bool) (pos []string, vals map[string]string, bools map[string]bool, err error) {
	vals = map[string]string{}
	bools = map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}
		name := strings.TrimPrefix(arg, "--")
		if name == "h" || name == "help" {
			bools["help"] = true
			continue
		}
		var inline string
		hasInline := false
		if k, v, ok := strings.Cut(name, "="); ok {
			name, inline, hasInline = k, v, true
		}
		if boolFlags[name] {
			if hasInline {
				b, perr := strconv.ParseBool(inline)
				if perr != nil {
					return nil, nil, nil, fmt.Errorf("flag --%s expects true/false", name)
				}
				bools[name] = b
			} else {
				bools[name] = true
			}
			continue
		}
		if valueFlags[name] {
			if !hasInline {
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
					return nil, nil, nil, fmt.Errorf("flag --%s needs a value", name)
				}
				i++
				inline = args[i]
			}
			vals[name] = inline
			continue
		}
		return nil, nil, nil, fmt.Errorf("unknown flag %q", arg)
	}
	return pos, vals, bools, nil
}

func storedProjectRoot(ref string) (string, error) {
	p, err := project.ResolveStoredProject(ref)
	if err != nil {
		return "", err
	}
	return p.Root, nil
}

func projectRootFromPos(pos []string) (string, error) {
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return "", errors.New("project name is required (run `vivat project list`)")
	}
	return storedProjectRoot(pos[0])
}

func projectExitFor(err error) int {
	if errors.Is(err, project.ErrInvalid) {
		return ExitUsage
	}
	return ExitError
}

func projectPayload(info project.ProjectInfo) map[string]any {
	return map[string]any{
		"ok":              true,
		"id":              info.ID,
		"root":            info.Root,
		"manifestPath":    info.ManifestPath,
		"name":            info.Name,
		"defaultTimeline": info.DefaultTimeline,
		"stories":         info.Stories,
		"timelines":       info.Timelines,
		"warnings":        info.Warnings,
	}
}

func timelineInfoPayload(info project.TimelineInfo) map[string]any {
	return map[string]any{
		"ok":            true,
		"id":            info.ID,
		"name":          info.Name,
		"path":          info.Path,
		"dir":           info.Dir,
		"revision":      info.Revision,
		"duration":      info.Duration,
		"fps":           info.FPS,
		"width":         info.Width,
		"height":        info.Height,
		"modifiedAt":    info.ModifiedAt,
		"storyId":       info.StoryID,
		"storyRevision": info.StoryRevision,
		"warnings":      info.Warnings,
	}
}

func cmdProject(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, projectUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	case "create":
		return projectCreate(e, args[1:])
	case "list", "ls":
		return projectList(e, args[1:])
	case "show", "state":
		return projectShow(e, args[1:])
	case "rename":
		return projectRename(e, args[1:])
	case "timeline":
		return projectTimeline(e, args[1:])
	case "story", "stories":
		return projectStory(e, args[1:])
	case "media":
		return projectMedia(e, args[1:])
	case "export":
		return projectExport(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown project subcommand %q\n%s\n", args[0], projectUsage)
		return ExitUsage
	}
}

func projectCreate(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"width": true, "height": true, "fps": true},
		map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(e.err, "usage: vivat project create <name> [--width 1920 --height 1080 --fps 30] [--json]")
		return ExitUsage
	}
	opts, oerr := timelineDimensions(vals)
	if oerr != nil {
		fmt.Fprintln(e.err, oerr)
		return ExitUsage
	}
	p, err := project.CreateNamed(pos[0], opts)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	info := p.Info()
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project@1", projectPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "created vivat project %q (id %s) at %s (default timeline %s)\n", info.Name, info.ID, info.Root, info.DefaultTimeline)
	return ExitOK
}

func projectRename(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"name": true},
		map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		fmt.Fprintln(e.err, "usage: vivat project rename <name> --name <new-name> [--json]")
		return ExitUsage
	}
	newName := strings.TrimSpace(vals["name"])
	if newName == "" {
		fmt.Fprintln(e.err, "--name is required (the new project name)")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	info, err := project.RenameProject(root, newName)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project@1", projectPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "renamed project %q -> %q (id %s)\n", pos[0], info.Name, info.ID)
	return ExitOK
}

func projectList(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) > 1 {
		fmt.Fprintln(e.err, "usage: vivat project list [name] [--json]")
		return ExitUsage
	}
	if len(pos) == 1 {
		return projectShow(e, args)
	}
	projects, warnings, lerr := project.ListProjects()
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-projects@1", map[string]any{
			"ok": true, "storeDir": project.StoreDir(), "count": len(projects),
			"projects": projects, "warnings": warnings,
		})
		return ExitOK
	}
	if len(projects) == 0 {
		fmt.Fprintf(e.out, "no projects in %s — create one with `vivat project create <name>`\n", project.StoreDir())
	} else {
		fmt.Fprintf(e.out, "projects in %s:\n", project.StoreDir())
		for _, info := range projects {
			fmt.Fprintf(e.out, "  %-14s %-24s timelines=%d default=%s  root=%s\n", info.ID, info.Name, len(info.Timelines), info.DefaultTimeline, info.Root)
		}
	}
	for _, w := range warnings {
		fmt.Fprintf(e.err, "warning: %s\n", w)
	}
	return ExitOK
}

func projectShow(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 {
		fmt.Fprintln(e.err, "usage: vivat project show <name> [--json]")
		return ExitUsage
	}
	root, err := projectRootFromPos(pos)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	info, err := project.List(root)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project@1", projectPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "project %q (id %s)  root=%s  default=%s\n", info.Name, info.ID, info.Root, info.DefaultTimeline)
	for _, st := range info.Stories {
		fmt.Fprintf(e.out, "  story %-10s %-24s %s\n", st.ID, st.Name, st.Path)
		for _, w := range st.Warnings {
			fmt.Fprintf(e.out, "    warning: %s\n", w)
		}
	}
	for _, tl := range info.Timelines {
		fmt.Fprintf(e.out, "  %-12s %-24s rev %-4d %6.2fs  %s\n", tl.ID, tl.Name, tl.Revision, tl.Duration, tl.Path)
		for _, w := range tl.Warnings {
			fmt.Fprintf(e.out, "    warning: %s\n", w)
		}
	}
	for _, w := range info.Warnings {
		fmt.Fprintf(e.out, "warning: %s\n", w)
	}
	return ExitOK
}

func projectTimeline(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, projectUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	case "list", "ls":
		return projectTimelineList(e, args[1:])
	case "create", "new", "add":
		return projectTimelineCreate(e, args[1:])
	case "duplicate", "dup", "copy":
		return projectTimelineDuplicate(e, args[1:])
	case "rename":
		return projectTimelineRename(e, args[1:])
	case "remove", "rm", "delete":
		return projectTimelineRemove(e, args[1:])
	case "move", "reorder":
		return projectTimelineMove(e, args[1:])
	case "reproject", "reproject-story", "resync":
		return projectTimelineReproject(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown project timeline subcommand %q\n%s\n", args[0], projectUsage)
		return ExitUsage
	}
}

func projectTimelineList(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 {
		fmt.Fprintln(e.err, "usage: vivat project timeline list <name> [--json]")
		return ExitUsage
	}
	root, err := projectRootFromPos(pos)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	info, err := project.List(root)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-timelines@1", map[string]any{
			"ok": true, "root": info.Root, "name": info.Name,
			"defaultTimeline": info.DefaultTimeline, "timelines": info.Timelines,
		})
		return ExitOK
	}
	for _, tl := range info.Timelines {
		mark := " "
		if tl.ID == info.DefaultTimeline {
			mark = "*"
		}
		fmt.Fprintf(e.out, "%s %-12s %-24s rev %-4d %6.2fs  %s\n", mark, tl.ID, tl.Name, tl.Revision, tl.Duration, tl.Path)
	}
	return ExitOK
}

func timelineDimensions(vals map[string]string) (project.CreateOptions, error) {
	opts := project.CreateOptions{Width: 1920, Height: 1080, FPS: 30}
	if v := strings.TrimSpace(vals["width"]); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return opts, fmt.Errorf("--width must be an integer")
		}
		opts.Width = n
	}
	if v := strings.TrimSpace(vals["height"]); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return opts, fmt.Errorf("--height must be an integer")
		}
		opts.Height = n
	}
	if v := strings.TrimSpace(vals["fps"]); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return opts, fmt.Errorf("--fps must be a number")
		}
		opts.FPS = f
	}
	return opts, nil
}

func projectTimelineCreate(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"name": true, "width": true, "height": true, "fps": true, "story": true},
		map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 {
		fmt.Fprintln(e.err, "usage: vivat project timeline create <name> [--name N] [--width W --height H --fps F] [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	opts, err := timelineDimensions(vals)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if storyRef := strings.TrimSpace(vals["story"]); storyRef != "" {
		p, perr := project.ResolveStoredProject(pos[0])
		if perr != nil {
			fmt.Fprintln(e.err, perr)
			return projectExitFor(perr)
		}
		ref, rerr := p.Story(storyRef)
		if rerr != nil {
			fmt.Fprintln(e.err, rerr)
			return projectExitFor(rerr)
		}
		doc, lerr := story.LoadFile(ref.SourcePath)
		if lerr != nil {
			fmt.Fprintln(e.err, lerr)
			return ExitError
		}
		opts.StoryID = ref.Entry.ID
		opts.StoryRevision = doc.Revision
	}
	info, err := project.CreateTimeline(root, vals["name"], opts)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-timeline@1", timelineInfoPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "created timeline %s (%q) at %s (rev %d)\n", info.ID, info.Name, info.Path, info.Revision)
	return ExitOK
}

func projectTimelineDuplicate(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args, map[string]bool{"name": true}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 {
		fmt.Fprintln(e.err, "usage: vivat project timeline duplicate <name> <from> [--name N] [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	from := pos[1]
	info, err := project.DuplicateTimeline(root, from, vals["name"])
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-timeline@1", timelineInfoPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "duplicated timeline %s -> %s (%q) at %s (rev %d)\n", from, info.ID, info.Name, info.Path, info.Revision)
	return ExitOK
}

func projectTimelineRename(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args, map[string]bool{"name": true}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 {
		fmt.Fprintln(e.err, "usage: vivat project timeline rename <name> <id|name> --name N [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	id := pos[1]
	timelineName, ok := vals["name"]
	if !ok || strings.TrimSpace(timelineName) == "" {
		fmt.Fprintln(e.err, "--name is required")
		return ExitUsage
	}
	info, err := project.RenameTimeline(root, id, timelineName)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-timeline@1", timelineInfoPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "renamed timeline %s -> %q\n", info.ID, info.Name)
	return ExitOK
}

func projectTimelineRemove(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 {
		fmt.Fprintln(e.err, "usage: vivat project timeline remove <name> <id|name> [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	id := pos[1]
	info, err := project.RemoveTimeline(root, id)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project@1", projectPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed timeline %s; default timeline is %s\n", id, info.DefaultTimeline)
	return ExitOK
}

func projectTimelineMove(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"to": true},
		map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 || strings.TrimSpace(vals["to"]) == "" {
		fmt.Fprintln(e.err, "usage: vivat project timeline move <name> <id|name> --to <index> [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	to, terr := strconv.Atoi(strings.TrimSpace(vals["to"]))
	if terr != nil {
		fmt.Fprintln(e.err, "--to must be a 0-based position")
		return ExitUsage
	}
	info, err := project.MoveTimeline(root, pos[1], to)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project@1", projectPayload(info))
		return ExitOK
	}
	fmt.Fprintf(e.out, "moved timeline %s to position %d; default timeline is %s\n", pos[1], to, info.DefaultTimeline)
	return ExitOK
}

// extractProjectTimelineFlags removes --project/--timeline from a timeline
// subcommand args list and resolves them to a canonical timeline source path.
func extractProjectTimelineFlags(args []string) (rest []string, resolvedPath string, err error) {
	var projectRoot, timelineID string
	seenProject, seenTimeline := false, false
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if arg == "--project" || strings.HasPrefix(arg, "--project=") {
			if seenProject {
				return nil, "", errors.New("--project given more than once")
			}
			seenProject = true
			if arg == "--project" {
				if i+1 >= len(args) {
					return nil, "", errors.New("--project needs a project name or id")
				}
				i++
				projectRoot = args[i]
			} else {
				projectRoot = strings.TrimPrefix(arg, "--project=")
			}
			continue
		}
		if arg == "--timeline" || strings.HasPrefix(arg, "--timeline=") {
			if seenTimeline {
				return nil, "", errors.New("--timeline given more than once")
			}
			seenTimeline = true
			if arg == "--timeline" {
				if i+1 >= len(args) {
					return nil, "", errors.New("--timeline needs an id or name")
				}
				i++
				timelineID = args[i]
			} else {
				timelineID = strings.TrimPrefix(arg, "--timeline=")
			}
			continue
		}
		rest = append(rest, arg)
	}
	if !seenProject && !seenTimeline {
		return rest, "", nil
	}
	if !seenProject || !seenTimeline || strings.TrimSpace(projectRoot) == "" || strings.TrimSpace(timelineID) == "" {
		return nil, "", errors.New("--project and --timeline must be given together (project name/id + timeline id/name)")
	}
	p, perr := project.ResolveStoredProject(projectRoot)
	if perr != nil {
		return nil, "", perr
	}
	ref, err := p.TimelineByName(timelineID)
	if err != nil {
		return nil, "", err
	}
	return rest, ref.SourcePath, nil
}

// injectTimelinePath inserts the resolved source path where a timeline
// subcommand expects its <dir|index.tlml.html> positional.
func injectTimelinePath(cmd string, args []string, path string) []string {
	switch cmd {
	case "srt", "subtitle":
		if len(args) > 0 {
			out := []string{args[0], path}
			return append(out, args[1:]...)
		}
		return append([]string{path}, args...)
	case "create", "new", "init", "vocabulary", "vocab", "probe", "templates", "template":
		// No timeline target positional accepted/needed here.
		return append([]string{path}, args...)
	default:
		out := make([]string, 0, len(args)+1)
		out = append(out, path)
		out = append(out, args...)
		return out
	}
}

func projectMedia(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat project media list|add|rm|replace <name> ... [--json]")
		return ExitUsage
	}
	sub := args[0]
	rest := args[1:]
	asJSON := false
	filtered := rest[:0]
	for _, a := range rest {
		if a == "--json" {
			asJSON = true
			continue
		}
		filtered = append(filtered, a)
	}
	rest = filtered
	fail := func(code int, err error) int {
		fmt.Fprintln(e.err, err)
		return code
	}
	if len(rest) == 0 {
		fmt.Fprintln(e.err, "project name is required")
		return ExitUsage
	}
	p, err := project.ResolveStoredProject(rest[0])
	if err != nil {
		return fail(projectExitFor(err), err)
	}
	switch sub {
	case "list", "ls":
		items, lerr := p.ListMedia()
		if lerr != nil {
			return fail(ExitError, lerr)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-media@1", map[string]any{"ok": true, "project": p.ID(), "count": len(items), "media": items})
			return ExitOK
		}
		fmt.Fprintf(e.out, "project %s: %d media item(s)\n", p.ID(), len(items))
		for _, a := range items {
			fmt.Fprintf(e.out, "  asset:%s  %-8s %-10s %8d  %s\n", a.ID, a.MediaType, a.Mime, a.Size, a.Source.Name)
		}
		return ExitOK
	case "add", "import":
		if len(rest) < 2 {
			fmt.Fprintln(e.err, "usage: vivat project media add <name> <file...> [--json]")
			return ExitUsage
		}
		imported := make([]map[string]any, 0, len(rest)-1)
		for _, path := range rest[1:] {
			asset, ierr := p.ImportMediaPath(path, "")
			if ierr != nil {
				return fail(projectExitFor(ierr), ierr)
			}
			imported = append(imported, map[string]any{"ref": "asset:" + asset.ID, "id": asset.ID, "name": asset.Source.Name, "mime": asset.Mime, "size": asset.Size, "mediaType": asset.MediaType})
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-media@1", map[string]any{"ok": true, "project": p.ID(), "count": len(imported), "imported": imported})
			return ExitOK
		}
		for _, it := range imported {
			fmt.Fprintf(e.out, "asset:%s  %s\n", it["id"], it["name"])
		}
		return ExitOK
	case "rm", "remove", "delete":
		if len(rest) < 2 {
			fmt.Fprintln(e.err, "usage: vivat project media rm <name> <asset:<id>|id> [--json]")
			return ExitUsage
		}
		deleted, derr := p.RemoveMedia(rest[1])
		if derr != nil {
			return fail(projectExitFor(derr), derr)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-media@1", map[string]any{"ok": true, "project": p.ID(), "id": rest[1], "deleted": deleted})
			return ExitOK
		}
		fmt.Fprintf(e.out, "removed %s (blob deleted: %v)\n", rest[1], deleted)
		return ExitOK
	case "replace":
		if len(rest) < 3 {
			fmt.Fprintln(e.err, "usage: vivat project media replace <name> <from> <to> [--json]")
			return ExitUsage
		}
		res, rerr := p.ReplaceMedia(rest[1], rest[2])
		if rerr != nil {
			return fail(projectExitFor(rerr), rerr)
		}
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-project-media@1", map[string]any{"ok": true, "project": p.ID(), "from": res.From, "to": res.To, "replaced": res.Replaced, "timelines": res.Timelines})
			return ExitOK
		}
		fmt.Fprintf(e.out, "replaced %d reference(s) in %d timeline(s)\n", res.Replaced, len(res.Timelines))
		for _, tl := range res.Timelines {
			fmt.Fprintf(e.out, "  %s %s: %d (rev %d)\n", tl.ID, tl.Name, tl.Replaced, tl.Revision)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown project media subcommand %q (list|add|rm|replace)\n", sub)
		return ExitUsage
	}
}

func projectStory(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, projectUsage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	case "list", "ls":
		return projectStoryList(e, args[1:])
	case "create", "new", "add":
		return projectStoryCreate(e, args[1:])
	case "rename":
		return projectStoryRename(e, args[1:])
	case "remove", "rm", "delete":
		return projectStoryRemove(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown project story subcommand %q\n%s\n", args[0], projectUsage)
		return ExitUsage
	}
}

func projectStoryList(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 {
		fmt.Fprintln(e.err, "usage: vivat project story list <name> [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	info, lerr := project.List(root)
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return projectExitFor(lerr)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-stories@1", map[string]any{
			"ok": true, "root": info.Root, "name": info.Name, "stories": info.Stories,
		})
		return ExitOK
	}
	if len(info.Stories) == 0 {
		fmt.Fprintf(e.out, "project %q has no stories\n", info.Name)
		return ExitOK
	}
	for _, st := range info.Stories {
		fmt.Fprintf(e.out, "%-10s %-24s %s\n", st.ID, st.Name, st.Path)
	}
	return ExitOK
}

func projectStoryCreate(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"name": true, "form": true, "expression": true},
		map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 1 {
		fmt.Fprintln(e.err, "usage: vivat project story create <name> [--name N] [--form script|novel|storyboard] [--expression <text>] [--json]")
		return ExitUsage
	}
	form := strings.ToLower(strings.TrimSpace(vals["form"]))
	if form == "" {
		form = story.FormScript
	}
	if !story.FormValid(form) {
		fmt.Fprintf(e.err, "unknown form %q (want script|novel|storyboard)\n", vals["form"])
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	name := strings.TrimSpace(vals["name"])
	expression := strings.TrimSpace(vals["expression"])
	info, cerr := project.CreateStory(root, name, func(scriptPath string) error {
		docName := name
		if docName == "" {
			docName = filepath.Base(filepath.Dir(scriptPath))
		}
		doc := story.New(docName, form)
		doc.Expression = expression
		return story.SaveFile(scriptPath, doc)
	})
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return projectExitFor(cerr)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-story@1", map[string]any{"ok": true, "story": info})
		return ExitOK
	}
	fmt.Fprintf(e.out, "created story %s (%q) at %s\n", info.ID, info.Name, info.Path)
	return ExitOK
}

func projectStoryRename(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args, map[string]bool{"name": true}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 || strings.TrimSpace(vals["name"]) == "" {
		fmt.Fprintln(e.err, "usage: vivat project story rename <name> <id|name> --name N [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	info, nerr := project.RenameStory(root, pos[1], vals["name"])
	if nerr != nil {
		fmt.Fprintln(e.err, nerr)
		return projectExitFor(nerr)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-story@1", map[string]any{"ok": true, "story": info})
		return ExitOK
	}
	fmt.Fprintf(e.out, "renamed story %s -> %q\n", info.ID, info.Name)
	return ExitOK
}

func projectStoryRemove(e *env, args []string) int {
	pos, _, bools, err := parseProjectFlags(args, map[string]bool{}, map[string]bool{"json": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 {
		fmt.Fprintln(e.err, "usage: vivat project story remove <name> <id|name> [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	if rerr := project.RemoveStory(root, pos[1]); rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-story@1", map[string]any{"ok": true, "removed": pos[1]})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed story %q from project %q\n", pos[1], pos[0])
	return ExitOK
}

func projectTimelineReproject(e *env, args []string) int {
	pos, vals, bools, err := parseProjectFlags(args,
		map[string]bool{"story": true, "refs": true, "shot-seconds": true, "width": true, "height": true, "fps": true},
		map[string]bool{"json": true, "force": true})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if bools["help"] {
		fmt.Fprintln(e.out, projectUsage)
		return ExitOK
	}
	if len(pos) != 2 {
		fmt.Fprintln(e.err, "usage: vivat project timeline reproject <name> <id|name> [--story S] [--refs auto|off] [--shot-seconds S] [--width W] [--height H] [--fps F] [--force] [--json]")
		return ExitUsage
	}
	root, rerr := storedProjectRoot(pos[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return projectExitFor(rerr)
	}
	opts := project.ReprojectOptions{StoryRef: vals["story"], Refs: vals["refs"], Force: bools["force"]}
	if v := strings.TrimSpace(vals["width"]); v != "" {
		n, cerr := strconv.Atoi(v)
		if cerr != nil {
			fmt.Fprintln(e.err, "--width must be an integer")
			return ExitUsage
		}
		opts.Width = n
	}
	if v := strings.TrimSpace(vals["height"]); v != "" {
		n, cerr := strconv.Atoi(v)
		if cerr != nil {
			fmt.Fprintln(e.err, "--height must be an integer")
			return ExitUsage
		}
		opts.Height = n
	}
	if v := strings.TrimSpace(vals["fps"]); v != "" {
		f, ferr := strconv.ParseFloat(v, 64)
		if ferr != nil {
			fmt.Fprintln(e.err, "--fps must be a number")
			return ExitUsage
		}
		opts.FPS = f
	}
	if v := strings.TrimSpace(vals["shot-seconds"]); v != "" {
		f, ferr := strconv.ParseFloat(v, 64)
		if ferr != nil {
			fmt.Fprintln(e.err, "--shot-seconds must be a number")
			return ExitUsage
		}
		opts.DefaultShotSeconds = f
	}
	res, err := project.ReprojectTimeline(root, pos[1], opts)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return projectExitFor(err)
	}
	if bools["json"] {
		_ = writeJSON(e.out, "vivat.cli-project-timeline-reproject@1", map[string]any{"ok": true, "result": res})
		return ExitOK
	}
	if res.Skipped {
		fmt.Fprintf(e.out, "timeline %s (\"%s\") already at story revision %d — %s\n", res.Timeline.ID, res.Timeline.Name, res.StoryRevision, res.Reason)
		return ExitOK
	}
	cards, clips, captions, markers := 0, 0, 0, 0
	duration := 0.0
	if res.Result != nil {
		cards, clips, captions, markers, duration = res.Result.Cards, res.Result.Clips, res.Result.Captions, res.Result.Markers, res.Result.Duration
	}
	fmt.Fprintf(e.out, "reprojected timeline %s (\"%s\") from story %s rev %d: %d cards, %d clips, %d captions, %d markers, %.2fs\n",
		res.Timeline.ID, res.Timeline.Name, res.StoryName, res.StoryRevision, cards, clips, captions, markers, duration)
	return ExitOK
}
