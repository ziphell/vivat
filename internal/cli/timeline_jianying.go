package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/timeline"
)

func timelineHasClips(doc *timeline.Document) bool {
	for _, track := range doc.Tracks {
		if len(track.Clips) > 0 {
			return true
		}
	}
	return false
}

func timelineHasItems(doc *timeline.Document) bool {
	for _, track := range doc.Tracks {
		if len(track.Overlays) > 0 {
			return true
		}
	}
	return false
}

// timelineJianying exports the cut as a 剪映 / CapCut draft: the JSON pair the
// editor opens (printed with --json), or a complete draft folder with --out,
// or an installation into the editor's draft library with --install.
func timelineJianying(e *env, args []string) int {
	fs := newFlagSet("timeline jianying")
	flavorFlag := fs.String("flavor", "jianying", "editor flavor: jianying | capcut")
	name := fs.String("name", "", "draft name shown in the editor (default: the timeline name)")
	out := fs.String("out", "", "write a complete draft folder to this path")
	install := fs.Bool("install", false, "install into the editor's draft library (剪映 / CapCut) and register it")
	osName := fs.String("os", "", "platform written into the draft: windows | mac (default windows)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline jianying <dir|index.tlml.html> [--flavor jianying|capcut] [--name <draft>] [--out <draft dir> | --install] [--json]")
		return ExitUsage
	}
	if *out != "" && *install {
		fmt.Fprintln(e.err, "--out and --install are mutually exclusive")
		return ExitUsage
	}
	flavor := timeline.JianyingFlavor(strings.ToLower(strings.TrimSpace(*flavorFlag)))
	if flavor != timeline.JianyingFlavorJianying && flavor != timeline.JianyingFlavorCapCut {
		fmt.Fprintln(e.err, "--flavor must be jianying or capcut")
		return ExitUsage
	}
	if v := strings.ToLower(strings.TrimSpace(*osName)); v != "" && v != "windows" && v != "mac" {
		fmt.Fprintln(e.err, "--os must be windows or mac")
		return ExitUsage
	}
	file, dir, rerr := timeline.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, warnings, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-jianying@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	if !timelineHasClips(doc) {
		return fail("this timeline has no clips to export yet")
	}
	fidelity := timeline.TimelineFidelity(doc)
	draft := timeline.ToJianyingDraft(doc, timeline.JianyingOptions{
		DraftName: strings.TrimSpace(*name), Flavor: flavor, OS: strings.ToLower(strings.TrimSpace(*osName)),
	})
	draftName, _ := draft.Meta["draft_name"].(string)
	appName := "剪映"
	if flavor == timeline.JianyingFlavorCapCut {
		appName = "CapCut"
	}
	_ = file

	if *out != "" || *install {
		target := strings.TrimSpace(*out)
		root := ""
		register := false
		if *install {
			root = timeline.DefaultJianyingDraftRoot(flavor)
			if root == "" {
				return fail("could not locate the " + appName + " draft folder on this platform; open " + appName + " once, or use --out <dir>")
			}
			if st, serr := os.Stat(root); serr != nil || !st.IsDir() {
				return fail("draft folder not found: " + root + " — open " + appName + " once first, or use --out <dir>")
			}
			base := timeline.JianyingSafeName(draftName)
			target = filepath.Join(root, base)
			for i := 2; ; i++ {
				if _, serr := os.Stat(target); os.IsNotExist(serr) {
					break
				}
				target = filepath.Join(root, fmt.Sprintf("%s-%d", base, i))
			}
			register = true
		}
		coverSrc := ""
		if strings.TrimSpace(doc.Cover) != "" {
			candidate := timeline.ResolveSrc(dir, doc.Cover)
			if st, serr := os.Stat(candidate); serr == nil && !st.IsDir() {
				coverSrc = candidate
			}
		}
		got, werr := timeline.WriteJianyingDraft(draft, timeline.JianyingInstallOptions{
			Dir: target, Root: root, Register: register, CoverSrc: coverSrc,
			Resolve: func(src string) string { return timeline.ResolveSrc(dir, src) },
		})
		if werr != nil {
			return fail(werr.Error())
		}
		if *asJSON {
			payload := map[string]any{
				"ok": true, "path": got, "flavor": string(flavor), "draftName": draftName,
				"installed": *install, "media": draft.Media, "warnings": draft.Warnings, "fidelity": fidelity,
			}
			_ = writeJSON(e.out, "vivat.cli-timeline-jianying@1", payload)
			return ExitOK
		}
		if *install {
			fmt.Fprintf(e.out, "Installed a %s draft at %s. Restart %s to see it in the draft list.\n", appName, got, appName)
		} else {
			fmt.Fprintf(e.out, "Wrote a %s draft folder at %s (%d media file(s)).\n", appName, got, len(draft.Media))
		}
		for _, w := range draft.Warnings {
			fmt.Fprintln(e.out, w)
		}
		fmt.Fprintln(e.out, timeline.FormatFidelity(fidelity))
		return ExitOK
	}

	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-jianying@1", map[string]any{
			"ok": true, "flavor": string(flavor), "draftName": draftName,
			"content": draft.Content, "meta": draft.Meta, "media": draft.Media, "warnings": draft.Warnings,
			"fidelity": fidelity,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "%s draft %q: %d media file(s), %d track(s). Pass --out <dir> to write a draft folder, or --install to add it to %s.\n",
		appName, draftName, len(draft.Media), len(draft.Content["tracks"].([]any)), appName)
	for _, w := range draft.Warnings {
		fmt.Fprintln(e.out, w)
	}
	fmt.Fprintln(e.out, timeline.FormatFidelity(fidelity))
	return ExitOK
}

