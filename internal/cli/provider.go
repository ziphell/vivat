package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/modelview"
	"github.com/vivat-ai/vivat/internal/protocol"
)

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// optBoolFlag is a tri-state boolean flag: absent leaves *value nil, a bare
// flag (or =true) sets true, =false sets false. Implements IsBoolFlag so the
// Go flag package accepts the bare form.
type optBoolFlag struct {
	value **bool
}

func (f optBoolFlag) String() string {
	if f.value == nil || *f.value == nil {
		return ""
	}
	return strconv.FormatBool(**f.value)
}

func (f optBoolFlag) Set(v string) error {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return err
	}
	*f.value = &b
	return nil
}

func (f optBoolFlag) IsBoolFlag() bool { return true }

// negBoolFlag sets the tri-state value to false when present (bare flag) and
// clears it for =false.
type negBoolFlag struct {
	value **bool
}

func (f negBoolFlag) String() string { return "" }

func (f negBoolFlag) Set(v string) error {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return err
	}
	if b {
		falseValue := false
		*f.value = &falseValue
	} else {
		*f.value = nil
	}
	return nil
}

func (f negBoolFlag) IsBoolFlag() bool { return true }

// roleRefFlag appends a reference to an ordered list, prefixing an optional
// media role ("first_frame:" etc.) for dedicated keyframe flags.
type roleRefFlag struct {
	values *[]string
	role   string
}

func (f roleRefFlag) String() string {
	if f.values == nil {
		return ""
	}
	return strings.Join(*f.values, ",")
}

func (f roleRefFlag) Set(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return fmt.Errorf("empty reference")
	}
	if f.role != "" {
		v = f.role + "=" + v
	}
	*f.values = append(*f.values, v)
	return nil
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// helpRequest is raised when a subcommand is asked for help with
// -h/--help; run() catches it, prints the flag list to stdout and exits 0.
type helpRequest struct{ text string }

func flagSetHelp(fs *flag.FlagSet) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: vivat %s [flags]\n\nFlags:\n", fs.Name())
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(io.Discard)
	b.WriteString("\nRun `vivat skill print` for workflows and examples.\n")
	return b.String()
}

// parseFlagSet parses args for one subcommand and turns -h/--help into a
// helpRequest (caught by run). Use it instead of fs.Parse directly.
func parseFlagSet(fs *flag.FlagSet, args []string) error {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" || a == "-help" {
			panic(helpRequest{text: flagSetHelp(fs)})
		}
	}
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		panic(helpRequest{text: flagSetHelp(fs)})
	}
	return err
}

// parseWithLeadingPositional parses flags interleaved with positional
// arguments (Go's flag package stops at the first non-flag token). Flags and
// their values are collected in order and parsed together, so
// `cmd <positional> <positional...> --flag value --json` works as printed in
// usage text.
func parseWithLeadingPositional(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional, flags []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' || a == "-" {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue // unknown flag: let fs.Parse report it
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if err := parseFlagSet(fs, flags); err != nil {
		return nil, err
	}
	positional = append(positional, fs.Args()...)
	return positional, nil
}

func cmdProvider(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat provider add|list|show|enable|disable|test|remove ...")
		return ExitUsage
	}
	switch args[0] {
	case "add":
		return providerAdd(e, args[1:])
	case "list", "ls":
		return providerList(e, args[1:])
	case "show":
		return providerShow(e, args[1:])
	case "enable":
		return providerSetDisabled(e, args[1:], false)
	case "disable":
		return providerSetDisabled(e, args[1:], true)
	case "remove", "rm":
		return providerRemove(e, args[1:])
	case "test":
		return providerTest(e, args[1:])
	default:
		fmt.Fprintf(e.err, "unknown provider subcommand %q\n", args[0])
		return ExitUsage
	}
}

func protocolExists(id string) bool {
	items, _, _ := loadBundledProtocols()
	for _, it := range items {
		if it.ID == id {
			return true
		}
		for _, p := range it.Providers {
			if p == id {
				return true
			}
		}
	}
	return false
}

