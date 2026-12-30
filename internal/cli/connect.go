package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/onboard"
)

const connectUsage = "usage: vivat connect [catalog-provider] [--key sk-vm-… | browser approval] [--all | --capability text,image | --model <key>]... [--base-url <url>] [--no-browser] [--no-verify] [--json]"

// cmdConnect onboards a provider from the built-in provider template and the
// live gateway catalog. Without --key it starts a browser device authorization: the user logs in (or
// registers) in their own browser, approves the CLI, and the gateway mints an
// API key — the account password never passes through the terminal. The key is
// then verified against /v1/models and one vivat provider per protocol plus
// models.defaults are written to config.json.
func cmdConnect(e *env, args []string) int {
	fs := newFlagSet("connect")
	key := fs.String("key", "", "API key (sk-vm-…); skips browser authorization")
	baseURL := fs.String("base-url", "", "override the gateway base URL (self-hosted gateways)")
	noBrowser := fs.Bool("no-browser", false, "print the approval link instead of opening the browser")
	noVerify := fs.Bool("no-verify", false, "skip GET /v1/models key verification")
	all := fs.Bool("all", false, "import every supported model without prompting")
	keyName := fs.String("key-name", "vivat-cli", "name for the API key created by browser approval")
	asJSON := fs.Bool("json", false, "JSON output")
	var capabilities, models stringList
	fs.Var(&capabilities, "capability", "capability to import (text,image,video,audio; repeatable or comma separated)")
	fs.Var(&models, "model", "catalog model key to import (repeatable or comma separated)")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) > 1 {
		fmt.Fprintln(e.err, connectUsage)
		return ExitUsage
	}
	providerID := "vivat-api"
	if len(rest) == 1 {
		providerID = strings.TrimSpace(rest[0])
	}

	provider, ok := onboard.FindProvider(providerID, time.Now())
	if !ok {
		ids := []string{}
		for _, p := range onboard.Providers(time.Now()) {
			ids = append(ids, p.ID)
		}
		fmt.Fprintf(e.err, "catalog provider %q not found (available: %s)\n", providerID, strings.Join(ids, ", "))
		return ExitError
	}

	capList := splitConnectList(capabilities)
	modelList := splitConnectList(models)
	apiBase := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	portalBase := strings.TrimRight(strings.TrimSpace(provider.PortalURL), "/")
	if portalBase == "" {
		portalBase = apiBase
	}
	if override := strings.TrimRight(strings.TrimSpace(*baseURL), "/"); override != "" {
		// Self-hosted single-origin gateway: the override serves both the
		// portal/device endpoints and the model API.
		apiBase = override
		portalBase = override
	}
	progress := e.out
	if *asJSON {
		progress = e.err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 30 * time.Second}

	// vivat-api catalog (models + USD prices) is fetched online and snapshotted
	// locally so later online price changes do not affect configured prices.
	var onlineCatalog *onboard.VivatCatalog
	if provider.ID == "vivat-api" {
		onlineCatalog, err = onboard.FetchVivatCatalog(ctx, client, portalBase)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		provider = onlineCatalog.Provider(provider)
	}

	// 1) API key: explicit --key, or browser approval -> gateway mints a key.
	apiKey := strings.TrimSpace(*key)
	var account *onboard.Account
	if apiKey == "" {
		code, err := onboard.GatewayDeviceCode(ctx, client, portalBase, *keyName)
		if errors.Is(err, onboard.ErrDeviceFlowUnsupported) {
			// Older gateway: fall back to opening the portal and pasting a key.
			portal := strings.TrimSpace(provider.KeyGuide.URL)
			if portal == "" {
				portal = strings.TrimSpace(provider.Website)
			}
			if portal == "" {
				portal = portalBase
			}
			fmt.Fprintf(progress, "This gateway does not support browser approval yet.\nOpen %s, log in, create an API Key (sk-vm-…), then paste it here.\n", portal)
			if !*noBrowser {
				if err := openBrowser(portal); err != nil {
					fmt.Fprintf(e.err, "could not open browser: %v\n", err)
				}
			}
			if !stdinIsTerminal() {
				fmt.Fprintln(e.err, "non-interactive mode: pass --key sk-vm-… (create one in the gateway portal)")
				return ExitUsage
			}
			fmt.Fprint(e.err, "API Key: ")
			reader := bufio.NewReader(os.Stdin)
			line, _ := reader.ReadString('\n')
			apiKey = strings.TrimSpace(line)
			if apiKey == "" {
				fmt.Fprintln(e.err, "no API key entered")
				return ExitUsage
			}
		} else if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		} else {
			fmt.Fprintf(progress, "Approve this CLI in your browser (log in or register there — the password never enters the terminal):\n  %s\n  code: %s\n", code.VerificationURI, code.UserCode)
			if !*noBrowser {
				if err := openBrowser(code.VerificationURI); err != nil {
					fmt.Fprintf(e.err, "could not open browser (%v) — open the link above manually\n", err)
				}
			}
			fmt.Fprintln(progress, "Waiting for browser approval…")
			secret, acct, err := waitForDeviceApproval(ctx, client, portalBase, code, progress)
			if err != nil {
				fmt.Fprintln(e.err, err)
				return ExitError
			}
			apiKey = secret
			account = acct
			fmt.Fprintln(progress, "Approved — API key created and handed to vivat.")
		}
	}

	// 2) Verify the key against the gateway's /v1/models.
	var verify *onboard.VerifyResult
	if !*noVerify {
		verify, err = onboard.VerifyKey(ctx, client, apiBase, apiKey, provider)
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
	}
	available := map[string]bool{}
	if verify != nil {
		for _, m := range verify.AvailableModels {
			available[m] = true
		}
	}

	// 3) Interactive capability prompt (skipped with --all/--capability/--model/--json/non-TTY).
	if !*all && len(capList) == 0 && len(modelList) == 0 && !*asJSON && stdinIsTerminal() {
		printAvailableCatalogModels(e, provider, available, verify != nil)
		reader := bufio.NewReader(os.Stdin)
		fmt.Fprint(e.out, "Capabilities to enable (comma separated: text,image,video,audio; Enter = all): ")
		line, _ := reader.ReadString('\n')
		capList = splitConnectList([]string{strings.TrimSpace(line)})
	}

	// 4) Resolve the selected model keys.
	supported := map[string]onboard.Model{}
	unsupported := map[string]onboard.Model{}
	capKnown := map[string]bool{}
	for _, m := range provider.Models {
		if m.Supported {
			supported[m.Key] = m
			capKnown[m.Capability] = true
		} else {
			unsupported[m.Key] = m
		}
	}
	capFilter := map[string]bool{}
	for _, c := range capList {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "" || c == "all" {
			continue
		}
		if !capKnown[c] {
			known := make([]string, 0, len(capKnown))
			for k := range capKnown {
				known = append(known, k)
			}
			sort.Strings(known)
			fmt.Fprintf(e.err, "unknown capability %q (available: %s)\n", c, strings.Join(known, ", "))
			return ExitUsage
		}
		capFilter[c] = true
	}

	selected := make([]string, 0, len(supported))
	if len(modelList) > 0 {
		seen := map[string]bool{}
		for _, k := range modelList {
			if seen[k] {
				continue
			}
			m, ok := supported[k]
			if !ok {
				if pm, exists := unsupported[k]; exists {
					fmt.Fprintf(e.err, "model %s is not supported by this build: %s\n", k, pm.UnsupportedReason)
				} else {
					fmt.Fprintf(e.err, "model %s is not in the %s catalog\n", k, provider.ID)
				}
				return ExitUsage
			}
			if verify != nil && !available[k] {
				fmt.Fprintf(e.err, "model %s is not available for this key (missing from gateway /v1/models)\n", k)
				return ExitError
			}
			seen[k] = true
			selected = append(selected, m.Key)
		}
	} else {
		for _, m := range provider.Models {
			if !m.Supported {
				continue
			}
			if verify != nil && !available[m.Key] {
				continue
			}
			if len(capFilter) > 0 && !capFilter[m.Capability] {
				continue
			}
			selected = append(selected, m.Key)
		}
	}
	if len(selected) == 0 {
		if verify != nil && len(verify.AvailableModels) == 0 {
			fmt.Fprintln(e.err, "the key sees none of the catalog models on the gateway (/v1/models returned no matching model)")
		} else {
			fmt.Fprintln(e.err, "no models selected")
		}
		return ExitError
	}

	// 5) Write price snapshot + providers/defaults and save config.
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	pricePackPath := ""
	if onlineCatalog != nil {
		pricePackPath, err = onlineCatalog.InstallPricePack(config.Home(), portalBase+"/api/catalog", time.Now())
		if err != nil {
			fmt.Fprintf(e.err, "无法保存 vivat 价格快照: %v\n", err)
			return ExitError
		}
	}
	installed, err := onboard.Install(cfg, onboard.InstallOptions{
		ProviderID: provider.ID,
		APIKey:     apiKey,
		ModelKeys:  selected,
		BaseURL:    strings.TrimSpace(*baseURL),
		Models:     provider.Models,
	})
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}

	if *asJSON {
		payload := map[string]any{
			"provider":   provider.ID,
			"installed":  installed,
			"configPath": config.Path(),
		}
		if pricePackPath != "" {
			payload["pricePack"] = pricePackPath
		}
		if account != nil {
			payload["account"] = account
		}
		if verify != nil {
			payload["verify"] = verify
		}
		if err := writeJSON(e.out, "vivat.cli-connect@1", payload); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		return ExitOK
	}

	if verify != nil {
		fmt.Fprintf(e.out, "%s: verified key (gateway models %d, available %d, missing %d)\n",
			provider.ID, verify.UpstreamModelCount, len(verify.AvailableModels), len(verify.MissingModels))
		if len(verify.MissingModels) > 0 {
			fmt.Fprintf(e.out, "  missing: %s\n", strings.Join(verify.MissingModels, ", "))
		}
	}
	if account != nil {
		fmt.Fprintf(e.out, "account: %s · balance $%.4f\n", account.Email, float64(account.CreditsMicros)/1e6)
	}
	for _, p := range installed.Providers {
		state := "updated"
		if p.Created {
			state = "created"
		}
		fmt.Fprintf(e.out, "%s provider %s (protocol %s, %d models): %s\n", state, p.ID, p.Protocol, len(p.Models), strings.Join(p.Models, ", "))
	}
	caps := make([]string, 0, len(installed.Defaults))
	for c := range installed.Defaults {
		caps = append(caps, c)
	}
	sort.Strings(caps)
	for _, c := range caps {
		fmt.Fprintf(e.out, "default %s = %s\n", c, installed.Defaults[c])
	}
	fmt.Fprintf(e.out, "config written to %s\n", config.Path())
	if pricePackPath != "" {
		fmt.Fprintf(e.out, "price snapshot saved to %s\n", pricePackPath)
	}
	return ExitOK
}

