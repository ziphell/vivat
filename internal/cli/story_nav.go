package cli

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/story"
)

const storyNavUsage = `usage: vivat story outline <dir|script.xml> [--depth scene|beat] [--scene <id>] [--from N] [--limit N] [--seconds] [--json]
       vivat story read <dir|script.xml> <id> [--json]
       vivat story grep <dir|script.xml> <pattern> [--scene <id>] [--what scene|beat|block|character|fact|flag|memory|state|relation|arc] [--case-sensitive] [--limit N] [--json]
       vivat story refs <dir|script.xml> <id> [--json]

navigation for large story documents (read like a big code repository instead of
dumping everything): outline is the index (counts, cast, a window of scenes with
their scene card and optional beat list); read is go-to-definition for a scene,
beat, block, character, fact, flag or arc; grep searches the text of scenes,
beats, blocks and entity sheets; refs is find-references for an id (cast, POV,
dialogue, knowledge, mentions/reveals, state, relation, memory, arc turns,
payoff, flag when/sets/clears).`

func storyLoadDocArg(e *env, arg, format string) (*story.Document, string, bool) {
	file, _, rerr := story.ResolveSource(arg)
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return nil, "", false
	}
	doc, err := story.LoadFile(file)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return nil, "", false
	}
	return doc, file, true
}

func storyOutlineCmd(e *env, args []string) int {
	fs := newFlagSet("story outline")
	depth := fs.String("depth", "scene", "scene | beat (beat lists each beat under its scene)")
	scene := fs.String("scene", "", "limit to one scene (scene id or a beat id inside it)")
	from := fs.Int("from", 1, "1-based scene index to start from")
	limit := fs.Int("limit", 200, "maximum number of scenes to return")
	seconds := fs.Bool("seconds", false, "add the estimated screen time of each scene")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, storyNavUsage)
		return ExitUsage
	}
	doc, file, ok := storyLoadDocArg(e, rest[0], "vivat.cli-story-outline@1")
	if !ok {
		return ExitError
	}
	res, oerr := story.BuildOutline(doc, story.OutlineOptions{Depth: *depth, Scene: *scene, From: *from, Limit: *limit, Seconds: *seconds})
	if oerr != nil {
		fmt.Fprintln(e.err, oerr)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-outline@1", map[string]any{"ok": true, "path": file, "outline": res})
		return ExitOK
	}
	printStoryOutline(e, doc, res)
	return ExitOK
}

