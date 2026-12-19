package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/providercatalog"
	"github.com/vivat-ai/vivat/internal/version"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail"`
}

func cmdDoctor(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	checks := runDoctorChecks()
	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}
	if asJSON {
		if err := writeJSON(e.out, "vivat.cli-doctor@1", map[string]any{
			"ok":     ok,
			"checks": checks,
		}); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	} else {
		for _, c := range checks {
			fmt.Fprintf(e.out, "[%s] %s: %s\n", c.Status, c.Name, c.Detail)
		}
	}
	if !ok {
		return ExitError
	}
	return ExitOK
}

func runDoctorChecks() []doctorCheck {
	checks := []doctorCheck{
		{Name: "version", Status: "ok", Detail: version.Version},
	}
	// home directory writable
	home := config.Home()
	if err := os.MkdirAll(home, 0o700); err != nil {
		checks = append(checks, doctorCheck{Name: "home", Status: "fail", Detail: fmt.Sprintf("%s: %v", home, err)})
	} else if err := probeWritable(home); err != nil {
		checks = append(checks, doctorCheck{Name: "home", Status: "fail", Detail: fmt.Sprintf("%s: %v", home, err)})
	} else {
		checks = append(checks, doctorCheck{Name: "home", Status: "ok", Detail: home})
	}
	// config
	cfg, err := config.Load()
	switch {
	case err != nil:
		checks = append(checks, doctorCheck{Name: "config", Status: "fail", Detail: err.Error()})
	case len(cfg.Providers) == 0:
		checks = append(checks, doctorCheck{Name: "config", Status: "warn", Detail: config.Path() + " — no provider configured yet"})
	default:
		checks = append(checks, doctorCheck{Name: "config", Status: "ok", Detail: fmt.Sprintf("%s — %d provider(s)", config.Path(), len(cfg.Providers))})
	}
	// bundled protocol manifests
	items, totalProviders, failures := loadBundledProtocols()
	if failures > 0 {
		checks = append(checks, doctorCheck{Name: "manifests", Status: "fail",
			Detail: fmt.Sprintf("%d plugins, %d failed to load", len(items), failures)})
	} else {
		checks = append(checks, doctorCheck{Name: "manifests", Status: "ok",
			Detail: fmt.Sprintf("%d bundled plugins, %d providers", len(items), totalProviders)})
	}
	// provider catalog
	snap := providercatalog.NewSource(home, nil).Get(context.Background())
	if snap.Catalog == nil {
		checks = append(checks, doctorCheck{Name: "catalog", Status: "fail", Detail: "provider catalog unavailable: " + snap.LastError})
	} else {
		checks = append(checks, doctorCheck{Name: "catalog", Status: "ok",
			Detail: fmt.Sprintf("%d providers (%s)", len(snap.Catalog.Providers), snap.State)})
	}
	// configured providers
	if cfg != nil && len(cfg.Providers) > 0 {
		checks = append(checks, doctorCheck{Name: "providers", Status: "ok", Detail: fmt.Sprintf("%d configured", len(cfg.Providers))})
	}
	// browser (managed later; not required for protocol/asset work)
	checks = append(checks, doctorCheck{Name: "browser", Status: "warn", Detail: "browser management is not available in this build yet"})
	return checks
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