// waitForDeviceApproval polls the gateway until the browser approves, denies
// or the code expires, and returns the one-time API key secret.
func waitForDeviceApproval(ctx context.Context, client *http.Client, gatewayBase string, code *onboard.DeviceCode, progress io.Writer) (string, *onboard.Account, error) {
	interval := time.Duration(code.Interval) * time.Second
	if interval < time.Second {
		interval = 2 * time.Second
	}
	expiresIn := code.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 600
	}
	deadline := time.Now().Add(time.Duration(expiresIn) * time.Second)
	for {
		token, err := onboard.GatewayDeviceToken(ctx, client, gatewayBase, code.DeviceCode)
		if err != nil {
			return "", nil, err
		}
		switch strings.ToLower(strings.TrimSpace(token.Status)) {
		case "approved":
			if strings.TrimSpace(token.Secret) == "" {
				return "", nil, errors.New("gateway approved the request but returned no API key")
			}
			return token.Secret, token.Account, nil
		case "denied":
			return "", nil, errors.New("authorization was denied in the browser")
		case "expired":
			return "", nil, errors.New("authorization expired — run `vivat connect` again")
		case "used":
			return "", nil, errors.New("this authorization was already used — run `vivat connect` again")
		case "", "pending":
			// keep waiting
		default:
			return "", nil, fmt.Errorf("unexpected authorization status %q", token.Status)
		}
		if time.Now().After(deadline) {
			return "", nil, errors.New("timed out waiting for browser approval — run `vivat connect` again")
		}
		wait := interval
		if remaining := time.Until(deadline); wait > remaining {
			wait = remaining
		}
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func printAvailableCatalogModels(e *env, provider onboard.Provider, available map[string]bool, verified bool) {
	fmt.Fprintf(e.out, "%s — available models:\n", provider.Name)
	for _, m := range provider.Models {
		if !m.Supported {
			continue
		}
		if verified && !available[m.Key] {
			continue
		}
		fmt.Fprintf(e.out, "  %-6s %-24s %s\n", m.Capability, m.Key, m.DisplayName)
	}
}

func splitConnectList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}
