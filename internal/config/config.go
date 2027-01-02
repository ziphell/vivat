// Package config loads and saves vivat's local configuration.
//
// v1 is local-first and single-user: providers are BYOK credentials, there is
// no account and no remote gateway. The config lives at $VIVAT_HOME/config.json
// (default ~/.vivat/config.json).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// EnvHome overrides the vivat home directory.
const EnvHome = "VIVAT_HOME"

// Config is the on-disk configuration.
type Config struct {
	Providers map[string]Provider `json:"providers,omitempty"`
	Models    Models              `json:"models,omitempty"`
	Storage   Storage             `json:"storage,omitempty"`
	Auxiliary map[string]AuxRole  `json:"auxiliary,omitempty"`
	Tools     ToolsConfig         `json:"tools,omitempty"`
	Browser   BrowserConfig       `json:"browser,omitempty"`
	// Cutout configures the dedicated background-removal (抠图) command:
	// engine auto|local|online, the preferred installed local model, and an
	// optional online provider/model fallback used by `--action cutout`.
	Cutout *CutoutConfig `json:"cutout,omitempty"`
	// Surfaces are named exposure presets: a narrowing view over the tool
	// catalog, configured providers/models and policy (see ADR 0009).
	Surfaces map[string]Surface `json:"surfaces,omitempty"`
	// Embed configures the local semantic index (a resource cache). Indexing is
	// explicit by default; Embed.AutoIndex is an opt-in for the HTTP server.
	Embed EmbedConfig `json:"embed,omitempty"`
	// Pricing configures the local primary currency and USD-anchored exchange
	// rates used for budget gates (--max-cost / max_cost), quote equivalents and
	// aggregated usage totals. Recorded job costs always keep the currency of
	// the matched price pack.
	Pricing PricingConfig `json:"pricing,omitempty"`
	// Time controls how human-readable CLI output renders timestamps. Machine
	// output (--json, MCP, records on disk) is always UTC and ignores it.
	Time TimeConfig `json:"time,omitempty"`
}

// TimeConfig holds the CLI display zone: "local" (default), "utc", or an IANA
// name such as "Asia/Shanghai". Overridden by --utc / --timezone and VIVAT_TZ.
type TimeConfig struct {
	Timezone string `json:"timezone,omitempty"`
}

// PricingConfig holds the client-side primary currency (default USD) and
// USD-anchored exchange rates: Currency is used for default budgets, quote
// display equivalents and usage totals; Rates[X] is how many units of X equal
// 1 USD (e.g. "CNY": 7.2 means 1 USD = 7.2 CNY). Changing Currency never
// redefines or inverts the rates.
type PricingConfig struct {
	Currency string             `json:"currency,omitempty"`
	Rates    map[string]float64 `json:"rates,omitempty"`
}

// EmbedConfig configures the local embedding index.
type EmbedConfig struct {
	// AutoIndex, when true, lets the HTTP server (after uploads) and CLI
	// gen/asset add start a background index sync. Off by default: installing
	// the model, uploading, generating and asset add never index unless the
	// user/agent opted in.
	AutoIndex bool `json:"autoIndex,omitempty"`
	// Backend selects the local embedding runtime: auto (default: the native
	// ONNX Runtime engine when libonnxruntime is available, else the browser
	// onnxruntime-web WebGPU page), native, or browser. VIVAT_EMBED_BACKEND
	// overrides this setting.
	Backend string `json:"backend,omitempty"`
}

