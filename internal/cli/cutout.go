package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/matting"
	"github.com/vivat-ai/vivat/internal/pathx"
)

const cutoutUsage = `usage:
  vivat image cutout <ref> [--provider <p> --model <m>] [--out <file>] [--save] [--timeout 5m] [--json]
  vivat cutout <ref> ...                (alias of vivat image cutout)
  vivat cutout config [provider=<p> model=<m>]   Show/set the online cutout provider/model

Online cutout resolves a configured processing provider with action "cutout"
(for example vivat-api-toolkit-cutout). For solid-color backgrounds, use the
timeline chroma key effect instead (set_effect key).`

func cmdCutout(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, cutoutUsage)
		return ExitUsage
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "config":
		return cutoutConfig(e, args[1:])
	case "install", "add", "models", "remove", "rm":
		fmt.Fprintln(e.err, "local cutout models were removed; use online cutout (`vivat image cutout <ref>` / `--action cutout`) or timeline chroma key for solid backgrounds")
		return ExitUsage
	case "help", "-h", "--help":
		fmt.Fprintln(e.out, cutoutUsage)
		return ExitOK
	default:
		return cutoutRun(e, args)
	}
}

func cutoutRun(e *env, args []string) int {
	fs := newFlagSet("cutout")
	engine := fs.String("engine", "", "compatibility flag: online | auto (local engine removed)")
	provider := fs.String("provider", "", "online provider instance")
	model := fs.String("model", "", "online model id")
	outPath := fs.String("out", "", "write the cutout PNG to this file only (not added to the asset library)")
	save := fs.Bool("save", false, "store the cutout PNG in the asset library (default: scratch file under $VIVAT_HOME/tmp)")
	timeout := fs.Duration("timeout", 0, "timeout for one cutout run (default 5m)")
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
	eng := strings.ToLower(strings.TrimSpace(*engine))
	if eng == "local" {
		fmt.Fprintln(e.err, "local cutout was removed; use online cutout or timeline chroma key")
		return ExitUsage
	}
	if eng != "" && eng != "auto" && eng != "online" {
		fmt.Fprintf(e.err, "unknown cutout engine %q (local removed; use online)\n", eng)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	outTarget := ""
	if strings.TrimSpace(*outPath) != "" {
		outTarget = pathx.Normalize(strings.TrimSpace(*outPath))
		if abs, aerr := pathx.Abs(outTarget); aerr == nil {
			outTarget = abs
		}
	}
	res, cerr := matting.Cutout(context.Background(), cfg, rest[0], matting.Options{
		Provider: strings.TrimSpace(*provider),
		Model:    strings.TrimSpace(*model),
		Timeout:  *timeout,
		Save:     *save,
		OutPath:  outTarget,
	})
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
			"ok": true, "engine": res.Engine, "model": res.Model, "provider": res.Provider,
			"path": res.Path, "mime": res.Mime, "width": res.Width, "height": res.Height, "bytes": res.Bytes,
			"saved": res.Asset.ID != "", "scratch": res.Asset.ID == "" && outTarget == "", "out": *outPath,
		}
		if res.Asset.ID != "" {
			payload["asset"] = res.Asset
		}
		_ = writeJSON(e.out, "vivat.cli-cutout@1", payload)
		return ExitOK
	}
	label := res.Provider + "/" + res.Model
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
			case "provider":
				cfg.Cutout.Provider = value
			case "model":
				cfg.Cutout.Model = value
			default:
				fmt.Fprintf(e.err, "unknown cutout config key %q (provider, model)\n", key)
				return ExitUsage
			}
		}
		if err := config.Save(cfg); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	if asJSON {
		payload := map[string]any{"configured": cfg.Cutout}
		_ = writeJSON(e.out, "vivat.cli-cutout-config@1", payload)
		return ExitOK
	}
	provider, model := "", ""
	if cfg.Cutout != nil {
		provider, model = cfg.Cutout.Provider, cfg.Cutout.Model
	}
	if provider == "" {
		provider = "<action cutout>"
	}
	if model == "" {
		model = "<resolved>"
	}
	fmt.Fprintf(e.out, "cutout: provider=%s model=%s\n", provider, model)
	return ExitOK
}