// printStoryOutline renders an outline result as text (shared by `story outline`
// and the default summary of `story show`).
func printStoryOutline(e *env, doc *story.Document, res *story.OutlineResult) {
	form := doc.FormOrDefault()
	target := ""
	if res.TargetSec > 0 {
		target = fmt.Sprintf(" · target %.0fs", res.TargetSec)
	}
	fmt.Fprintf(e.out, "%s (%s, rev %d) · %d scenes · %d beats · %d blocks · %d characters · %d facts%s\n",
		res.Name, form, res.Revision, res.Counts.Scenes, res.Counts.Beats, res.Counts.Blocks, res.Counts.Characters, res.Counts.Facts, target)
	if len(res.Characters) > 0 {
		parts := make([]string, 0, len(res.Characters))
		for _, c := range res.Characters {
			label := c.ID
			if c.Name != "" {
				label += "(" + c.Name + ")"
			}
			parts = append(parts, label)
		}
		const maxShownChars = 30
		line := "characters: " + strings.Join(parts[:minInt(len(parts), maxShownChars)], " ")
		if len(parts) > maxShownChars {
			line += fmt.Sprintf(" … (+%d more; see --json for the full cast)", len(parts)-maxShownChars)
		}
		fmt.Fprintln(e.out, line)
	}
	if res.Returned == 0 {
		fmt.Fprintf(e.out, "scenes: no scenes at from=%d (total %d)\n", res.From, res.TotalScenes)
		return
	}
	fmt.Fprintf(e.out, "scenes %d–%d of %d:\n", res.From, res.From+res.Returned-1, res.TotalScenes)
	for _, sc := range res.Scenes {
		line := fmt.Sprintf("  %d  %s  %s", sc.Index, sc.ID, sc.Heading)
		if sc.POV != "" {
			line += "  POV " + sc.POV
		}
		if sc.Goal != "" {
			line += "  goal=" + sc.Goal
		}
		if sc.ValueShift != "" {
			line += "  value=" + sc.ValueShift
		}
		line += fmt.Sprintf("  · %d beats / %d blocks", sc.Beats, sc.Blocks)
		if sc.Seconds > 0 {
			if sc.Seconds < 10 {
				line += fmt.Sprintf(" · ~%.1fs", sc.Seconds)
			} else {
				line += fmt.Sprintf(" · ~%.0fs", sc.Seconds)
			}
		}
		fmt.Fprintln(e.out, line)
		for _, b := range sc.BeatList {
			bl := fmt.Sprintf("      %s", b.ID)
			if b.Role != "" {
				bl += " [" + b.Role + "]"
			}
			if b.Summary != "" {
				bl += " " + b.Summary
			}
			bl += fmt.Sprintf(" [%d]", b.Blocks)
			fmt.Fprintln(e.out, bl)
		}
	}
	if res.Truncated {
		fmt.Fprintf(e.out, "next: --from %d (more scenes follow)\n", res.NextFrom)
	}

}

