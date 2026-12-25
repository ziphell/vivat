package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/asr"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/renderhost"
)

func init() {
	// Route local ASR transcriptions (gen.Run → local provider) through the
	// warm render daemon; gen itself cannot import renderhost (import cycle).
	asr.DaemonRunner = func(ctx context.Context, ref string, opts asr.Options) (*asr.Result, bool, error) {
		return renderhost.TryASRTranscribe(ctx, ref, opts)
	}
}

const asrUsage = `usage:
  vivat asr install [sensevoice-small] [--json]   Download the built-in local ASR model (SenseVoice-Small int8 + Silero VAD, 228 MiB) and the onnxruntime-web WASM runtime into $VIVAT_HOME/models/asr
                                                  Sources: huggingface.co → hf-mirror.com → aifasthub.com → dl.vivat-ai.com (last); HF_ENDPOINT overrides
  vivat asr status [--json]                       Show the local ASR model and runtime install state
  vivat asr remove [sensevoice-small] [--json]    Remove the installed local ASR model
  vivat asr help

Once installed, local SenseVoice is the default transcription model (vivat gen transcription, vivat understand --mode transcript).
Switch to a cloud ASR by setting models.defaults.transcription (e.g. "provider://model"); explicit --provider/--model also wins.
Languages: auto | zh | en | ja | ko | yue (--language on gen transcription).`

func cmdASR(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, asrUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install", "add":
		return asrInstall(e, args[1:])
	case "status", "models", "list", "ls":
		return asrStatus(e, args[1:])
	case "remove", "rm":
		return asrRemove(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, asrUsage)
		return ExitOK
	default:
		fmt.Fprintln(e.err, asrUsage)
		return ExitUsage
	}
}

func asrInstall(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, asrUsage)
		return ExitUsage
	}
	modelID := asr.DefaultModel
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
	spec, ierr := asr.InstallModel(context.Background(), home, modelID, progress)
	if !asJSON && lastLine != "" {
		fmt.Fprintln(e.out)
	}
	if ierr != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asr-install@1", map[string]any{"ok": false, "error": ierr.Error()})
		} else {
			fmt.Fprintln(e.err, ierr)
		}
		return ExitError
	}
	dir := asr.ModelDir(home, spec.ID)
	files := make([]map[string]any, 0, len(spec.Files))
	var total int64
	for _, f := range spec.Files {
		total += f.Bytes
		files = append(files, map[string]any{"name": f.Name, "bytes": f.Bytes, "sha256": f.SHA256})
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-asr-install@1", map[string]any{
			"ok": true, "model": spec.ID, "path": dir, "bytes": total, "files": files,
			"license": spec.License, "runtimeDir": asr.RuntimeDir(home), "runtimeVersion": asr.RuntimeVersion,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed local ASR model %s (%d MiB, %s) at %s\n", spec.ID, total>>20, spec.License, dir)
	fmt.Fprintf(e.out, "runtime: onnxruntime-web %s WASM at %s\n", asr.RuntimeVersion, asr.RuntimeDir(home))
	fmt.Fprintf(e.out, "default transcription model is now local/%s (switch with models.defaults.transcription)\n", spec.ID)
	return ExitOK
}

func asrStatus(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	models := asr.Status(home)
	runtimeOK := asr.RuntimeInstalled(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-asr-status@1", map[string]any{
			"models": models, "dir": asr.Dir(home), "runtimeInstalled": runtimeOK, "runtimeDir": asr.RuntimeDir(home),
			"default": asr.DefaultModel, "available": asr.ModelInstalled(home, asr.DefaultModel) && runtimeOK,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "local ASR models (%s)  runtime=%v\n", asr.Dir(home), runtimeOK)
	for _, m := range models {
		state := "not installed"
		if m.Installed {
			state = "installed"
		} else if len(asr.MissingFiles(home, m.ID)) < len(m.Files) {
			state = "incomplete"
		}
		fmt.Fprintf(e.out, "  %-16s %-13s %6d MiB  license=%s\n", m.ID, state, m.Size>>20, m.License)
		fmt.Fprintf(e.out, "                   %s\n", m.Description)
		if !m.Installed {
			fmt.Fprintf(e.out, "                   missing: %s — run `vivat asr install`\n", strings.Join(asr.MissingFiles(home, m.ID), ", "))
		}
	}
	return ExitOK
}

func asrRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) > 1 {
		fmt.Fprintln(e.err, "usage: vivat asr remove [sensevoice-small] [--json]")
		return ExitUsage
	}
	modelID := asr.DefaultModel
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	if err := asr.RemoveModel(config.Home(), modelID); err != nil {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-asr-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-asr-remove@1", map[string]any{"ok": true, "removed": modelID})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed local ASR model %s\n", modelID)
	return ExitOK
}