// timelineJianyingOtio writes a 剪映专业版 OTIO (.otioz) exchange package:
// content.otio plus every referenced media file under media/.
func timelineJianyingOtio(e *env, args []string) int {
	fs := newFlagSet("timeline jianying-otio")
	out := fs.String("out", "", "write the .otioz package to this path (default: <timeline dir>/exports/<name>.otioz)")
	name := fs.String("name", "", "timeline name shown in the editor (default: the timeline name)")
	cover := fs.String("cover", "", "cover image declared as an extra media reference")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline jianying-otio <dir|index.tlml.html> [--out cut.otioz] [--name <name>] [--cover <image>] [--json]")
		return ExitUsage
	}
	_, dir, rerr := timeline.ResolveSource(rest[0])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	doc, warnings, lerr := timeline.Load(rest[0])
	if lerr != nil {
		fmt.Fprintln(e.err, lerr)
		return ExitError
	}
	for _, w := range warnings {
		fmt.Fprintln(e.err, "warning:", w)
	}
	fail := func(msg string) int {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-jianying-otio@1", map[string]any{"ok": false, "error": msg})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	if !timelineHasClips(doc) && !timelineHasItems(doc) {
		return fail("this timeline has no clips or text to export yet")
	}
	coverPath := ""
	if strings.TrimSpace(*cover) != "" {
		abs, aerr := pathx.Abs(*cover)
		if aerr != nil {
			return fail(aerr.Error())
		}
		coverPath = abs
	}
	fidelity := timeline.TimelineFidelity(doc)
	pkg := timeline.ToJianyingOtio(doc, timeline.JianyingOtioOptions{Name: strings.TrimSpace(*name), Cover: coverPath})
	entries := make([]timeline.OtiozMediaEntry, 0, len(pkg.Media))
	zipPaths := make([]string, 0, len(pkg.Media))
	for _, file := range pkg.Media {
		srcPath := file.Src
		if coverPath != "" && file.Src == coverPath {
			srcPath = coverPath
		} else {
			srcPath = timeline.ResolveSrc(dir, file.Src)
		}
		data, rerr := os.ReadFile(srcPath)
		if rerr != nil {
			return fail(fmt.Sprintf("could not read media %s: %v", file.Src, rerr))
		}
		entries = append(entries, timeline.OtiozMediaEntry{ZipPath: file.ZipPath, Data: data})
		zipPaths = append(zipPaths, file.ZipPath)
	}
	zipData, zerr := timeline.BuildOtioz(pkg.Content, entries)
	if zerr != nil {
		return fail(fmt.Sprintf("could not build the OTIO package: %v", zerr))
	}
	outPath := strings.TrimSpace(*out)
	if outPath == "" {
		baseName := strings.TrimSpace(doc.Name)
		if baseName == "" {
			baseName = "cut"
		}
		outPath = filepath.Join(dir, "exports", timeline.JianyingSafeName(baseName)+".otioz")
	}
	if abs, aerr := pathx.Abs(outPath); aerr == nil {
		outPath = abs
	}
	if werr := os.MkdirAll(filepath.Dir(outPath), 0o755); werr != nil {
		return fail(fmt.Sprintf("could not write the OTIO package to %s: %v", outPath, werr))
	}
	if werr := os.WriteFile(outPath, zipData, 0o644); werr != nil {
		return fail(fmt.Sprintf("could not write the OTIO package to %s: %v", outPath, werr))
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-jianying-otio@1", map[string]any{
			"ok": true, "path": outPath, "name": pkg.Content["name"], "bytes": len(zipData),
			"media": zipPaths, "warnings": pkg.Warnings, "fidelity": fidelity,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "Wrote %s as a 剪映 OTIO package (%d bytes, %d media file(s)). Open it in 剪映专业版 12.0.0+ (… → 导入外部剪映草稿).\n", outPath, len(zipData), len(pkg.Media))
	for _, w := range pkg.Warnings {
		fmt.Fprintln(e.out, w)
	}
	fmt.Fprintln(e.out, timeline.FormatFidelity(fidelity))
	return ExitOK
}
