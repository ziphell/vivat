package cli

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
)

// cmdStoryDevices routes the device catalog commands: list (default), add,
// remove, validate and dir (installed pack directory).
func cmdStoryDevices(e *env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "add", "install":
			return storyDevicesAdd(e, args[1:])
		case "remove", "rm":
			return storyDevicesRemove(e, args[1:])
		case "validate", "check":
			return storyDevicesValidate(e, args[1:])
		case "dir":
			return storyDevicesDir(e, args[1:])
		case "list", "ls":
			return storyDevicesList(e, args[1:])
		}
	}
	return storyDevicesList(e, args)
}

func storyDevicesList(e *env, args []string) int {
	fs := newFlagSet("story devices list")
	category := fs.String("category", "", "filter by category: structure|reveal|pacing|time|macro")
	source := fs.String("source", "", "filter by source: builtin|user (default: all)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 0 {
		fmt.Fprintln(e.err, "usage: vivat story devices [--category structure|reveal|pacing|time|macro] [--source builtin|user] [--json]")
		return ExitUsage
	}
	cat := strings.ToLower(strings.TrimSpace(*category))
	src := strings.ToLower(strings.TrimSpace(*source))
	if src != "" && src != "builtin" && src != "user" {
		fmt.Fprintf(e.err, "unknown source %q (want builtin|user)\n", *source)
		return ExitUsage
	}
	all := story.Devices()
	list := make([]story.Device, 0, len(all))
	for _, d := range all {
		if cat != "" && d.Category != cat {
			continue
		}
		if src != "" && d.Source != src {
			continue
		}
		list = append(list, d)
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-devices@1", map[string]any{
			"ok": true, "category": cat, "source": src, "count": len(list), "devices": list,
		})
		return ExitOK
	}
	for _, d := range list {
		line := fmt.Sprintf("%s  [%s] %s", d.ID, d.Category, d.Label)
		if d.When != "" {
			line += " — " + d.When
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func storyDevicesDir(e *env, args []string) int {
	asJSON := false
	for _, a := range args {
		switch a {
		case "--json":
			asJSON = true
		case "-h", "--help":
			fmt.Fprintln(e.out, "usage: vivat story devices dir [--json]")
			return ExitOK
		default:
			fmt.Fprintln(e.err, "usage: vivat story devices dir [--json]")
			return ExitUsage
		}
	}
	dir := story.DevicePacksDir()
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-devices-dir@1", map[string]any{"ok": true, "dir": dir, "packs": story.InstalledDevicePacks()})
		return ExitOK
	}
	fmt.Fprintln(e.out, dir)
	for _, p := range story.InstalledDevicePacks() {
		fmt.Fprintf(e.out, "  %s (%d devices, ok=%v)\n", p.File, p.Devices, p.OK)
	}
	return ExitOK
}

func storyDevicesValidate(e *env, args []string) int {
	fs := newFlagSet("story devices validate")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story devices validate <file.json> [--json]")
		return ExitUsage
	}
	report := story.CheckDevicePackFile(rest[0])
	errs, warns := 0, 0
	for _, issue := range report.Issues {
		if issue.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-devices-validate@1", map[string]any{
			"ok": report.OK, "path": report.Path, "name": report.Name, "devices": report.Devices,
			"errors": errs, "warnings": warns, "issues": report.Issues,
		})
		if !report.OK {
			return ExitError
		}
		return ExitOK
	}
	status := "OK"
	if !report.OK {
		status = "FAIL"
	}
	fmt.Fprintf(e.out, "%s %s · %d device(s) · %d error(s), %d warning(s)\n", status, report.Path, report.Devices, errs, warns)
	for _, issue := range report.Issues {
		fmt.Fprintf(e.out, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
	}
	if !report.OK {
		return ExitError
	}
	return ExitOK
}

func storyDevicesAdd(e *env, args []string) int {
	fs := newFlagSet("story devices add")
	name := fs.String("name", "", "installed pack name (default: pack name or file base name)")
	force := fs.Bool("force", false, "overwrite an existing pack file")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story devices add <file.json> [--name <pack>] [--force] [--json]")
		return ExitUsage
	}
	dest, report, err := story.InstallDevicePack(rest[0], *name, *force)
	if err != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": err.Error()}
			if report != nil {
				payload["issues"] = report.Issues
			}
			_ = writeJSON(e.out, "vivat.cli-story-devices-add@1", payload)
		} else {
			fmt.Fprintln(e.err, err)
			if report != nil {
				for _, issue := range report.Issues {
					fmt.Fprintf(e.err, "  %s %s: %s\n", issue.Severity, issue.Code, issue.Message)
				}
			}
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-devices-add@1", map[string]any{
			"ok": true, "path": dest, "name": report.Name, "devices": report.Devices, "issues": report.Issues,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed device pack %s (%d device(s))\n", dest, report.Devices)
	return ExitOK
}

func storyDevicesRemove(e *env, args []string) int {
	fs := newFlagSet("story devices remove")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story devices remove <pack> [--json]")
		return ExitUsage
	}
	if err := story.RemoveDevicePack(rest[0]); err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-devices-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-devices-remove@1", map[string]any{"ok": true, "name": rest[0]})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed device pack %s\n", rest[0])
	return ExitOK
}