// CutoutConfig selects how `vivat image cutout` removes backgrounds. Engine is
// auto (local model when installed, otherwise online), local, or online.
// LocalModel names an installed local matting model (birefnet-lite);
// Provider/Model optionally pin an online provider for the online path.
type CutoutConfig struct {
	Engine     string `json:"engine,omitempty"`
	LocalModel string `json:"localModel,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
}

// Surface is a named exposure preset. It only narrows what an entry point
// (mcp / serve / CLI) may use; it never holds secrets.
type Surface struct {
	Description string        `json:"description,omitempty"`
	Tools       SurfaceTools  `json:"tools,omitempty"`
	Models      SurfaceModels `json:"models,omitempty"`
	Policy      SurfacePolicy `json:"policy,omitempty"`
}

// SurfaceTools selects the tools a surface exposes: packs (or tool names),
// extra tool names added on top, and tool names subtracted last.
type SurfaceTools struct {
	Packs   []string `json:"packs,omitempty"`
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// SurfaceModels narrows the model plane. Omitted Providers = all configured
// providers; omitted Allow = any model of the allowed providers.
type SurfaceModels struct {
	Providers []string          `json:"providers,omitempty"`
	Allow     []string          `json:"allow,omitempty"`
	Defaults  map[string]string `json:"defaults,omitempty"`
}

// SurfacePolicy can only narrow the global settings: effective allowConfig is
// the global Tools.AllowConfig AND this value (unset inherits).
type SurfacePolicy struct {
	AllowConfig    *bool `json:"allowConfig,omitempty"`
	MaxSchemaBytes int   `json:"maxSchemaBytes,omitempty"`
}

// BrowserConfig points at the Chromium binary used for media rendering.
type BrowserConfig struct {
	Path    string `json:"path,omitempty"`
	Channel string `json:"channel,omitempty"`
}

// ToolsConfig controls the tool surface: which packs each entry point exposes,
// individual tools disabled by the user, and whether MCP callers may edit config.
type ToolsConfig struct {
	// PlatformPacks maps a platform (cli | mcp | webui) to pack names or tool names.
	PlatformPacks map[string][]string `json:"platformPacks,omitempty"`
	// Disabled lists tool names filtered out everywhere.
	Disabled []string `json:"disabled,omitempty"`
	// AllowConfig lets MCP callers add/remove providers through vivat_config.
	AllowConfig bool `json:"allowConfig,omitempty"`
}

// Provider is a configured provider instance: a user-chosen id
// bound to a protocol manifest, credentials and an optional model allowlist.
type Provider struct {
	Protocol  string   `json:"protocol,omitempty"`
	APIKey    string   `json:"apiKey,omitempty"`
	SecretKey string   `json:"secretKey,omitempty"`
	BaseURL   string   `json:"baseUrl,omitempty"`
	Models    []string `json:"models,omitempty"`
	// Disabled switches the whole provider off locally while keeping its
	// credentials, base URL and model list intact.
	Disabled bool `json:"disabled,omitempty"`
	// DisabledModels lists model ids switched off inside this provider without
	// removing them from the allowlist.
	DisabledModels []string          `json:"disabledModels,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Transport      map[string]string `json:"transport,omitempty"`
	Defaults       map[string]string `json:"defaults,omitempty"`
	// RequestDefaults are applied by the generation path only when the caller
	// leaves the corresponding field unset (explicit call arguments always
	// win). providerOptions is keyed by the protocol provider namespace.
	RequestDefaults *RequestDefaults `json:"requestDefaults,omitempty"`
}

// ModelDisabled reports whether model is locally switched off on this
// provider instance.
func (p Provider) ModelDisabled(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" || len(p.DisabledModels) == 0 {
		return false
	}
	for _, m := range p.DisabledModels {
		if strings.TrimSpace(m) == model {
			return true
		}
	}
	return false
}