// protocolHasModelParameter reports whether the protocol manifest declares a
// model parameter (fixed processing tools like MediaKit enhance-video do not).
func protocolHasModelParameter(proto string) bool {
	adapter, err := gen.LoadAdapter(proto, "")
	if err != nil || adapter == nil {
		return true
	}
	for _, p := range adapter.Metadata().Parameters {
		if strings.EqualFold(strings.TrimSpace(p.Name), "model") {
			return true
		}
	}
	return false
}

func providerAdd(e *env, args []string) int {
	fs := newFlagSet("provider add")
	protocolID := fs.String("protocol", "", "protocol (manifest) id (defaults to <id>)")
	key := fs.String("key", "", "API key (omit to keep an existing provider's key)")
	keyEnv := fs.String("key-env", "", "read the API key from this environment variable")
	secretKey := fs.String("secret-key", "", "second credential (for signed auth)")
	baseURL := fs.String("base-url", "", "override base URL")
	var models, addModels, removeModels, headers, transports, defaults stringList
	fs.Var(&models, "model", "replace the model allowlist (repeatable)")
	fs.Var(&addModels, "add-model", "add a model to the allowlist (repeatable)")
	fs.Var(&removeModels, "remove-model", "remove a model from the allowlist (repeatable)")
	fs.Var(&headers, "header", "extra header k=v (repeatable)")
	fs.Var(&transports, "transport", "reference transport kind=url|base64|upload (repeatable)")
	fs.Var(&defaults, "default", "capability=model default (repeatable; also sets models.defaults.<capability>=<id>/<model>)")
	asJSON := fs.Bool("json", false, "JSON output")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat provider add <id> --protocol <protocol-id> --key <key> [--base-url <url>] [--model <id>]... [--header k=v]...")
		return ExitUsage
	}
	id := strings.TrimSpace(rest[0])
	if id == "" {
		fmt.Fprintln(e.err, "provider id is required")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]config.Provider{}
	}
	existing, exists := cfg.Providers[id]
	proto := strings.TrimSpace(*protocolID)
	if proto == "" {
		if exists && strings.TrimSpace(existing.Protocol) != "" {
			proto = existing.Protocol
		} else {
			proto = id
		}
	}
	if !protocolExists(proto) {
		fmt.Fprintf(e.err, "protocol %q not found (see `vivat protocol list`)\n", proto)
		return ExitError
	}
	resolvedKey := strings.TrimSpace(*key)
	if resolvedKey == "" && strings.TrimSpace(*keyEnv) != "" {
		envName := strings.TrimSpace(*keyEnv)
		resolvedKey = strings.TrimSpace(os.Getenv(envName))
		if resolvedKey == "" {
			fmt.Fprintf(e.err, "environment variable %s is not set\n", envName)
			return ExitError
		}
	}
	if !exists && resolvedKey == "" {
		fmt.Fprintln(e.err, "--key <key> or --key-env <VAR> is required for a new provider")
		return ExitUsage
	}
	p := existing
	p.Protocol = proto
	if resolvedKey != "" {
		p.APIKey = resolvedKey
	}
	if *secretKey != "" {
		p.SecretKey = strings.TrimSpace(*secretKey)
	}
	if *baseURL != "" {
		p.BaseURL = strings.TrimSpace(*baseURL)
	}
	if len(models) > 0 {
		p.Models = dedupeModels(models)
	}
	for _, m := range addModels {
		m = strings.TrimSpace(m)
		if m != "" && !containsString(p.Models, m) {
			p.Models = append(p.Models, m)
		}
	}
	if len(removeModels) > 0 {
		kept := p.Models[:0]
		for _, m := range p.Models {
			if !containsString(removeModels, m) {
				kept = append(kept, m)
			}
		}
		p.Models = kept
	}
	p.DisabledModels = config.PruneDisabledModels(p.Models, p.DisabledModels)
	// Fixed processing tools without a model parameter still need a model entry
	// for action resolution and `gen --action`; use the protocol id implicitly.
	if len(p.Models) == 0 && len(models) == 0 && len(addModels) == 0 && len(removeModels) == 0 && !protocolHasModelParameter(proto) {
		p.Models = []string{proto}
	}
	for _, h := range headers {
		k, v, ok := strings.Cut(h, "=")
		if !ok || strings.TrimSpace(k) == "" {
			fmt.Fprintf(e.err, "invalid --header %q (want k=v)\n", h)
			return ExitUsage
		}
		if p.Headers == nil {
			p.Headers = map[string]string{}
		}
		p.Headers[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	for _, t := range transports {
		k, v, ok := strings.Cut(t, "=")
		if !ok {
			fmt.Fprintf(e.err, "invalid --transport %q (want kind=value)\n", t)
			return ExitUsage
		}
		if p.Transport == nil {
			p.Transport = map[string]string{}
		}
		p.Transport[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	defaultNotes := []string{}
	for _, d := range defaults {
		k, v, ok := strings.Cut(d, "=")
		if !ok {
			fmt.Fprintf(e.err, "invalid --default %q (want capability=model)\n", d)
			return ExitUsage
		}
		capKey, modelID := strings.TrimSpace(k), strings.TrimSpace(v)
		if p.Defaults == nil {
			p.Defaults = map[string]string{}
		}
		p.Defaults[capKey] = modelID
		// --default also makes this the global default for the capability
		// (models.defaults.<capability> = <provider>/<model>) so ask/gen and
		// story leakscan/personascan pick it up without a separate config set.
		qualified := modelID
		if !strings.Contains(qualified, "/") {
			qualified = id + "/" + modelID
		}
		if cfg.Models.Defaults == nil {
			cfg.Models.Defaults = map[string]string{}
		}
		cfg.Models.Defaults[capKey] = qualified
		defaultNotes = append(defaultNotes, capKey+"="+qualified)
	}
	cfg.Providers[id] = p
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	redacted := cfg.Redacted().Providers[id]
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider@1", map[string]any{"id": id, "created": !exists, "provider": redacted})
		return ExitOK
	}
	fmt.Fprintf(e.out, "provider %s configured (protocol %s, models %d)\n", id, proto, len(redacted.Models))
	if len(defaultNotes) > 0 {
		fmt.Fprintf(e.out, "defaults: %s (models.defaults)\n", strings.Join(defaultNotes, ", "))
	}
	return ExitOK
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func dedupeModels(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

type providerView struct {
	ID              string                  `json:"id"`
	Protocol        string                  `json:"protocol"`
	BaseURL         string                  `json:"baseUrl,omitempty"`
	Models          []string                `json:"models,omitempty"`
	Disabled        bool                    `json:"disabled,omitempty"`
	DisabledModels  []string                `json:"disabledModels,omitempty"`
	Defaults        map[string]string       `json:"defaults,omitempty"`
	APIKey          string                  `json:"apiKey,omitempty"`
	Headers         map[string]string       `json:"headers,omitempty"`
	RequestDefaults *config.RequestDefaults `json:"requestDefaults,omitempty"`
}

func providerViews(cfg *config.Config) []providerView {
	redacted := cfg.Redacted()
	out := make([]providerView, 0, len(cfg.Providers))
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := redacted.Providers[id]
		proto := p.Protocol
		if proto == "" {
			proto = id
		}
		out = append(out, providerView{
			ID:              id,
			Protocol:        proto,
			BaseURL:         p.BaseURL,
			Models:          p.Models,
			Disabled:        p.Disabled,
			DisabledModels:  p.DisabledModels,
			Defaults:        p.Defaults,
			APIKey:          p.APIKey,
			Headers:         p.Headers,
			RequestDefaults: p.RequestDefaults,
		})
	}
	return out
}

func providerList(e *env, args []string) int {
	_, asJSON := splitJSON(args)
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	views := providerViews(cfg)
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider-list@1", map[string]any{"count": len(views), "providers": views})
		return ExitOK
	}
	if len(views) == 0 {
		fmt.Fprintln(e.out, "no provider configured (run: vivat provider add <id> --protocol <protocol> --key <key>)")
		return ExitOK
	}
	for _, v := range views {
		status := ""
		if v.Disabled {
			status = "  [disabled]"
		}
		if len(v.DisabledModels) > 0 {
			status += "  [disabled models: " + strings.Join(v.DisabledModels, ", ") + "]"
		}
		fmt.Fprintf(e.out, "%-16s protocol=%-24s models=%d%s\n", v.ID, v.Protocol, len(v.Models), status)
	}
	return ExitOK
}

func providerShow(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat provider show <id>")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	id := rest[0]
	if _, ok := cfg.Providers[id]; !ok {
		fmt.Fprintf(e.err, "provider %q is not configured\n", id)
		return ExitError
	}
	views := providerViews(cfg)
	for _, v := range views {
		if v.ID == id {
			if asJSON {
				_ = writeJSON(e.out, "vivat.cli-provider@1", map[string]any{"provider": v})
				return ExitOK
			}
			fmt.Fprintf(e.out, "id:        %s\nprotocol:  %s\nbaseUrl:   %s\nmodels:    %s\napiKey:    %s\n",
				v.ID, v.Protocol, v.BaseURL, strings.Join(v.Models, ", "), v.APIKey)
			if v.Disabled {
				fmt.Fprintln(e.out, "disabled:  true")
			}
			if len(v.DisabledModels) > 0 {
				fmt.Fprintf(e.out, "disabledModels: %s\n", strings.Join(v.DisabledModels, ", "))
			}
			return ExitOK
		}
	}
	return ExitError
}

func providerSetDisabled(e *env, args []string, disabled bool) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		verb := "enable"
		if disabled {
			verb = "disable"
		}
		fmt.Fprintf(e.err, "usage: vivat provider %s <id>\n", verb)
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
	p.Disabled = disabled
	cfg.Providers[id] = p
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider@1", map[string]any{"id": id, "disabled": disabled})
		return ExitOK
	}
	state := "enabled"
	if disabled {
		state = "disabled"
	}
	fmt.Fprintf(e.out, "provider %s %s\n", id, state)
	return ExitOK
}