func storyReadCmd(e *env, args []string) int {
	fs := newFlagSet("story read")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, storyNavUsage)
		return ExitUsage
	}
	doc, file, ok := storyLoadDocArg(e, rest[0], "vivat.cli-story-read@1")
	if !ok {
		return ExitError
	}
	res, rerr := story.Read(doc, rest[1])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-read@1", map[string]any{"ok": true, "path": file, "result": res})
		return ExitOK
	}
	printStoryBlock := func(e *env, blk *story.Block) {
		line := fmt.Sprintf("    [%s] %s", blk.ID, blk.Kind)
		if blk.Kind == story.KindDialogue && blk.Character != "" {
			line += " " + blk.Character
			if blk.Parenthetical != "" {
				line += " (" + blk.Parenthetical + ")"
			}
		}
		if blk.Shot != nil {
			var parts []string
			if blk.Shot.Framing != "" {
				parts = append(parts, blk.Shot.Framing)
			}
			if blk.Shot.Movement != "" {
				parts = append(parts, blk.Shot.Movement)
			}
			if blk.Shot.Duration > 0 {
				parts = append(parts, fmt.Sprintf("%.1fs", blk.Shot.Duration))
			}
			if blk.Shot.Ref != "" {
				parts = append(parts, "ref "+blk.Shot.Ref)
			}
			if len(parts) > 0 {
				line += " " + strings.Join(parts, " / ")
			}
		}
		text := strings.TrimSpace(strings.ReplaceAll(blk.Text, "\n", " "))
		if text != "" {
			line += ": " + text
		}
		if blk.Intent != "" {
			line += "  (intent: " + blk.Intent + ")"
		}
		var tags []string
		if len(blk.Mentions) > 0 {
			tags = append(tags, "mentions="+strings.Join(blk.Mentions, ","))
		}
		if len(blk.Reveals) > 0 {
			tags = append(tags, "reveals="+strings.Join(blk.Reveals, ","))
		}
		if len(tags) > 0 {
			line += "  [" + strings.Join(tags, " · ") + "]"
		}
		fmt.Fprintln(e.out, line)
	}
	switch res.Kind {
	case "scene":
		sc := res.Scene
		head := fmt.Sprintf("scene %s · %s", sc.ID, story.SceneHeading(*sc))
		if sc.POV != "" {
			head += " · POV " + sc.POV
		}
		if len(sc.Characters) > 0 {
			head += " · cast " + strings.Join(sc.Characters, ",")
		}
		fmt.Fprintln(e.out, head)
		var card []string
		for _, f := range [][2]string{{"goal", sc.Goal}, {"conflict", sc.Conflict}, {"outcome", sc.Outcome}, {"valueShift", sc.ValueShift}, {"notes", sc.Notes}} {
			if f[1] != "" {
				card = append(card, f[0]+"="+f[1])
			}
		}
		if len(card) > 0 {
			fmt.Fprintf(e.out, "  %s\n", strings.Join(card, " · "))
		}
		for bi := range sc.Beats {
			b := sc.Beats[bi]
			line := fmt.Sprintf("  beat %s", b.ID)
			if b.Role != "" {
				line += " [" + b.Role + "]"
			}
			if b.Summary != "" {
				line += " " + b.Summary
			}
			fmt.Fprintln(e.out, line)
			for ki := range b.Blocks {
				printStoryBlock(e, &b.Blocks[ki])
			}
		}
	case "beat":
		sc := res.SceneCard
		fmt.Fprintf(e.out, "beat %s · scene %s (%s)", res.Beat.ID, sc.ID, strings.TrimSpace(strings.Join([]string{sc.IntExt, sc.Location, sc.TimeOfDay}, " ")))
		if res.PrevBeat != "" || res.NextBeat != "" {
			fmt.Fprintf(e.out, " · prev=%s next=%s", res.PrevBeat, res.NextBeat)
		}
		fmt.Fprintln(e.out)
		var card []string
		for _, f := range [][2]string{{"goal", sc.Goal}, {"conflict", sc.Conflict}, {"outcome", sc.Outcome}, {"valueShift", sc.ValueShift}} {
			if f[1] != "" {
				card = append(card, f[0]+"="+f[1])
			}
		}
		if len(card) > 0 {
			fmt.Fprintf(e.out, "  scene card: %s\n", strings.Join(card, " · "))
		}
		line := "  "
		if res.Beat.Role != "" {
			line += "[" + res.Beat.Role + "] "
		}
		line += res.Beat.Summary
		fmt.Fprintln(e.out, line)
		for ki := range res.Beat.Blocks {
			printStoryBlock(e, &res.Beat.Blocks[ki])
		}
	case "block":
		sc := res.SceneCard
		fmt.Fprintf(e.out, "block %s (%s) · beat %s (scene %s · %s)\n", res.ID, res.Block.Kind, res.Beat.ID, sc.ID, strings.TrimSpace(strings.Join([]string{sc.IntExt, sc.Location, sc.TimeOfDay}, " ")))
		printStoryBlock(e, res.Block)
		if res.PrevBlock != "" || res.NextBlock != "" {
			fmt.Fprintf(e.out, "  prev block=%s next block=%s\n", res.PrevBlock, res.NextBlock)
		}
	case "character":
		c := res.Character
		name := c.Name
		if name == "" {
			name = c.ID
		}
		fmt.Fprintf(e.out, "character %s (%s)\n", c.ID, name)
		for _, f := range [][2]string{{"goal", c.Goal}, {"voice", c.Voice}, {"notes", c.Notes}, {"want", c.Want}, {"need", c.Need}, {"lie", c.Lie}, {"truth", c.Truth}, {"wound", c.Wound}} {
			if f[1] != "" {
				fmt.Fprintf(e.out, "  %s: %s\n", f[0], f[1])
			}
		}
	case "fact":
		f := res.Fact
		if f.Public {
			fmt.Fprintf(e.out, "fact %s [public]: %s\n", f.ID, f.Text)
		} else {
			fmt.Fprintf(e.out, "fact %s: %s\n", f.ID, f.Text)
		}
	case "flag":
		f := res.Flag
		init := ""
		if f.Initial {
			init = " [initial]"
		}
		fmt.Fprintf(e.out, "flag %s%s: %s\n", f.ID, init, f.Desc)
	case "arc":
		a := res.Arc
		fmt.Fprintf(e.out, "arc %s (%s): %s → %s\n", a.ID, a.Character, a.From, a.To)
		for _, f := range [][2]string{{"want", a.Want}, {"need", a.Need}, {"lie", a.Lie}, {"truth", a.Truth}} {
			if f[1] != "" {
				fmt.Fprintf(e.out, "  %s: %s\n", f[0], f[1])
			}
		}
		if len(a.Turns) > 0 {
			fmt.Fprintf(e.out, "  turns: %s\n", strings.Join(a.Turns, ", "))
		}
	}
	return ExitOK
}