// PruneDisabledModels drops disabled model entries no longer present in the
// provider's model allowlist. An empty allowlist (any model accepted) keeps
// the disabled list as-is.
func PruneDisabledModels(models, disabled []string) []string {
	if len(disabled) == 0 || len(models) == 0 {
		return disabled
	}
	allowed := make(map[string]bool, len(models))
	for _, m := range models {
		allowed[strings.TrimSpace(m)] = true
	}
	out := make([]string, 0, len(disabled))
	for _, m := range disabled {
		if allowed[strings.TrimSpace(m)] {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RequestDefaults holds per-provider request option defaults (provider-level
// layer of the defaults chain: manifest expression default < provider request
// defaults < surface/model selection < explicit call arguments).
type RequestDefaults struct {
	AspectRatio     string                    `json:"aspectRatio,omitempty"`
	Resolution      string                    `json:"resolution,omitempty"`
	Quality         string                    `json:"quality,omitempty"`
	Duration        int                       `json:"duration,omitempty"`
	Count           int                       `json:"count,omitempty"`
	GenerateAudio   *bool                     `json:"generateAudio,omitempty"`
	TimeoutSeconds  int                       `json:"timeoutSeconds,omitempty"`
	ProviderOptions map[string]map[string]any `json:"providerOptions,omitempty"`
	Extra           map[string]any            `json:"extra,omitempty"`
}

// Models holds cross-provider defaults and aliases.
type Models struct {
	Aliases  map[string]string `json:"aliases,omitempty"`
	Defaults map[string]string `json:"defaults,omitempty"`
	// Capabilities declares (or overrides) what a model accepts, keyed by
	// "<provider>/<model>", "<model>" or protocol id. It drives understand route
	// selection for cloud multimodal models (inputs: text, image, audio, video).
	Capabilities map[string]ModelCapabilities `json:"capabilities,omitempty"`
}

// ModelCapabilities describes the input modalities and media budgets of one
// model. Zero values fall back to protocol defaults.
type ModelCapabilities struct {
	Inputs        []string `json:"inputs,omitempty"` // text | image | audio | video
	MaxImages     int      `json:"maxImages,omitempty"`
	AudioMaxBytes int64    `json:"audioMaxBytes,omitempty"`
	AudioMaxMs    int64    `json:"audioMaxMs,omitempty"`
}

// Storage configures where assets live when not only local.
type Storage struct {
	Backend string `json:"backend,omitempty"` // local | oss | vivat
	OSS     *OSS   `json:"oss,omitempty"`
	// Vivat uses the vivat-maas Files API as the outbound reference store:
	// references upload on demand to the account's files (sha256-deduplicated,
	// server-managed TTL) instead of a self-hosted OSS bucket. BaseURL/APIKey
	// are optional when a vivat-api provider is configured (its credentials
	// and base URL are reused).
	Vivat *Vivat `json:"vivat,omitempty"`
}

// Vivat configures the vivat-maas Files API storage backend.
type Vivat struct {
	BaseURL string `json:"baseUrl,omitempty"`
	APIKey  string `json:"apiKey,omitempty"`
}

// OSS is an object storage backend configuration.
type OSS struct {
	Provider        string `json:"provider,omitempty"`
	Bucket          string `json:"bucket,omitempty"`
	Region          string `json:"region,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AccessKeyID     string `json:"accessKeyId,omitempty"`
	AccessKeySecret string `json:"accessKeySecret,omitempty"`
	PublicBaseURL   string `json:"publicBaseUrl,omitempty"`
	PathPrefix      string `json:"pathPrefix,omitempty"`
	// ObjectTTL optionally limits how long a materialized object stays valid
	// in the bucket before it is re-uploaded on next use / removed by
	// `vivat storage gc` ("24h", "7d"). Empty / "0" = never expire (default:
	// deletion of materialized copies stays explicit — vivat storage rm).
	ObjectTTL string `json:"objectTtl,omitempty"`
}

// AuxRole configures an auxiliary model role (understand / transcribe / text).
type AuxRole struct {
	Endpoint     string         `json:"endpoint,omitempty"`
	APIKey       string         `json:"apiKey,omitempty"`
	Model        string         `json:"model,omitempty"`
	Capabilities map[string]any `json:"capabilities,omitempty"`
}

// Home returns the vivat home directory.
func Home() string {
	if v := os.Getenv(EnvHome); v != "" {
		return pathx.Normalize(v)
	}
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		return ".vivat"
	}
	return filepath.Join(h, ".vivat")
}

// Path returns the config file path for the current home.
func Path() string { return PathAt(Home()) }

// PathAt returns the config file path for a specific vivat home.
func PathAt(home string) string { return filepath.Join(home, "config.json") }

// Load reads the configuration. A missing file is not an error: the returned
// config is empty.
func Load() (*Config, error) { return LoadAt(Home()) }

// LoadAt reads the configuration from a specific vivat home. A missing file is
// not an error: the returned config is empty.
func LoadAt(home string) (*Config, error) {
	path := PathAt(home)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &cfg, nil
}

// Save writes the configuration with owner-only permissions.
func Save(cfg *Config) error {
	if cfg == nil {
		cfg = &Config{}
	}
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", Home(), err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(Path(), data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// Redacted returns a copy safe to print: every secret value is replaced by
// "<redacted>" and omitted when empty.
func (c *Config) Redacted() *Config {
	if c == nil {
		return &Config{}
	}
	out := &Config{}
	if len(c.Providers) > 0 {
		out.Providers = make(map[string]Provider, len(c.Providers))
		for id, p := range c.Providers {
			if p.APIKey != "" {
				p.APIKey = "<redacted>"
			}
			if p.SecretKey != "" {
				p.SecretKey = "<redacted>"
			}
			out.Providers[id] = p
		}
	}
	out.Models = c.Models
	out.Storage = c.Storage
	if out.Storage.Vivat != nil {
		v := *out.Storage.Vivat
		if v.APIKey != "" {
			v.APIKey = "<redacted>"
		}
		out.Storage.Vivat = &v
	}
	out.Cutout = c.Cutout
	out.Pricing = c.Pricing
	if out.Storage.OSS != nil {
		oss := *out.Storage.OSS
		if oss.AccessKeySecret != "" {
			oss.AccessKeySecret = "<redacted>"
		}
		if oss.AccessKeyID != "" {
			oss.AccessKeyID = "<redacted>"
		}
		out.Storage.OSS = &oss
	}
	if len(c.Auxiliary) > 0 {
		out.Auxiliary = make(map[string]AuxRole, len(c.Auxiliary))
		for role, r := range c.Auxiliary {
			if r.APIKey != "" {
				r.APIKey = "<redacted>"
			}
			out.Auxiliary[role] = r
		}
	}
	if len(c.Surfaces) > 0 {
		out.Surfaces = c.Surfaces
	}
	return out
}