func providerRemove(e *env, args []string) int {
	rest, asJSON := splitJSON(args)
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat provider remove <id>")
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	id := rest[0]
	if _, ok := cfg.Providers[id]; !ok {
		fmt.Fprintf(e.err, "provider %q is not configured\n", id)
		return ExitError
	}
	delete(cfg.Providers, id)
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider@1", map[string]any{"removed": id})
		return ExitOK
	}
	fmt.Fprintf(e.out, "provider %s removed\n", id)
	return ExitOK
}

func cmdModels(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat models list [--capability <c>] [--model <name>] [--action <name>] [--full|--brief] [--all] [--json] | enable|disable <provider>://<model>")
		return ExitUsage
	}
	switch args[0] {
	case "enable":
		return modelsSetDisabled(e, args[1:], false)
	case "disable":
		return modelsSetDisabled(e, args[1:], true)
	case "ls", "list":
		fs := newFlagSet("models list")
		capability := fs.String("capability", "", "filter by capability (image|video|audio|transcription|text)")
		modelName := fs.String("model", "", "filter by model name")
		action := fs.String("action", "", "filter by media action (e.g. cutout, image-enhance, layer-decomposition, video-matte, video-enhance, video-depth, voice-separate, audio-separate)")
		brief := fs.Bool("brief", false, "minimal view: provider://model + capabilities only")
		full := fs.Bool("full", false, "full metadata: also include protocolParams, imageParameters and the protocol description (the compact default omits them)")
		includeDisabled := fs.Bool("all", false, "include disabled providers/models")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := parseFlagSet(fs, args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		entries := modelview.Describe(cfg, modelview.Options{Capability: *capability, Model: *modelName, Action: *action, IncludeDisabled: *includeDisabled, Home: config.Home()})
		var bundledProviders []gen.ActionProviderInfo
		if len(entries) == 0 && strings.TrimSpace(*action) != "" {
			bundledProviders = gen.ActionProviders(*action, protocol.Capability(strings.ToLower(strings.TrimSpace(*capability))))
		}
		formatBundled := func() string {
			parts := make([]string, 0, len(bundledProviders))
			for _, bp := range bundledProviders {
				label := bp.Protocol
				if bp.Name != "" {
					label += " (" + bp.Name + ")"
				}
				if len(bp.Models) > 0 {
					label += " models=" + strings.Join(bp.Models, ",")
				}
				parts = append(parts, label)
			}
			return strings.Join(parts, "; ")
		}
		if *brief {
			type briefModel struct {
				ID           string   `json:"id"`
				Provider     string   `json:"provider"`
				Model        string   `json:"model"`
				Capabilities []string `json:"capabilities,omitempty"`
				Protocol     string   `json:"protocol"`
				Disabled     bool     `json:"disabled,omitempty"`
			}
			list := make([]briefModel, 0, len(entries))
			for _, en := range entries {
				list = append(list, briefModel{ID: en.ID, Provider: en.Provider, Model: en.Model, Capabilities: en.Capabilities, Protocol: en.Protocol, Disabled: en.Disabled})
			}
			if *asJSON {
				payload := map[string]any{"count": len(list), "brief": true, "models": list}
				if len(bundledProviders) > 0 {
					payload["bundledProviders"] = bundledProviders
				}
				_ = writeJSON(e.out, "vivat.cli-models@1", payload)
				return ExitOK
			}
			if len(list) == 0 {
				if len(bundledProviders) > 0 {
					fmt.Fprintf(e.out, "no models configured for action %q; bundled providers: %s\n", strings.TrimSpace(*action), formatBundled())
					fmt.Fprintf(e.out, "configure one with: vivat provider add <id> --protocol <provider-id> --key-env <VAR> --model <model>\n")
				} else {
					fmt.Fprintln(e.out, "no models (configure a provider with --model <id>, see `vivat provider add`)")
				}
				return ExitOK
			}
			for _, m := range list {
				suffix := ""
				if m.Disabled {
					suffix = "  [disabled]"
				}
				fmt.Fprintf(e.out, "%-56s %s%s\n", m.ID, strings.Join(m.Capabilities, ","), suffix)
			}
			return ExitOK
		}
		// Default is compact: the heavy pass-through protocol metadata (protocolParams /
		// imageParameters / description, tens of KB) is left out unless --full is asked for.
		list := make([]modelview.Model, 0, len(entries))
		for _, en := range entries {
			if !*full {
				en.ProtocolParams = nil
				en.ImageParameters = nil
				en.Description = ""
			}
			list = append(list, en)
		}
		if *asJSON {
			payload := map[string]any{"count": len(list), "models": list}
			if *full {
				payload["full"] = true
			} else {
				payload["compact"] = true
			}
			if len(bundledProviders) > 0 {
				payload["bundledProviders"] = bundledProviders
			}
			_ = writeJSON(e.out, "vivat.cli-models@1", payload)
			return ExitOK
		}
		if len(list) == 0 {
			if len(bundledProviders) > 0 {
				fmt.Fprintf(e.out, "no models configured for action %q; bundled providers: %s\n", strings.TrimSpace(*action), formatBundled())
				fmt.Fprintf(e.out, "configure one with: vivat provider add <id> --protocol <provider-id> --key-env <VAR> --model <model>\n")
			} else {
				fmt.Fprintln(e.out, "no models (configure a provider with --model <id>, see `vivat provider add`)")
			}
			return ExitOK
		}
		for _, en := range list {
			line := fmt.Sprintf("%-48s %-26s %s", en.ID, strings.Join(en.Capabilities, ","), en.Protocol)
			if en.Kind != "" {
				line += "  kind=" + en.Kind
			}
			if len(en.Actions) > 0 {
				line += "  actions=" + strings.Join(en.Actions, ",")
			}
			var selectableModeIDs, autoModeIDs []string
			for _, m := range en.Modes {
				if protocol.ModeSelectable(m) {
					selectableModeIDs = append(selectableModeIDs, m.ID)
				} else {
					autoModeIDs = append(autoModeIDs, m.ID)
				}
			}
			if len(selectableModeIDs) > 0 {
				line += "  modes=" + strings.Join(selectableModeIDs, ",")
			}
			if len(autoModeIDs) > 0 {
				line += "  autoModes=" + strings.Join(autoModeIDs, ",")
			}
			if len(en.ReferenceInputs) > 0 {
				line += "  refs=" + strings.Join(en.ReferenceInputs, ",")
			}
			if en.InputCaps != nil {
				line += "  inputs=" + strings.Join(en.InputCaps.Inputs, ",")
			}
			if len(en.UsageSkills) > 0 {
				line += "  usageSkills=" + strings.Join(en.UsageSkills, ",")
			}
			if en.PublicURLMaterialization != nil && !en.PublicURLMaterialization.Ready {
				line += "  needsPublicUrl"
			}
			if en.Disabled {
				line += "  [disabled]"
			}
			fmt.Fprintln(e.out, line)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown models subcommand %q\n", args[0])
		return ExitUsage
	}
}

func parseModelTarget(args []string) (providerID, modelID string, err error) {
	switch len(args) {
	case 1:
		raw := strings.TrimSpace(args[0])
		if p, m, ok := gen.SplitModelScheme(raw); ok {
			return p, m, nil
		}
		if i := strings.Index(raw, "/"); i > 0 && i+1 < len(raw) {
			return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+1:]), nil
		}
		return "", "", fmt.Errorf("model target must be <provider>://<model> or <provider>/<model>")
	case 2:
		p, m := strings.TrimSpace(args[0]), strings.TrimSpace(args[1])
		if p == "" || m == "" {
			return "", "", fmt.Errorf("provider and model must not be empty")
		}
		return p, m, nil
	default:
		return "", "", fmt.Errorf("model target must be <provider>://<model> or <provider>/<model>")
	}
}

