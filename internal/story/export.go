package story

import (
	"fmt"
	"strings"
)

// Export renders the document as one surface form: script (Fountain screenplay),
// novel (Markdown prose) or storyboard (Markdown shot cards). An empty form
// uses the document's primary form. Export never mutates the document.
func Export(doc *Document, form string) (string, error) {
	if doc == nil {
		return "", fmt.Errorf("nil document")
	}
	form = strings.ToLower(strings.TrimSpace(form))
	if form == "" {
		form = doc.FormOrDefault()
	}
	switch form {
	case FormScript:
		return exportFountain(doc), nil
	case FormNovel:
		return exportNovel(doc), nil
	case FormStoryboard:
		return exportStoryboard(doc), nil
	}
	return "", fmt.Errorf("unknown form %q (want script|novel|storyboard)", form)
}

func isASCIIWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// scriptHeading renders "INT. 茶楼 - NIGHT" from the scene fields.
func scriptHeading(sc *Scene) string {
	ext := strings.TrimSpace(sc.IntExt)
	switch strings.ToUpper(ext) {
	case "INT":
		ext = "INT."
	case "EXT":
		ext = "EXT."
	case "INT/EXT", "I/E":
		ext = "INT./EXT."
	}
	loc := strings.TrimSpace(sc.Location)
	tod := strings.TrimSpace(sc.TimeOfDay)
	if isASCIIWord(tod) {
		tod = strings.ToUpper(tod)
	}
	head := strings.TrimSpace(ext + " " + loc)
	if head == "" {
		head = "SCENE"
	}
	if tod != "" {
		head += " - " + tod
	}
	return head
}

func novelHeading(sc *Scene, index int) string {
	loc := strings.TrimSpace(sc.Location)
	tod := strings.TrimSpace(sc.TimeOfDay)
	parts := make([]string, 0, 2)
	if loc != "" {
		parts = append(parts, loc)
	}
	if tod != "" {
		parts = append(parts, tod)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("第 %d 场", index+1)
	}
	return strings.Join(parts, " · ")
}

// writeBlockSep ensures a blank line before the next block when something was
// already written.
func writeBlockSep(b *strings.Builder) {
	s := b.String()
	if len(s) == 0 {
		return
	}
	if strings.HasSuffix(s, "\n\n") {
		return
	}
	if strings.HasSuffix(s, "\n") {
		b.WriteString("\n")
		return
	}
	b.WriteString("\n\n")
}

func writeParagraph(b *strings.Builder, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	writeBlockSep(b)
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		b.WriteString(strings.TrimRight(line, " \t"))
		b.WriteString("\n")
	}
}

// characterNames maps a character id to its display name (Name when set,
// falling back to the id): exports show "汪淼", not the raw id.
func characterNames(doc *Document) map[string]string {
	names := make(map[string]string, len(doc.Characters))
	for i := range doc.Characters {
		c := &doc.Characters[i]
		id := strings.TrimSpace(c.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = id
		}
		names[id] = name
	}
	return names
}

func displayName(names map[string]string, id string) string {
	id = strings.TrimSpace(id)
	if n, ok := names[id]; ok && n != "" {
		return n
	}
	return id
}

func fountainCue(character string) string {
	character = strings.TrimSpace(character)
	if isASCIIWord(character) {
		return strings.ToUpper(character)
	}
	return character
}

func exportFountain(doc *Document) string {
	var b strings.Builder
	names := characterNames(doc)
	if name := strings.TrimSpace(doc.Name); name != "" {
		fmt.Fprintf(&b, "Title: %s\n", name)
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		writeBlockSep(&b)
		b.WriteString(scriptHeading(sc))
		b.WriteString("\n")
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				switch blk.Kind {
				case KindAction:
					writeParagraph(&b, blk.Text)
				case KindDialogue:
					if strings.TrimSpace(blk.Character) == "" && strings.TrimSpace(blk.Text) == "" {
						continue
					}
					writeBlockSep(&b)
					b.WriteString(fountainCue(displayName(names, blk.Character)))
					b.WriteString("\n")
					if p := strings.TrimSpace(blk.Parenthetical); p != "" {
						if !strings.HasPrefix(p, "(") {
							p = "(" + p + ")"
						}
						b.WriteString(p)
						b.WriteString("\n")
					}
					for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(blk.Text, "\r\n", "\n")), "\n") {
						b.WriteString(strings.TrimRight(line, " \t"))
						b.WriteString("\n")
					}
				case KindTransition:
					text := strings.TrimSpace(blk.Text)
					if text == "" {
						continue
					}
					if isASCIIWord(text) {
						text = strings.ToUpper(text)
					}
					writeBlockSep(&b)
					b.WriteString(text)
					b.WriteString("\n")
				case KindNote:
					if text := strings.TrimSpace(blk.Text); text != "" {
						writeBlockSep(&b)
						b.WriteString("[[")
						b.WriteString(text)
						b.WriteString("]]\n")
					}
				}
			}
		}
	}
	return finishText(b.String())
}

