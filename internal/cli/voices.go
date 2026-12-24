package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/vivat-ai/vivat/internal/voices"
)

// cmdVoices lists the embedded preset voice catalogs (Doubao TTS 2.0 / 3.0).
//
//	vivat voices [list] [--family tts-2.0|tts-3.0] [--search <text>] [--json]
func cmdVoices(e *env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "list", "ls":
			args = args[1:]
		case "families", "family":
			return cmdVoiceFamilies(e, args[1:])
		case "-h", "--help", "help":
			printVoicesHelp(e.out)
			return ExitOK
		}
	}
	fs := newFlagSet("voices list")
	family := fs.String("family", "", "voice family: tts-2.0 | tts-3.0 (aliases: 2.0, 3.0, seed-audio-1.5)")
	search := fs.String("search", "", "case-insensitive substring over id, name, hint, scene, language and tags")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		printVoicesHelp(e.err)
		return ExitUsage
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(e.err, "unexpected positional arguments: %s\n", strings.Join(fs.Args(), " "))
		return ExitUsage
	}
	families, err := voices.Filter(*family, *search)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-voices@1", map[string]any{"families": families})
		return ExitOK
	}
	for _, fam := range families {
		fmt.Fprintf(e.out, "%s — %s (%d voices)\n", fam.ID, fam.Label, fam.Count)
		if fam.Notes != "" {
			fmt.Fprintf(e.out, "  %s\n", fam.Notes)
		}
		fmt.Fprintf(e.out, "  source: %s\n", fam.Source)
		for _, v := range fam.Voices {
			line := fmt.Sprintf("  %-52s %-26s %s", v.ID, v.Name, v.Hint)
			if len(v.Tags) > 0 {
				line += "  [" + strings.Join(v.Tags, ",") + "]"
			}
			fmt.Fprintln(e.out, strings.TrimRight(line, " "))
		}
		fmt.Fprintln(e.out)
	}
	return ExitOK
}

func cmdVoiceFamilies(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	families, err := voices.All()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		list := make([]map[string]any, 0, len(families))
		for _, fam := range families {
			list = append(list, map[string]any{
				"id": fam.ID, "label": fam.Label, "count": fam.Count, "source": fam.Source, "updated": fam.Updated,
			})
		}
		_ = writeJSON(e.out, "vivat.cli-voices-families@1", map[string]any{"families": list})
		return ExitOK
	}
	for _, fam := range families {
		fmt.Fprintf(e.out, "%s\t%d\t%s\n", fam.ID, fam.Count, fam.Label)
	}
	return ExitOK
}

func printVoicesHelp(w io.Writer) {
	fmt.Fprint(w, `usage: vivat voices [list] [--family tts-2.0|tts-3.0] [--search <text>] [--json]
       vivat voices families [--json]

Lists the embedded preset Doubao voice ids.
  tts-2.0  seed-tts-2.0 (doubao-voice-tts-2-0 / -async, extra.audioVoice=...) and the
           Seed Audio 1.5 speaker://<id> presets (--opt volcengine-ark-audio.voice=<id>)
  tts-3.0  doubao-seed-tts-3.0 (doubao-voice-tts-3-0, --extra audioVoice=<id>)
Aliases: 2.0, 3.0, seed-tts-2.0, seed-tts-3.0, seed-audio-1.5. Cloned/custom voice ids are
accepted by the protocols too and are not listed here.
`)
}
