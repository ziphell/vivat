package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
)

const embedUsage = `usage:
  vivat embed install [embeddinggemma-2-q4] [--json]   Download the built-in local embedding model (EmbeddingGemma 2 q4 text+vision, ~301 MiB) and the onnxruntime-web WebGPU runtime (~27 MiB) into $VIVAT_HOME/models/embed
                                                       Sources: huggingface.co → hf-mirror.com → aifasthub.com → dl.vivat-ai.com (last); runtime from jsDelivr → dl.vivat-ai.com
  vivat embed status [--json]                          Show the local embedding model and runtime install state
  vivat embed remove [embeddinggemma-2-q4] [--json]    Remove the installed local embedding model
  vivat embed help

The embedding model needs WebGPU in the render host (the q4 ONNX graph cannot run on the WASM EP).
Audio encoder is NOT part of this model (backup repo: ziphell/embeddinggemma-2-onnx-q4-audio).`

func cmdEmbed(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install", "add":
		return embedInstall(e, args[1:])
	case "status", "models", "list", "ls":
		return embedStatus(e, args[1:])
	case "remove", "rm":
		return embedRemove(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, embedUsage)
		return ExitOK
	default:
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
}

func embedInstall(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, embedUsage)
		return ExitUsage
	}
	modelID := embed.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	home := config.Home()
	lastLine := ""
	progress := func(label string, done, total int64) {
		if asJSON {
			return
		}
		line := fmt.Sprintf("downloading %s", label)
		if total > 0 {
			line = fmt.Sprintf("downloading %s  %d/%d MiB (%d%%)", label, done>>20, total>>20, done*100/total)
		}
		if line != lastLine {
			fmt.Fprintf(e.out, "\r%s", line)
			lastLine = line
		}
	}
	spec, ierr := embed.InstallModel(context.Background(), home, modelID, progress)
	if !asJSON && lastLine != "" {
		fmt.Fprintln(e.out)
	}
	if ierr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed-install@1", map[string]any{"ok": false, "error": ierr.Error()})
		} else {
			fmt.Fprintln(e.err, ierr)
		}
		return ExitError
	}
	dir := embed.ModelDir(home, spec.ID)
	if asJSON {
		files := make([]map[string]any, 0, len(spec.Files))
		for _, f := range spec.Files {
			files = append(files, map[string]any{"name": f.Name, "bytes": f.Bytes, "sha256": f.SHA256})
		}
		_ = writeJSON(e.out, "vivat.cli-embed-install@1", map[string]any{
			"ok": true, "model": spec.ID, "path": dir, "bytes": spec.TotalBytes, "files": files,
			"license": spec.License, "dimNative": spec.DimNative, "dimDefault": spec.DimDefault, "maxTokens": spec.MaxTokens,
			"runtimeDir": embed.RuntimeDir(home), "runtimeVersion": embed.RuntimeVersion,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed local embedding model %s (%d MiB, %s) at %s\n", spec.ID, spec.TotalBytes>>20, spec.License, dir)
	fmt.Fprintf(e.out, "dims: %d native / %d default (MRL); context: %d tokens\n", spec.DimNative, spec.DimDefault, spec.MaxTokens)
	fmt.Fprintf(e.out, "runtime: onnxruntime-web %s WebGPU at %s\n", embed.RuntimeVersion, embed.RuntimeDir(home))
	return ExitOK
}

func embedStatus(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	models := embed.Status(home)
	runtimeOK := embed.RuntimeInstalled(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-embed-status@1", map[string]any{
			"models": models, "dir": embed.Dir(home), "runtimeInstalled": runtimeOK, "runtimeDir": embed.RuntimeDir(home),
			"default": embed.DefaultModel, "available": embed.ModelInstalled(home, embed.DefaultModel) && runtimeOK,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "local embedding models (%s)  runtime=%v\n", embed.Dir(home), runtimeOK)
	for _, m := range models {
		state := "not installed"
		if m.Installed {
			state = "installed"
		} else if len(embed.MissingFiles(home, m.ID)) < len(m.Files) {
			state = "incomplete"
		}
		fmt.Fprintf(e.out, "  %-24s %-13s %6d MiB  dim=%d/%d  license=%s\n", m.ID, state, m.Size>>20, m.DimNative, m.DimDefault, m.License)
		fmt.Fprintf(e.out, "                           %s\n", m.Description)
		if !m.Installed {
			fmt.Fprintf(e.out, "                           missing: %s — run `vivat embed install`\n", strings.Join(embed.MissingFiles(home, m.ID), ", "))
		}
	}
	return ExitOK
}

func embedRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat embed remove [embeddinggemma-2-q4] [--json]")
		return ExitUsage
	}
	modelID := embed.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	if err := embed.RemoveModel(config.Home(), modelID); err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-embed-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-embed-remove@1", map[string]any{"ok": true, "removed": modelID})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed local embedding model %s\n", modelID)
	return ExitOK
}
