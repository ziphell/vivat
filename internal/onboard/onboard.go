// Package onboard turns the embedded provider catalog into a working local
// configuration. It reports which catalog models this build can actually run
// (each model names a protocol manifest provider id), verifies an API key
// against the provider's OpenAI-compatible /v1/models endpoint, and writes the
// matching vivat providers plus capability defaults into config.json.
//
// The catalog is only a template: base URLs, protocol ids and model keys are
// re-read from the embedded catalog at install time, never trusted from user
// input.
package onboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/manifests"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/providercatalog"
	"github.com/vivat-ai/vivat/internal/version"
)

// Model is one catalog model with this build's support verdict.
type Model struct {
	Key               string `json:"modelKey"`
	ProviderModelKey  string `json:"providerModelKey"`
	DisplayName       string `json:"displayName"`
	Capability        string `json:"capability"`
	Protocol          string `json:"protocol"`
	Description       string `json:"description,omitempty"`
	Supported         bool   `json:"supported"`
	UnsupportedReason string `json:"unsupportedReason,omitempty"`
}

// Provider is a catalog provider ready for onboarding.
type Provider struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
	Website string `json:"website,omitempty"`
	// BaseURL is the API base URL for model inference and tool calls
	// (catalog connection.baseUrl, e.g. https://api.vivat-ai.com).
	BaseURL string `json:"baseUrl"`
	// PortalURL is the account/portal origin used for browser approval and
	// API key management (e.g. https://vivat-ai.com).
	PortalURL string                   `json:"portalUrl,omitempty"`
	KeyGuide  providercatalog.KeyGuide `json:"keyGuide"`
	Models    []Model                  `json:"models"`
}

type protocolInfo struct {
	meta    protocol.Metadata
	baseURL string
}

type manifestProviders struct {
	Contributes struct {
		Providers []struct {
			ID      string `json:"id"`
			BaseURL string `json:"baseUrl"`
		} `json:"providers"`
	} `json:"contributes"`
}

// protocolInfos indexes every available manifest provider by its id with its
// metadata and declared default base URL.
func protocolInfos() map[string]protocolInfo {
	out := map[string]protocolInfo{}
	list, err := manifests.List()
	if err != nil {
		return out
	}
	for _, m := range list {
		if m.Error != "" || len(m.Data) == 0 {
			continue
		}
		adapters, err := protocol.LoadInstalledProviders(m.Data, nil)
		if err != nil {
			continue
		}
		var parsed manifestProviders
		_ = json.Unmarshal(m.Data, &parsed)
		bases := map[string]string{}
		for _, p := range parsed.Contributes.Providers {
			bases[strings.TrimSpace(p.ID)] = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		}
		for _, a := range adapters {
			md := a.Metadata()
			if md.ID == "" {
				continue
			}
			out[md.ID] = protocolInfo{meta: md, baseURL: bases[md.ID]}
		}
	}
	return out
}

