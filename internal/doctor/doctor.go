// Package doctor runs vivat's local environment checks.
package doctor

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/ocr"
	"github.com/vivat-ai/vivat/internal/onboard"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/renderhost"
	"github.com/vivat-ai/vivat/internal/version"
	"github.com/vivat-ai/vivat/internal/vindex"
)

// Check is one diagnostic result.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail"`
}

// RunChecks runs all environment checks.
func RunChecks() []Check {
	checks := []Check{{Name: "version", Status: "ok", Detail: version.Version}}

	home := config.Home()
	if err := os.MkdirAll(home, 0o700); err != nil {
		checks = append(checks, Check{Name: "home", Status: "fail", Detail: fmt.Sprintf("%s: %v", home, err)})
	} else if err := probeWritable(home); err != nil {
		checks = append(checks, Check{Name: "home", Status: "fail", Detail: fmt.Sprintf("%s: %v", home, err)})
	} else {
		checks = append(checks, Check{Name: "home", Status: "ok", Detail: home})
	}

	cfg, err := config.Load()
	switch {
	case err != nil:
		checks = append(checks, Check{Name: "config", Status: "fail", Detail: err.Error()})
	case len(cfg.Providers) == 0:
		checks = append(checks, Check{Name: "config", Status: "warn", Detail: config.Path() + " — no provider configured yet"})
	default:
		checks = append(checks, Check{Name: "config", Status: "ok", Detail: fmt.Sprintf("%s — %d provider(s)", config.Path(), len(cfg.Providers))})
	}

	plugins, providers, failures := loadManifests()
	if failures > 0 {
		checks = append(checks, Check{Name: "manifests", Status: "fail",
			Detail: fmt.Sprintf("%d plugins, %d failed to load", plugins, failures)})
	} else {
		checks = append(checks, Check{Name: "manifests", Status: "ok",
			Detail: fmt.Sprintf("%d bundled plugins, %d providers", plugins, providers)})
	}
	if shadowed, serr := manifests.Shadowed(); serr == nil && len(shadowed) > 0 {
		ids := make([]string, 0, len(shadowed))
		for _, m := range shadowed {
			ids = append(ids, m.ID)
		}
		checks = append(checks, Check{Name: "plugins", Status: "warn",
			Detail: fmt.Sprintf("%d runtime plugin(s) shadowed by bundled versions: %s — see `vivat plugin list` (use `--override-bundled` to force a local override)", len(shadowed), strings.Join(ids, ", "))})
	}

	catalogProviders := onboard.Providers(time.Now())
	if len(catalogProviders) == 0 {
		checks = append(checks, Check{Name: "catalog", Status: "fail", Detail: "no built-in provider template available"})
	} else {
		checks = append(checks, Check{Name: "catalog", Status: "ok",
			Detail: fmt.Sprintf("%d built-in provider template(s); models and prices are fetched online on connect", len(catalogProviders))})
	}

	if cfg != nil && len(cfg.Providers) > 0 {
		checks = append(checks, Check{Name: "providers", Status: "ok", Detail: fmt.Sprintf("%d configured", len(cfg.Providers))})
	}

	checks = append(checks, browserCheck())
	// Render daemon: report it and clean a stale sidecar (daemon gone).
	rh := renderhost.Inspect(true)
	checks = append(checks, Check{Name: "render-host", Status: "ok", Detail: rh.Detail})
	checks = append(checks, embeddingCheck(home))
	checks = append(checks, ocrCheck(home))

	return checks
}

// embeddingCheck reports the local embedding model/runtime and the explicit
// semantic index state (missing model is fine — the feature is opt-in).
func embeddingCheck(home string) Check {
	modelOK := embed.ModelInstalled(home, embed.DefaultModel)
	runtimeOK := embed.RuntimeInstalled(home)
	if !modelOK || !runtimeOK {
		detail := "local embedding model not installed (optional; semantic search needs `vivat embed install`; indexing is never automatic)"
		if modelOK && !runtimeOK {
			detail = "embedding model installed but onnxruntime-web runtime missing — run `vivat embed install`"
		}
		return Check{Name: "embedding", Status: "ok", Detail: detail}
	}
	idx, err := vindex.Inspect(home)
	if err != nil {
		return Check{Name: "embedding", Status: "warn", Detail: "model+runtime installed; index unreadable: " + err.Error()}
	}
	if !idx.Exists {
		return Check{Name: "embedding", Status: "ok", Detail: fmt.Sprintf("model+runtime installed; index not built yet (explicit: `vivat embed index`; %d item(s) waiting)", idx.Pending)}
	}
	detail := fmt.Sprintf("model+runtime installed; index %d records (dim %d)", idx.Records, idx.Dim)
	if idx.Pending > 0 || idx.Orphaned > 0 {
		detail += fmt.Sprintf(" — pending %d, orphaned %d; run `vivat embed index`", idx.Pending, idx.Orphaned)
	}
	return Check{Name: "embedding", Status: "ok", Detail: detail}
}

// ocrCheck reports the optional local PP-OCRv6 OCR model/runtime state.
func ocrCheck(home string) Check {
	modelOK := ocr.ModelInstalled(home, ocr.DefaultModel)
	runtimeOK := ocr.RuntimeInstalled(home)
	if !modelOK || !runtimeOK {
		detail := "local OCR model not installed (optional; `vivat ocr install` installs PP-OCRv6 small/tiny)"
		if modelOK && !runtimeOK {
			detail = "OCR model installed but onnxruntime-web runtime missing — run `vivat ocr install`"
		}
		return Check{Name: "ocr", Status: "ok", Detail: detail}
	}
	return Check{Name: "ocr", Status: "ok", Detail: fmt.Sprintf("model+runtime installed (default %s); OCR runs explicitly with `vivat ocr <media>`", ocr.DefaultModel)}
}

func browserCheck() Check {
	info := browser.Resolve()
	if info.Found {
		detail := fmt.Sprintf("%s (%s", info.Path, info.Source)
		if info.Version != "" {
			detail += ", " + info.Version
		}
		detail += ")"
		return Check{Name: "browser", Status: "ok", Detail: detail}
	}
	return Check{Name: "browser", Status: "warn", Detail: "no Chromium found — timeline/snapshot need one: set VIVAT_BROWSER_BIN or run `vivat browser install`"}
}

func loadManifests() (plugins, providers, failures int) {
	list, err := manifests.List()
	if err != nil {
		return 0, 0, 1
	}
	for _, m := range list {
		plugins++
		if m.Error != "" {
			failures++
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			failures++
			continue
		}
		providers += len(adapters)
	}
	return plugins, providers, failures
}

func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".doctor-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}