func exportNovel(doc *Document) string {
	var b strings.Builder
	names := characterNames(doc)
	if name := strings.TrimSpace(doc.Name); name != "" {
		fmt.Fprintf(&b, "# %s\n", name)
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		writeBlockSep(&b)
		fmt.Fprintf(&b, "## %s\n", novelHeading(sc, si))
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				switch blk.Kind {
				case KindProse, KindAction:
					writeParagraph(&b, blk.Text)
				case KindDialogue:
					text := strings.TrimSpace(blk.Text)
					if text == "" {
						continue
					}
					who := displayName(names, blk.Character)
					if p := strings.TrimSpace(blk.Parenthetical); p != "" {
						who += "（" + strings.TrimPrefix(strings.TrimSuffix(p, ")"), "(") + "）"
					}
					writeParagraph(&b, who+"：“"+text+"”")
				case KindNote:
					if text := strings.TrimSpace(blk.Text); text != "" {
						writeParagraph(&b, "*注："+text+"*")
					}
				}
			}
		}
	}
	return finishText(b.String())
}

func exportStoryboard(doc *Document) string {
	var b strings.Builder
	names := characterNames(doc)
	if name := strings.TrimSpace(doc.Name); name != "" {
		fmt.Fprintf(&b, "# %s\n", name)
	}
	for si := range doc.Scenes {
		sc := &doc.Scenes[si]
		writeBlockSep(&b)
		fmt.Fprintf(&b, "## %s · %s\n", sc.ID, scriptHeading(sc))
		meta := make([]string, 0, 3)
		if pov := strings.TrimSpace(sc.POV); pov != "" {
			meta = append(meta, "POV: "+pov)
		}
		if st := strings.TrimSpace(sc.StoryTime); st != "" {
			meta = append(meta, "故事时间: "+st)
		}
		if len(meta) > 0 {
			fmt.Fprintf(&b, "\n%s\n", strings.Join(meta, " · "))
		}
		for bi := range sc.Beats {
			beat := &sc.Beats[bi]
			writeBlockSep(&b)
			title := beat.ID
			if role := strings.TrimSpace(beat.Role); role != "" {
				title += " · " + role
			}
			fmt.Fprintf(&b, "### %s\n", title)
			if summary := strings.TrimSpace(beat.Summary); summary != "" {
				fmt.Fprintf(&b, "\n%s\n", summary)
			}
			for ki := range beat.Blocks {
				blk := &beat.Blocks[ki]
				line := ""
				switch blk.Kind {
				case KindShot:
					metaParts := []string{}
					if blk.Shot != nil {
						if f := strings.TrimSpace(blk.Shot.Framing); f != "" {
							metaParts = append(metaParts, f)
						}
						if m := strings.TrimSpace(blk.Shot.Movement); m != "" {
							metaParts = append(metaParts, m)
						}
						if blk.Shot.Duration > 0 {
							metaParts = append(metaParts, fmt.Sprintf("%.1fs", blk.Shot.Duration))
						}
						if r := strings.TrimSpace(blk.Shot.Ref); r != "" {
							metaParts = append(metaParts, "ref "+r)
						}
					}
					line = fmt.Sprintf("- **%s**", blk.ID)
					if len(metaParts) > 0 {
						line += " · " + strings.Join(metaParts, " / ")
					}
					if text := strings.TrimSpace(blk.Text); text != "" {
						line += " — " + strings.ReplaceAll(text, "\n", " ")
					}
				case KindDialogue:
					line = fmt.Sprintf("- 对白 **%s**：%s", displayName(names, blk.Character), strings.ReplaceAll(strings.TrimSpace(blk.Text), "\n", " "))
				case KindAction:
					line = "- 动作：" + strings.ReplaceAll(strings.TrimSpace(blk.Text), "\n", " ")
				case KindProse:
					line = "- 叙述：" + strings.ReplaceAll(strings.TrimSpace(blk.Text), "\n", " ")
				case KindTransition:
					line = "- 转场：" + strings.ReplaceAll(strings.TrimSpace(blk.Text), "\n", " ")
				case KindNote:
					line = "- 注：" + strings.ReplaceAll(strings.TrimSpace(blk.Text), "\n", " ")
				}
				if strings.TrimSpace(line) != "" && line != "- ** " {
					writeBlockSep(&b)
					b.WriteString(line)
					b.WriteString("\n")
				}
			}
		}
	}
	return finishText(b.String())
}

func finishText(s string) string {
	s = strings.TrimRight(s, " \t\n")
	if s == "" {
		return ""
	}
	return s + "\n"
}

// SceneHeading renders the screenplay scene heading ("INT. 茶楼 - NIGHT") from
// a scene's fields.
func SceneHeading(sc Scene) string { return scriptHeading(&sc) }
