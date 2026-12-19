package cli

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/gen"
	"github.com/vivat-ai/vivat/internal/protocol"
)

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parseWithLeadingPositional parses flags that may follow a leading positional
// argument (Go's flag package stops at the first non-flag token).
func parseWithLeadingPositional(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		positional = append(positional, args[0])
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	positional = append(positional, fs.Args()...)
	return positional, nil
}

func cmdProvider(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat provider add|list|show|remove ...")
		return ExitUsage
	}
	switch args[0] {
	case "add":
		return providerAdd(e, args[1:])
	case "list", "ls":
		return providerList(e, args[1:])
	case "show":
		return providerShow(e, args[1:])
	case "remove", "rm":
		return providerRemove(e, args[1:])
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

func providerAdd(e *env, args []string) int {
	fs := newFlagSet("provider add")
	protocolID := fs.String("protocol", "", "protocol (manifest) id")
	key := fs.String("key", "", "API key")
	secretKey := fs.String("secret-key", "", "second credential (for signed auth)")
	baseURL := fs.String("base-url", "", "override base URL")
	var models, headers, transports, defaults stringList
	fs.Var(&models, "model", "model id (repeatable)")
	fs.Var(&headers, "header", "extra header k=v (repeatable)")
	fs.Var(&transports, "transport", "reference transport kind=url|base64|upload (repeatable)")
	fs.Var(&defaults, "default", "capability=model default (repeatable)")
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
	proto := strings.TrimSpace(*protocolID)
	if proto == "" {
		proto = id
	}
	if !protocolExists(proto) {
		fmt.Fprintf(e.err, "protocol %q not found (see `vivat protocol list`)\n", proto)
		return ExitError
	}
	if strings.TrimSpace(*key) == "" {
		fmt.Fprintln(e.err, "--key is required (BYOK credential)")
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
	p := cfg.Providers[id]
	p.Protocol = proto
	p.APIKey = strings.TrimSpace(*key)
	if *secretKey != "" {
		p.SecretKey = strings.TrimSpace(*secretKey)
	}
	if *baseURL != "" {
		p.BaseURL = strings.TrimSpace(*baseURL)
	}
	if len(models) > 0 {
		p.Models = append([]string(nil), models...)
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
	for _, d := range defaults {
		k, v, ok := strings.Cut(d, "=")
		if !ok {
			fmt.Fprintf(e.err, "invalid --default %q (want capability=model)\n", d)
			return ExitUsage
		}
		if p.Defaults == nil {
			p.Defaults = map[string]string{}
		}
		p.Defaults[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	cfg.Providers[id] = p
	if err := config.Save(cfg); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	redacted := cfg.Redacted().Providers[id]
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-provider@1", map[string]any{"id": id, "provider": redacted})
		return ExitOK
	}
	fmt.Fprintf(e.out, "provider %s configured (protocol %s)\n", id, proto)
	return ExitOK
}

type providerView struct {
	ID       string            `json:"id"`
	Protocol string            `json:"protocol"`
	BaseURL  string            `json:"baseUrl,omitempty"`
	Models   []string          `json:"models,omitempty"`
	Defaults map[string]string `json:"defaults,omitempty"`
	APIKey   string            `json:"apiKey,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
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
			ID:       id,
			Protocol: proto,
			BaseURL:  p.BaseURL,
			Models:   p.Models,
			Defaults: p.Defaults,
			APIKey:   p.APIKey,
			Headers:  p.Headers,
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
		fmt.Fprintf(e.out, "%-16s protocol=%-24s models=%d\n", v.ID, v.Protocol, len(v.Models))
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
			return ExitOK
		}
	}
	return ExitError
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

type modelView struct {
	ID                string   `json:"id"`
	Provider          string   `json:"provider"`
	Model             string   `json:"model"`
	Protocol          string   `json:"protocol"`
	Capabilities      []string `json:"capabilities,omitempty"`
	RequiresPublicURL bool     `json:"requiresPublicUrl"`
}

func cmdModels(e *env, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(e.err, "usage: vivat models list [--capability <c>] [--model <name>] [--json]")
		return ExitUsage
	}
	switch args[0] {
	case "ls", "list":
		fs := newFlagSet("models list")
		capability := fs.String("capability", "", "filter by capability (image|video|audio|transcription|text)")
		modelName := fs.String("model", "", "filter by model name")
		asJSON := fs.Bool("json", false, "JSON output")
		if err := fs.Parse(args[1:]); err != nil {
			fmt.Fprintln(e.err, err)
			return ExitUsage
		}
		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		type protoInfo struct {
			caps      []protocol.Capability
			publicURL bool
		}
		protos := map[string]protoInfo{}
		info := func(proto string) protoInfo {
			if cached, ok := protos[proto]; ok {
				return cached
			}
			var out protoInfo
			if adapter, err := gen.LoadAdapter(proto, ""); err == nil {
				out.caps = adapter.Metadata().Categories
				out.publicURL = adapter.Metadata().RequiresPublicMediaURLs
			}
			protos[proto] = out
			return out
		}
		var entries []modelView
		ids := make([]string, 0, len(cfg.Providers))
		for id := range cfg.Providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		reqCap := protocol.Capability(strings.TrimSpace(*capability))
		for _, id := range ids {
			p := cfg.Providers[id]
			proto := p.Protocol
			if proto == "" {
				proto = id
			}
			pi := info(proto)
			for _, m := range p.Models {
				if *modelName != "" && m != *modelName {
					continue
				}
				if reqCap != "" && !sliceHasCap(pi.caps, reqCap) {
					continue
				}
				entries = append(entries, modelView{
					ID:                id + "/" + m,
					Provider:          id,
					Model:             m,
					Protocol:          proto,
					Capabilities:      capStrings(pi.caps),
					RequiresPublicURL: pi.publicURL,
				})
			}
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-models@1", map[string]any{"count": len(entries), "models": entries})
			return ExitOK
		}
		if len(entries) == 0 {
			fmt.Fprintln(e.out, "no models (configure a provider with --model <id>, see `vivat provider add`)")
			return ExitOK
		}
		for _, en := range entries {
			fmt.Fprintf(e.out, "%-40s %-26s %s\n", en.ID, strings.Join(en.Capabilities, ","), en.Protocol)
		}
		return ExitOK
	default:
		fmt.Fprintf(e.err, "unknown models subcommand %q\n", args[0])
		return ExitUsage
	}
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
