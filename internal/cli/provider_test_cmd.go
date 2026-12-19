package cli

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/manifests"
)

func providerTest(e *env, args []string) int {
	fs := newFlagSet("provider test")
	network := fs.Bool("network", false, "also probe the base URL over the network")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat provider test <id> [--network] [--json]")
		return ExitUsage
	}
	id := rest[0]
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	p, ok := cfg.Providers[id]
	if !ok {
		fmt.Fprintf(e.err, "provider %q is not configured\n", id)
		return ExitError
	}
	proto := strings.TrimSpace(p.Protocol)
	if proto == "" {
		proto = id
	}
	checks := make([]doctorCheck, 0, 4)
	adapter, adErr := gen.LoadAdapter(proto, "")
	if adErr != nil {
		checks = append(checks, doctorCheck{Name: "protocol", Status: "fail", Detail: adErr.Error()})
	} else {
		md := adapter.Metadata()
		checks = append(checks, doctorCheck{Name: "protocol", Status: "ok",
			Detail: fmt.Sprintf("%s (%s)", md.ID, strings.Join(capStrings(md.Categories), ","))})
		authType := strings.ToLower(strings.TrimSpace(md.Auth.Type))
		if authType == "" || authType == "none" {
			checks = append(checks, doctorCheck{Name: "credential", Status: "ok", Detail: "no credential required"})
		} else if strings.TrimSpace(p.APIKey) == "" {
			checks = append(checks, doctorCheck{Name: "credential", Status: "fail", Detail: "apiKey is missing (auth: " + md.Auth.Type + ")"})
		} else {
			checks = append(checks, doctorCheck{Name: "credential", Status: "ok", Detail: "apiKey present"})
		}
	}
	baseURL := strings.TrimSpace(p.BaseURL)
	if baseURL == "" {
		baseURL = manifests.DefaultBaseURL(proto)
	}
	if baseURL == "" {
		checks = append(checks, doctorCheck{Name: "baseUrl", Status: "fail", Detail: "no base URL configured and the protocol declares no default"})
	} else if _, parseErr := url.ParseRequestURI(baseURL); parseErr != nil {
		checks = append(checks, doctorCheck{Name: "baseUrl", Status: "fail", Detail: "invalid base URL: " + parseErr.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "baseUrl", Status: "ok", Detail: baseURL})
		if *network {
			client := &http.Client{Timeout: 6 * time.Second}
			resp, reqErr := client.Get(baseURL)
			if reqErr != nil {
				checks = append(checks, doctorCheck{Name: "network", Status: "fail", Detail: reqErr.Error()})
			} else {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
				_ = resp.Body.Close()
				checks = append(checks, doctorCheck{Name: "network", Status: "ok", Detail: fmt.Sprintf("HTTP %d from %s", resp.StatusCode, baseURL)})
			}
		}
	}
	okAll := true
	for _, c := range checks {
		if c.Status == "fail" {
			okAll = false
		}
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider-test@1", map[string]any{"id": id, "ok": okAll, "checks": checks})
	} else {
		for _, c := range checks {
			fmt.Fprintf(e.out, "[%s] %s: %s\n", c.Status, c.Name, c.Detail)
		}
	}
	if !okAll {
		return ExitError
	}
	return ExitOK
}

func cmdConfig(e *env, args []string) int {
	if len(args) == 0 || args[0] != "show" && args[0] != "ls" && args[0] != "list" {
		fmt.Fprintln(e.err, "usage: vivat config show [--json]")
		return ExitUsage
	}
	_, asJSON := splitJSON(args[1:])
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	redacted := cfg.Redacted()
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-config@1", map[string]any{"path": config.Path(), "config": redacted})
		return ExitOK
	}
	fmt.Fprintf(e.out, "path: %s\n", config.Path())
	fmt.Fprintf(e.out, "providers: %d\n", len(redacted.Providers))
	for id, p := range redacted.Providers {
		fmt.Fprintf(e.out, "  %-16s protocol=%-22s models=%d apiKey=%s\n", id, p.Protocol, len(p.Models), p.APIKey)
	}
	return ExitOK
}
