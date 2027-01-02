package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/renderhost"
)

const cutoutUsage = `usage:
  vivat image cutout <ref> [--engine auto|local|online] [--local-model <id>] [--provider <p> --model <m>] [--out <file>] [--save] [--timeout 5m] [--contour [--contour-color #FFFFFF] [--contour-size 10]] [--crop-background] [--json]
  vivat cutout <ref> ...                (alias of vivat image cutout)
  vivat cutout install [<model>] [--json]   Download the local cutout model and required runtime into $VIVAT_HOME/models/matting (needs network; honors HF_ENDPOINT)
  vivat cutout models [--json]           List local cutout models and install state
  vivat cutout remove <model> [--json]   Remove an installed local cutout model
  vivat cutout config [key=value ...]    Show/set cutout config: engine=auto|local|online localModel=<id> provider=<p> model=<m>

Local cutout runs offline on a 512x512 square canvas (the whole image is resized into
the square, ~2GB peak memory, one image at a time, requires an installed local model
and browser runtime). Use an online cutout provider for images above ~512px,
extreme-aspect images or final-quality output; for solid-color backgrounds use the
timeline chroma key effect (set_effect key).`

func cmdCutout(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, cutoutUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "install", "add":
		return cutoutInstall(e, args[1:])
	case "models", "list", "ls", "status":
		return cutoutModels(e, args[1:])
	case "remove", "rm":
		return cutoutRemove(e, args[1:])
	case "config":
		return cutoutConfig(e, args[1:])
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, cutoutUsage)
		return ExitOK
	default:
		return cutoutRun(e, args)
	}
}

func cutoutRun(e *env, args []string) int {
	fs := newFlagSet("cutout")
	engine := fs.String("engine", "", "engine: auto | local | online (default from config, else auto)")
	localModel := fs.String("local-model", "", "local model to use (birefnet-lite mix; default: config or installed)")
	provider := fs.String("provider", "", "online provider instance for --engine online")
	model := fs.String("model", "", "online model id for --engine online")
	outPath := fs.String("out", "", "write the cutout PNG to this file only (not added to the asset library)")
	save := fs.Bool("save", false, "store the cutout PNG in the asset library (default: scratch file under $VIVAT_HOME/tmp)")
	timeout := fs.Duration("timeout", 0, "timeout for one cutout run (default 5m)")
	contour := fs.Bool("contour", false, "draw a solid outline around the subject (local engine)")
	contourColor := fs.String("contour-color", "", "outline color #RRGGBB (default #FFFFFF)")
	contourSize := fs.Int("contour-size", 0, "outline width in px 1-100 (default 10)")
	cropBackground := fs.Bool("crop-background", false, "crop output to the subject's alpha bounding box (local engine)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, cutoutUsage)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	// The render host (system Chromium) is only needed when a local model runs;
	// an unavailable browser is left to CutoutLocal to report for local calls.
	// Local cutouts go through the warm render daemon when it is available: the
	// daemon owns the browser and the single-concurrency cutout queue, so the
	// CLI just waits for the result (transparent queueing). If the daemon is
	// disabled or unreachable we fall back to an in-process browser with the
	// same queue semantics.
	outTarget := ""
	if strings.TrimSpace(*outPath) != "" {
		outTarget = pathx.Normalize(strings.TrimSpace(*outPath))
		if abs, aerr := pathx.Abs(outTarget); aerr == nil {
			outTarget = abs
		}
	}
	opts := matting.Options{
		Engine:         strings.TrimSpace(*engine),
		LocalModel:     strings.TrimSpace(*localModel),
		Provider:       strings.TrimSpace(*provider),
		Model:          strings.TrimSpace(*model),
		Timeout:        *timeout,
		Contour:        *contour,
		ContourColor:   strings.TrimSpace(*contourColor),
		ContourSize:    *contourSize,
		CropBackground: *cropBackground,
		Save:           *save,
		OutPath:        outTarget,
	}
	ctx := context.Background()
	var res *matting.Result
	var cerr error
	if matting.UsesLocal(cfg, opts) {
		if out, handled, derr := renderhost.TryCutoutLocal(ctx, rest[0], opts); handled {
			res, cerr = out, derr
		}
	}
	if res == nil && cerr == nil {
		host, herr := render.New()
		if herr == nil {
			defer host.Close()
		} else {
			host = nil
		}
		res, cerr = matting.Cutout(ctx, host, cfg, rest[0], opts)
	}
	if cerr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-cutout@1", map[string]any{"ok": false, "error": cerr.Error()})
		} else {
			fmt.Fprintln(e.err, cerr)
		}
		return ExitError
	}
	if *asJSON {
		payload := map[string]any{
			"ok": true, "engine": res.Engine, "model": res.Model, "provider": res.Provider, "kind": res.Kind,
			"path": res.Path, "mime": res.Mime, "width": res.Width, "height": res.Height, "bytes": res.Bytes,
			"saved": res.Asset.ID != "", "scratch": res.Asset.ID == "" && outTarget == "", "out": *outPath,
			"inputWidth": res.InputWidth, "inputHeight": res.InputHeight,
			"inferMs": res.InferMs, "sessionMs": res.SessionMs, "loadMs": res.LoadMs, "totalMs": res.TotalMs, "queuedMs": res.QueuedMs,
		}
		if res.Asset.ID != "" {
			payload["asset"] = res.Asset
		}
		_ = writeJSON(e.out, "vivat.cli-cutout@1", payload)
		return ExitOK
	}
	label := res.Model
	if res.Engine == "online" {
		label = res.Provider + "/" + res.Model
	}
	if res.Asset.ID != "" {
		fmt.Fprintf(e.out, "%s  cutout  %dx%d  %s  %d bytes  engine=%s model=%s\n", res.Asset.ID, res.Width, res.Height, res.Mime, res.Bytes, res.Engine, label)
	} else {
		fmt.Fprintf(e.out, "cutout  %dx%d  %s  %d bytes  engine=%s model=%s\n", res.Width, res.Height, res.Mime, res.Bytes, res.Engine, label)
	}
	fmt.Fprintf(e.out, "path: %s\n", res.Path)
	if res.Asset.ID == "" {
		if outTarget != "" {
			fmt.Fprintln(e.out, "file only — not in the asset library (--save also stores it)")
		} else {
			fmt.Fprintln(e.out, "scratch file — not in the asset library (--save stores it; --out picks a path; `vivat asset add <file>` promotes it)")
		}
	}
	return ExitOK
}

