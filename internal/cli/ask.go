package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/ask"
	"github.com/vivat-ai/vivat/internal/surface"
)

func cmdAsk(e *env, args []string) int {
	fs := newFlagSet("ask")
	prompt := fs.String("prompt", "", "prompt for the secondary model")
	system := fs.String("system", "", "system instructions (fixed per thread)")
	thread := fs.String("thread", "", "earlier answer handle to continue / branch from")
	provider := fs.String("provider", "", "text provider (default: models.defaults.text)")
	model := fs.String("model", "", "text model id, <provider>://<model> (or <provider>/<model>)")
	timeout := fs.Duration("timeout", 0, "overall timeout (default 30m), e.g. 10m")
	asJSON := fs.Bool("json", false, "JSON output")
	quiet := fs.Bool("quiet", false, "print only the answer text (for scripts)")
	var images, files stringList
	fs.Var(&images, "image", "image attachment: asset:<id> or local path (repeatable)")
	fs.Var(&files, "file", "text file attachment path (repeatable)")
	trailingJSON := false
	filtered := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--json" {
			trailingJSON = true
			continue
		}
		filtered = append(filtered, a)
	}
	rest, err := parseWithLeadingPositional(fs, filtered)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if trailingJSON {
		*asJSON = true
	}
	p := strings.TrimSpace(*prompt)
	if p == "" && len(rest) > 0 {
		p = strings.Join(rest, " ")
	}
	if p == "" {
		fmt.Fprintln(e.err, "usage: vivat ask <prompt...> [--thread <handle>] [--image ref]... [--file path]... [--system ...] [--provider p --model m] [--json]")
		return ExitUsage
	}
	for _, a := range rest {
		if strings.HasPrefix(a, "--") {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
	}
	cfg, cerr := surface.Load()
	if cerr != nil {
		fmt.Fprintln(e.err, cerr)
		return ExitError
	}
	fileSpecs := make([]ask.FileSpec, 0, len(files))
	for _, f := range files {
		fileSpecs = append(fileSpecs, ask.FileSpec{Path: f})
	}
	res, aerr := ask.Run(context.Background(), cfg, ask.Options{
		Prompt: p, System: *system, Thread: strings.TrimSpace(*thread),
		Provider: *provider, Model: *model, Images: []string(images), Files: fileSpecs,
		Timeout: *timeout, Progress: func(stage string) {
			if !*asJSON && !*quiet {
				fmt.Fprintln(e.err, "[ask]", stage)
			}
		},
	})
	if aerr != nil {
		if *asJSON {
			payload := map[string]any{"ok": false, "error": aerr.Error()}
			if res != nil {
				payload["text"] = res.Text
				payload["facts"] = res.Facts
				payload["job"] = res.Job
			}
			_ = writeJSON(e.out, "vivat.cli-ask@1", payload)
		} else {
			fmt.Fprintln(e.err, "error:", aerr)
		}
		return ExitError
	}
	if *quiet {
		if res.Text != "" {
			fmt.Fprintln(e.out, res.Text)
		}
		return ExitOK
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "text": res.Text, "facts": res.Facts,
			"provider": res.Provider, "model": res.Model, "assets": res.Assets,
		}
		if res.Reused {
			payload["reused"] = true
		}
		if len(res.ReusedAssets) > 0 {
			payload["reusedAssets"] = res.ReusedAssets
		}
		if res.Thread != "" {
			payload["thread"] = res.Thread
		}
		if res.ParentThread != "" {
			payload["parentThread"] = res.ParentThread
		}
		if res.Job != nil {
			payload["job"] = res.Job
		}
		if len(res.Usage) > 0 {
			payload["usage"] = res.Usage
		}
		_ = writeJSON(e.out, "vivat.cli-ask@1", payload)
		return ExitOK
	}
	if res.Text != "" {
		fmt.Fprintln(e.out, res.Text)
	}
	if res.Facts != "" {
		fmt.Fprintf(e.out, "\n— %s.\n", res.Facts)
	}
	if res.Thread != "" {
		fmt.Fprintf(e.out, "— thread %s\n", res.Thread)
	}
	return ExitOK
}