func modelsSetDisabled(e *env, args []string, disabled bool) int {
	rest, asJSON := splitJSON(args)
	if len(rest) == 0 || len(rest) > 2 {
		verb := "enable"
		if disabled {
			verb = "disable"
		}
		fmt.Fprintf(e.err, "usage: vivat models %s <provider>://<model>\n", verb)
		return ExitUsage
	}
	providerID, modelID, err := parseModelTarget(rest)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	p, ok := cfg.Providers[providerID]
	if !ok {
		fmt.Fprintf(e.err, "provider %q is not configured\n", providerID)
		return ExitError
	}
	if len(p.Models) > 0 && !containsString(p.Models, modelID) {
		fmt.Fprintf(e.err, "model %q is not in provider %q's model list (%s)\n", modelID, providerID, strings.Join(p.Models, ", "))
		return ExitError
	}
	if disabled {
		if !containsString(p.DisabledModels, modelID) {
			p.DisabledModels = append(p.DisabledModels, modelID)
		}
	} else {
		kept := make([]string, 0, len(p.DisabledModels))
		for _, m := range p.DisabledModels {
			if m != modelID {
				kept = append(kept, m)
			}
		}
		if len(kept) == 0 {
			kept = nil
		}
		p.DisabledModels = kept
	}
	cfg.Providers[providerID] = p
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	if asJSON {
		_ = writeJSON(e.out, "vivat.cli-model-switch@1", map[string]any{
			"provider": providerID, "model": modelID, "id": providerID + "://" + modelID, "disabled": disabled,
		})
		return ExitOK
	}
	state := "enabled"
	if disabled {
		state = "disabled"
	}
	fmt.Fprintf(e.out, "model %s://%s %s\n", providerID, modelID, state)
	return ExitOK
}

func sliceHasCap(caps []protocol.Capability, want protocol.Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func capStrings(caps []protocol.Capability) []string {
	out := make([]string, 0, len(caps))
	for _, c := range caps {
		out = append(out, string(c))
	}
	return out
}