func cutoutInstall(e *env, args []string) int {
	fs := newFlagSet("cutout install")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) > 1 {
		fmt.Fprintln(e.err, cutoutUsage)
		return ExitUsage
	}
	modelID := "birefnet-lite"
	if len(rest) == 1 {
		modelID = strings.TrimSpace(rest[0])
	}
	home := config.Home()
	lastLine := ""
	progress := func(label string, done, total int64) {
		if *asJSON {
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
	spec, ierr := matting.InstallModel(context.Background(), home, modelID, progress)
	if !*asJSON && lastLine != "" {
		fmt.Fprintln(e.out)
	}
	if ierr != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-cutout-install@1", map[string]any{"ok": false, "error": ierr.Error()})
		} else {
			fmt.Fprintln(e.err, ierr)
		}
		return ExitError
	}
	path, _ := matting.ModelPath(home, spec.ID)
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-cutout-install@1", map[string]any{
			"ok": true, "model": spec.ID, "path": path, "bytes": spec.Bytes,
			"license": spec.License, "inputSize": spec.InputSize,
			"runtimeDir": matting.RuntimeDir(home), "runtimeVersion": matting.RuntimeVersion,
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "installed local cutout model %s (%d MiB, %s) at %s\n", spec.ID, spec.Bytes>>20, spec.License, path)
	fmt.Fprintf(e.out, "runtime: onnxruntime-web %s WASM at %s\n", matting.RuntimeVersion, matting.RuntimeDir(home))
	return ExitOK
}