func storyDeviceShow(e *env, args []string) int {
	fs := newFlagSet("story device")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat story device <id> [--json]")
		return ExitUsage
	}
	dev, ok := story.DeviceByID(rest[0])
	if !ok {
		msg := fmt.Sprintf("unknown device %q (see vivat story devices)", rest[0])
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-story-device@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-device@1", map[string]any{"ok": true, "device": dev})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s (v%d) · %s · %s\n", dev.ID, dev.Version, dev.Category, dev.Label)
	if dev.When != "" {
		fmt.Fprintf(e.out, "  when: %s\n", dev.When)
	}
	if dev.Guidance != "" {
		fmt.Fprintf(e.out, "  guidance: %s\n", dev.Guidance)
	}
	if len(dev.Params) > 0 {
		fmt.Fprintln(e.out, "  params:")
		for _, p := range dev.Params {
			line := fmt.Sprintf("    %s (%s", p.Key, p.Type)
			if p.Default != nil {
				line += fmt.Sprintf(", default=%v", p.Default)
			}
			line += ")"
			if p.Label != "" {
				line += " " + p.Label
			}
			fmt.Fprintln(e.out, line)
		}
	}
	if len(dev.Beats) > 0 {
		fmt.Fprintln(e.out, "  beats:")
		for _, b := range dev.Beats {
			line := fmt.Sprintf("    %s → role=%s", b.Key, b.Role)
			if b.Summary != "" {
				line += fmt.Sprintf(" summary=%q", b.Summary)
			}
			if b.PayoffKey != "" {
				line += " payoff→" + b.PayoffKey
			}
			fmt.Fprintln(e.out, line)
		}
	} else {
		fmt.Fprintln(e.out, "  beats: generated dynamically (stages param)")
	}
	return ExitOK
}

func storyInstantiate(e *env, args []string) int {
	fs := newFlagSet("story instantiate")
	scene := fs.String("scene", "", "scene id to instantiate the device into")
	device := fs.String("device", "", "device id (e.g. foreshadow, builtin/reveal, quest-chain)")
	expected := fs.Int("expected-revision", -1, "abort unless the file is at this revision")
	dryRun := fs.Bool("dry-run", false, "apply in memory without writing the file")
	asJSON := fs.Bool("json", false, "JSON output")
	params := map[string]any{}
	var paramErr error
	fs.Func("param", "device parameter key=value (repeatable)", func(v string) error {
		kv := strings.SplitN(v, "=", 2)
		if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" {
			paramErr = fmt.Errorf("param %q must be key=value", v)
			return paramErr
		}
		params[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		return nil
	})
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if paramErr != nil {
		fmt.Fprintln(e.err, paramErr)
		return ExitUsage
	}
	if len(rest) != 1 || strings.TrimSpace(*scene) == "" || strings.TrimSpace(*device) == "" {
		fmt.Fprintln(e.err, "usage: vivat story instantiate <dir|script.xml> --scene <id> --device <id> [--param k=v]... [--expected-revision N] [--dry-run] [--json]")
		return ExitUsage
	}
	fail := func(msg string, code int, extra map[string]any) int {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": msg, "path": rest[0]}
			for k, v := range extra {
				payload[k] = v
			}
			_ = writeJSON(e.out, "vivat.cli-story-instantiate@1", payload)
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return code
	}
	file, _, rerr := story.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		return fail(err.Error(), ExitError, nil)
	}
	if *expected >= 0 && doc.Revision != *expected {
		return fail(fmt.Sprintf("revision conflict: %s is at revision %d, expected %d (re-read state and retry)", file, doc.Revision, *expected),
			ExitError, map[string]any{"revision": doc.Revision, "expectedRevision": *expected})
	}
	ops, err := story.DeviceOps(doc, *scene, *device, params)
	if err != nil {
		return fail(err.Error(), ExitError, nil)
	}
	next, notes, err := story.Apply(doc, ops)
	if err != nil {
		return fail(err.Error(), ExitError, map[string]any{"revision": doc.Revision})
	}
	written := false
	if !*dryRun {
		if err := story.SaveFile(file, next); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		written = true
	}
	created := story.CreatedIDsBetween(doc, next)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-instantiate@1", map[string]any{
			"ok": true, "path": file, "scene": *scene, "device": *device, "applied": len(ops),
			"notes": notes, "previousRevision": doc.Revision, "revision": next.Revision,
			"dryRun": *dryRun, "written": written, "createdIds": created,
		})
		return ExitOK
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run"
	}
	fmt.Fprintf(e.out, "%s device %s: %d beat(s), revision %d → %d\n", mode, *device, len(ops), doc.Revision, next.Revision)
	if len(created.Beats) > 0 {
		fmt.Fprintf(e.out, "%s create: beats=%s\n", mode, strings.Join(created.Beats, ","))
	}
	if !written {
		fmt.Fprintln(e.out, "(dry-run: file not written)")
	}
	return ExitOK
}