func storyGrepCmd(e *env, args []string) int {
	fs := newFlagSet("story grep")
	scene := fs.String("scene", "", "limit to one scene (scene id or beat id)")
	what := fs.String("what", "", "limit to one kind: scene|beat|block|character|fact|flag|memory|state|relation|arc")
	caseSensitive := fs.Bool("case-sensitive", false, "case-sensitive match")
	limit := fs.Int("limit", 50, "maximum matches to return (max 500)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, storyNavUsage)
		return ExitUsage
	}
	doc, file, ok := storyLoadDocArg(e, rest[0], "vivat.cli-story-grep@1")
	if !ok {
		return ExitError
	}
	res, gerr := story.Grep(doc, story.GrepOptions{Pattern: rest[1], Scene: *scene, What: *what, CaseSensitive: *caseSensitive, Limit: *limit})
	if gerr != nil {
		fmt.Fprintln(e.err, gerr)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-grep@1", map[string]any{"ok": true, "path": file, "result": res})
		return ExitOK
	}
	for _, m := range res.Matches {
		loc := m.Scene
		if m.Beat != "" {
			loc += "/" + m.Beat
		}
		if m.Block != "" {
			loc += "/" + m.Block
		}
		if loc == "" {
			loc = "-"
		}
		field := m.Kind
		if m.Field != "" {
			field += "." + m.Field
		}
		fmt.Fprintf(e.out, "%-14s %-20s %s\n", field, loc, m.Snippet)
	}
	if res.Total == 0 {
		fmt.Fprintf(e.out, "no match for %q\n", res.Pattern)
		return ExitOK
	}
	if res.Truncated {
		fmt.Fprintf(e.out, "%d of %d matches shown (use --limit or --scene to narrow)\n", res.Returned, res.Total)
	} else {
		fmt.Fprintf(e.out, "%d match(es)\n", res.Total)
	}
	return ExitOK
}

func storyRefsCmd(e *env, args []string) int {
	fs := newFlagSet("story refs")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 2 {
		fmt.Fprintln(e.err, storyNavUsage)
		return ExitUsage
	}
	doc, file, ok := storyLoadDocArg(e, rest[0], "vivat.cli-story-refs@1")
	if !ok {
		return ExitError
	}
	res, rerr := story.BuildRefs(doc, rest[1])
	if rerr != nil {
		fmt.Fprintln(e.err, rerr)
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-story-refs@1", map[string]any{"ok": true, "path": file, "result": res})
		return ExitOK
	}
	head := fmt.Sprintf("refs for %s %s", res.Kind, res.Target)
	if res.Name != "" && res.Name != res.Target {
		head += " (" + res.Name + ")"
	}
	fmt.Fprintf(e.out, "%s · %d ref(s)\n", head, len(res.Refs))
	for _, r := range res.Refs {
		loc := r.Scene
		if r.Beat != "" {
			loc += "/" + r.Beat
		}
		if r.Block != "" {
			loc += "/" + r.Block
		}
		line := fmt.Sprintf("  %-10s %s", r.Kind, loc)
		if r.Detail != "" {
			line += "  " + r.Detail
		}
		fmt.Fprintln(e.out, line)
	}
	return ExitOK
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