func cutoutModels(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	home := config.Home()
	models := matting.Status(home)
	runtimeOK := matting.RuntimeInstalled(home)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-cutout-models@1", map[string]any{
			"models": models, "dir": matting.Dir(home),
			"runtimeInstalled": runtimeOK, "runtimeDir": matting.RuntimeDir(home),
		})
		return ExitOK
	}
	fmt.Fprintf(e.out, "local cutout models (%s)  runtime=%v\n", matting.Dir(home), runtimeOK)
	for _, m := range models {
		state := "not installed"
		if m.Installed {
			state = "installed"
		} else if m.SizeOk {
			state = "corrupt (size mismatch)"
		}
		fmt.Fprintf(e.out, "  %-14s %-14s %6d MiB  input=%d  license=%s  quality=%s\n", m.ID, state, m.Bytes>>20, m.InputSize, m.License, m.Quality)
		fmt.Fprintf(e.out, "                 %s\n", m.Description)
	}
	return ExitOK
}

func cutoutRemove(e *env, args []string) int {
	fs := newFlagSet("cutout remove")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil || len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat cutout remove <model> [--json]")
		return ExitUsage
	}
	if err := matting.RemoveModel(config.Home(), strings.TrimSpace(rest[0])); err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-cutout-remove@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-cutout-remove@1", map[string]any{"ok": true, "removed": strings.TrimSpace(rest[0])})
		return ExitOK
	}
	fmt.Fprintf(e.out, "removed local cutout model %s\n", strings.TrimSpace(rest[0]))
	return ExitOK
}

func cutoutConfig(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if cfg.Cutout == nil {
		cfg.Cutout = &config.CutoutConfig{}
	}
	if len(rest) > 0 {
		for _, kv := range rest {
			key, value, ok := strings.Cut(kv, "=")
			if !ok {
				fmt.Fprintf(e.err, "invalid setting %q (want key=value)\n", kv)
				return ExitUsage
			}
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			switch key {
			case "engine":
				value = strings.ToLower(value)
				if value != "auto" && value != "local" && value != "online" {
					fmt.Fprintln(e.err, "engine must be auto | local | online")
					return ExitUsage
				}
				cfg.Cutout.Engine = value
			case "localmodel", "local_model", "local-model":
				if value != "" {
					spec, found := matting.LookupModel(value)
					if !found {
						fmt.Fprintf(e.err, "unknown local cutout model %q (available: %s)\n", value, matting.ModelIDs())
						return ExitUsage
					}
					value = spec.ID
				}
				cfg.Cutout.LocalModel = value
			case "provider":
				cfg.Cutout.Provider = value
			case "model":
				cfg.Cutout.Model = value
			default:
				fmt.Fprintf(e.err, "unknown cutout config key %q (engine, localModel, provider, model)\n", key)
				return ExitUsage
			}
		}
		if err := config.Save(cfg); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	showCutoutConfig(e, cfg, asJSON)
	return ExitOK
}

func showCutoutConfig(e *env, cfg *config.Config, asJSON bool) {
	home := config.Home()
	c := cfg.Cutout
	engine := matting.EffectiveEngine(cfg, matting.Options{})
	installed := []string{}
	for _, st := range matting.Status(home) {
		if st.Installed {
			installed = append(installed, st.ID)
		}
	}
	selected := ""
	if spec, serr := matting.SelectLocalModel(cfg, "", home); serr == nil {
		selected = spec.ID
	}
	if asJSON {
		payload := map[string]any{
			"engine": engine, "installedModels": installed, "selectedLocalModel": selected,
			"runtimeInstalled": matting.RuntimeInstalled(home), "dir": matting.Dir(home),
		}
		if c != nil {
			payload["configured"] = c
		}
		_ = writeJSON(e.out, "vivat.cli-cutout-config@1", payload)
		return
	}
	localModel := ""
	provider, model := "", ""
	if c != nil {
		localModel, provider, model = c.LocalModel, c.Provider, c.Model
	}
	fmt.Fprintf(e.out, "cutout engine: %s\n", engine)
	fmt.Fprintf(e.out, "localModel: %s (selected: %s)\n", defaultText(localModel, "<best installed>"), defaultText(selected, "<none installed>"))
	fmt.Fprintf(e.out, "online: provider=%s model=%s\n", defaultText(provider, "<action cutout>"), defaultText(model, "<resolved>"))
	fmt.Fprintf(e.out, "installed local models: %s\n", defaultText(strings.Join(installed, ", "), "<none>"))
}

func defaultText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