func hasCapability(caps []protocol.Capability, want protocol.Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func modelSupport(entry providercatalog.Model, infos map[string]protocolInfo) (bool, string) {
	proto := strings.TrimSpace(entry.Protocol)
	info, ok := infos[proto]
	if !ok {
		return false, "当前版本不支持该模型协议（缺少协议清单 " + proto + "）"
	}
	if !info.meta.Enabled || info.meta.UnavailableReason != "" {
		return false, "协议暂不可用"
	}
	if want := protocol.Capability(strings.TrimSpace(entry.Capability)); want != "" && !hasCapability(info.meta.Categories, want) {
		return false, "模型能力与协议不匹配"
	}
	return true, ""
}

func providerView(p providercatalog.Provider, infos map[string]protocolInfo) Provider {
	view := Provider{
		ID:       p.ID,
		Name:     p.Name,
		Summary:  p.Summary,
		Website:  p.Website,
		BaseURL:  strings.TrimRight(strings.TrimSpace(p.Connection.BaseURL), "/"),
		KeyGuide: p.KeyGuide,
		Models:   make([]Model, 0, len(p.Models)),
	}
	portal := strings.TrimRight(strings.TrimSpace(p.KeyGuide.URL), "/")
	if portal == "" {
		portal = strings.TrimRight(strings.TrimSpace(p.Website), "/")
	}
	if portal == "" {
		portal = view.BaseURL
	}
	view.PortalURL = portal
	if view.KeyGuide.Steps == nil {
		view.KeyGuide.Steps = []string{}
	}
	for _, entry := range p.Models {
		m := Model{
			Key:              entry.ModelKey,
			ProviderModelKey: entry.ProviderModelKey,
			DisplayName:      entry.DisplayName,
			Capability:       entry.Capability,
			Protocol:         entry.Protocol,
			Description:      entry.Description,
		}
		m.Supported, m.UnsupportedReason = modelSupport(entry, infos)
		view.Models = append(view.Models, m)
	}
	return view
}

// Providers returns every active catalog provider with per-model support.
func Providers(now time.Time) []Provider {
	catalog := providercatalog.Builtin()
	if catalog == nil {
		return nil
	}
	infos := protocolInfos()
	active := catalog.Active(now)
	out := make([]Provider, 0, len(active))
	for _, p := range active {
		out = append(out, providerView(p, infos))
	}
	return out
}

// FindProvider looks up one catalog provider by id.
func FindProvider(id string, now time.Time) (Provider, bool) {
	id = strings.TrimSpace(id)
	for _, p := range Providers(now) {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// UserAgent identifies vivat to the gateway (some gateways reject generic
// library user agents).
func UserAgent() string {
	v := strings.TrimSpace(version.Version)
	if v == "" {
		v = "dev"
	}
	return "vivat/" + v
}

// VerifyResult compares the catalog models with what the key can see upstream.
type VerifyResult struct {
	UpstreamModelCount int      `json:"upstreamModelCount"`
	AvailableModels    []string `json:"availableModels"`
	MissingModels      []string `json:"missingModels"`
	UpstreamModels     []string `json:"upstreamModels,omitempty"`
}

// VerifyKey calls GET {gatewayBaseURL}/v1/models with the API key and reports
// which catalog models are present upstream.
func VerifyKey(ctx context.Context, client *http.Client, gatewayBaseURL, apiKey string, provider Provider) (*VerifyResult, error) {
	base := strings.TrimRight(strings.TrimSpace(gatewayBaseURL), "/")
	if base == "" {
		base = strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	}
	if base == "" {
		return nil, errors.New("缺少网关地址")
	}
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return nil, errors.New("缺少 API Key")
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent())
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接网关 %s：%w", base, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("校验 API Key 失败（HTTP %d）：%s", resp.StatusCode, apiErrorMessage(body, resp.Status))
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("解析 /v1/models 响应失败：%w", err)
	}
	upstream := map[string]bool{}
	names := make([]string, 0, len(payload.Data))
	for _, item := range payload.Data {
		id := strings.TrimPrefix(strings.TrimSpace(item.ID), "models/")
		if id == "" || upstream[id] {
			continue
		}
		upstream[id] = true
		names = append(names, id)
	}
	sort.Strings(names)
	result := &VerifyResult{
		UpstreamModelCount: len(names),
		AvailableModels:    []string{},
		MissingModels:      []string{},
		UpstreamModels:     names,
	}
	for _, m := range provider.Models {
		target := strings.TrimPrefix(strings.TrimSpace(firstNonEmpty(m.ProviderModelKey, m.Key)), "models/")
		if upstream[target] {
			result.AvailableModels = append(result.AvailableModels, m.Key)
		} else {
			result.MissingModels = append(result.MissingModels, m.Key)
		}
	}
	return result, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func apiErrorMessage(body []byte, fallback string) string {
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil && strings.TrimSpace(payload.Error.Message) != "" {
		if code := strings.TrimSpace(payload.Error.Code); code != "" {
			return payload.Error.Message + "（" + code + "）"
		}
		return payload.Error.Message
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		if fallback == "" {
			return "无响应内容"
		}
		return fallback
	}
	if len(text) > 240 {
		text = text[:240] + "…"
	}
	return text
}

// InstallOptions selects what to import from one catalog provider.
type InstallOptions struct {
	// ProviderID is the catalog provider id (e.g. "vivat-api").
	ProviderID string
	// APIKey is the provider credential written to each created provider.
	APIKey string
	// ModelKeys is the explicit catalog model subset; empty means every
	// supported model.
	ModelKeys []string
	// BaseURL optionally overrides the catalog gateway origin (self-hosted
	// gateways). Prefix suffixes declared by protocol manifests (e.g. /ark)
	// are preserved.
	BaseURL string
	// Models optionally overrides the catalog provider's model list (used when
	// the model catalog is fetched online from the gateway).
	Models []Model
}

// InstalledProvider describes one provider entry written to config.json.
type InstalledProvider struct {
	ID       string   `json:"id"`
	Protocol string   `json:"protocol"`
	Models   []string `json:"models"`
	BaseURL  string   `json:"baseUrl,omitempty"`
	Created  bool     `json:"created"`
}

// InstallResult summarizes what Install wrote.
type InstallResult struct {
	ProviderID string              `json:"providerId"`
	Providers  []InstalledProvider `json:"providers"`
	ModelCount int                 `json:"modelCount"`
	Defaults   map[string]string   `json:"defaults,omitempty"`
}

// preferredDefaults picks a sensible default model per capability when the
// preferred one was imported.
var preferredDefaults = map[string]string{
	"text":  "dashscope/qwen3.8-flash",
	"image": "volcengine/doubao-seedream-5-0-flash-260915",
	"video": "volcengine/doubao-seedance-2-0-mini-260615",
	"audio": "volcengine/doubao-seed-audio-1-5-261128",
}

// Install writes the selected catalog models into cfg as one provider per
// catalog protocol plus models.defaults. It does not save cfg; the caller
// persists it.
func Install(cfg *config.Config, opts InstallOptions) (*InstallResult, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}
	id := strings.TrimSpace(opts.ProviderID)
	if id == "" {
		return nil, errors.New("需要服务商 id")
	}
	provider, ok := FindProvider(id, time.Now())
	if !ok {
		return nil, fmt.Errorf("服务商目录里没有 %q", id)
	}
	if len(opts.Models) > 0 {
		provider.Models = opts.Models
	}
	key := strings.TrimSpace(opts.APIKey)
	if key == "" {
		return nil, errors.New("需要 API Key")
	}

	supported := make(map[string]Model, len(provider.Models))
	ordered := make([]Model, 0, len(provider.Models))
	all := make(map[string]Model, len(provider.Models))
	for _, m := range provider.Models {
		all[m.Key] = m
		if m.Supported {
			supported[m.Key] = m
			ordered = append(ordered, m)
		}
	}

	chosen := make([]Model, 0, len(ordered))
	if len(opts.ModelKeys) == 0 {
		chosen = append(chosen, ordered...)
	} else {
		seen := map[string]bool{}
		for _, raw := range opts.ModelKeys {
			k := strings.TrimSpace(raw)
			if k == "" || seen[k] {
				continue
			}
			m, ok := supported[k]
			if !ok {
				if pm, exists := all[k]; exists {
					return nil, fmt.Errorf("模型 %s 暂不支持：%s", k, pm.UnsupportedReason)
				}
				return nil, fmt.Errorf("模型 %s 不在 %s 的目录中", k, id)
			}
			seen[k] = true
			chosen = append(chosen, m)
		}
	}
	if len(chosen) == 0 {
		return nil, fmt.Errorf("%s 没有可导入的模型（当前版本缺少对应协议清单）", id)
	}

	infos := protocolInfos()
	catalogBase := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	override := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")

	// Group selected models by protocol; each protocol becomes one provider
	// entry whose id equals the protocol id (e.g. vivat-api-chat).
	type group struct {
		protocol string
		models   []string
	}
	order := make([]string, 0)
	groups := map[string]*group{}
	for _, m := range chosen {
		g := groups[m.Protocol]
		if g == nil {
			g = &group{protocol: m.Protocol}
			groups[m.Protocol] = g
			order = append(order, m.Protocol)
		}
		g.models = append(g.models, m.Key)
	}

	if cfg.Providers == nil {
		cfg.Providers = map[string]config.Provider{}
	}
	if cfg.Models.Defaults == nil {
		cfg.Models.Defaults = map[string]string{}
	}

	result := &InstallResult{ProviderID: id, Defaults: map[string]string{}}
	for _, proto := range order {
		g := groups[proto]
		pid := proto
		existing, exists := cfg.Providers[pid]
		p := existing
		p.Protocol = proto
		p.APIKey = key
		p.Models = append([]string{}, g.models...)
		base := ""
		if override != "" {
			base = override + gatewayPathSuffix(infos[proto].baseURL, catalogBase)
			p.BaseURL = base
		}
		cfg.Providers[pid] = p
		result.Providers = append(result.Providers, InstalledProvider{
			ID: pid, Protocol: proto, Models: append([]string{}, g.models...), BaseURL: base, Created: !exists,
		})
		result.ModelCount += len(g.models)
	}

	byCapability := map[string][]Model{}
	capabilityOrder := make([]string, 0)
	for _, m := range chosen {
		if _, seen := byCapability[m.Capability]; !seen {
			capabilityOrder = append(capabilityOrder, m.Capability)
		}
		byCapability[m.Capability] = append(byCapability[m.Capability], m)
	}
	for _, capability := range capabilityOrder {
		models := byCapability[capability]
		pick := models[0]
		if preferred, ok := preferredDefaults[capability]; ok {
			for _, m := range models {
				if m.Key == preferred {
					pick = m
					break
				}
			}
		}
		p := cfg.Providers[pick.Protocol]
		if p.Defaults == nil {
			p.Defaults = map[string]string{}
		}
		p.Defaults[capability] = pick.Key
		cfg.Providers[pick.Protocol] = p
		qualified := pick.Protocol + "/" + pick.Key
		cfg.Models.Defaults[capability] = qualified
		result.Defaults[capability] = qualified
	}
	return result, nil
}

// gatewayPathSuffix keeps the path part a protocol manifest adds beyond the
// catalog gateway origin (e.g. https://api.vivat-ai.com/ark -> "/ark").
func gatewayPathSuffix(protocolBase, catalogBase string) string {
	protocolBase = strings.TrimRight(strings.TrimSpace(protocolBase), "/")
	if protocolBase == "" || catalogBase == "" {
		return ""
	}
	if protocolBase == catalogBase {
		return ""
	}
	if strings.HasPrefix(protocolBase, catalogBase+"/") {
		return strings.TrimPrefix(protocolBase, catalogBase)
	}
	if u, err := url.Parse(protocolBase); err == nil {
		return strings.TrimRight(u.Path, "/")
	}
	return ""
}
