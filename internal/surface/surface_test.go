package surface

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func testConfig() *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"ark-main": {Protocol: "volcengine-ark-video", Models: []string{"seedream-5-lite", "seedance-pro"}},
			"deepseek": {Protocol: "deepseek-chat", Models: []string{"deepseek-chat"}},
		},
		Models: config.Models{
			Aliases:  map[string]string{"fast": "ark-main/seedream-5-lite", "slow": "ark-main/seedance-pro"},
			Defaults: map[string]string{"image": "ark-main/seedream-5-lite", "text": "deepseek-chat"},
		},
	}
}

func names(tools []toolbox.Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func TestValidateErrors(t *testing.T) {
	cfg := testConfig()
	cases := []struct {
		name    string
		surface config.Surface
		want    string
	}{
		{"Bad_Name", config.Surface{}, "invalid surface name"},
		{"ok", config.Surface{Tools: config.SurfaceTools{Packs: []string{"no-such-pack"}}}, "unknown pack"},
		{"ok", config.Surface{Tools: config.SurfaceTools{Include: []string{"no_such_tool"}}}, "unknown tool"},
		{"ok", config.Surface{Tools: config.SurfaceTools{Exclude: []string{"nope"}}}, "unknown tool"},
		{"ok", config.Surface{Models: config.SurfaceModels{Providers: []string{"ghost"}}}, "not configured"},
		{"ok", config.Surface{Models: config.SurfaceModels{Allow: []string{"[bad"}}}, "invalid model pattern"},
		{"ok", config.Surface{Models: config.SurfaceModels{Providers: []string{"ark-main"}, Allow: []string{"seedream-5-lite"}, Defaults: map[string]string{"text": "deepseek-chat"}}}, "not allowed"},
		{"ok", config.Surface{Models: config.SurfaceModels{Providers: []string{"deepseek"}, Defaults: map[string]string{"image": "ark-main/seedream-5-lite"}}}, "not allowed"},
		{"ok", config.Surface{Models: config.SurfaceModels{Allow: []string{"seedream-5-lite"}, Defaults: map[string]string{"image": "ark-main/seedance-pro"}}}, "not allowed"},
		{"ok", config.Surface{Policy: config.SurfacePolicy{MaxSchemaBytes: -1}}, "maxSchemaBytes"},
	}
	for _, tc := range cases {
		err := Validate(tc.name, tc.surface, cfg)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Validate(%q, %+v) err = %v, want contains %q", tc.name, tc.surface, err, tc.want)
		}
	}
	// Valid definitions pass, including an alias resolving inside the allowlist
	// and a provider-scoped glob.
	valid := []config.Surface{
		{},
		{Tools: config.SurfaceTools{Packs: []string{"video-editor", "vivat_doctor"}, Include: []string{"vivat_generate"}, Exclude: []string{"vivat_config"}}},
		{Models: config.SurfaceModels{Providers: []string{"ark-main"}, Allow: []string{"seedance-*"}}},
		{Models: config.SurfaceModels{Providers: []string{"ark-main"}, Allow: []string{"ark-main/seedream-5-lite"}, Defaults: map[string]string{"image": "fast"}}},
	}
	for i, s := range valid {
		if err := Validate("ok", s, cfg); err != nil {
			t.Fatalf("valid case %d rejected: %v", i, err)
		}
	}
}

func TestResolveTools(t *testing.T) {
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"edit": {Tools: config.SurfaceTools{Packs: []string{"assets"}, Include: []string{"vivat_generate"}, Exclude: []string{"vivat_asset"}}},
		"core": {Tools: config.SurfaceTools{Packs: []string{"core"}}},
	}
	res, err := Resolve(cfg, "edit", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(res.Tools); !reflect.DeepEqual(got, []string{"vivat_generate"}) {
		t.Fatalf("edit tools = %v", got)
	}
	if res.Bytes <= 0 {
		t.Fatalf("bytes = %d", res.Bytes)
	}

	// Disabled tools are dropped everywhere, including include.
	cfg.Tools.Disabled = []string{"vivat_generate"}
	res, err = Resolve(cfg, "edit", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 0 {
		t.Fatalf("disabled include leaked: %v", names(res.Tools))
	}
	cfg.Tools.Disabled = nil

	// core resolves to the same ordered set as toolbox.Resolve(core).
	base, err := toolbox.Resolve([]string{"core"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err = Resolve(cfg, "core", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names(res.Tools), names(base)) {
		t.Fatalf("core surface = %v, want %v", names(res.Tools), names(base))
	}
}

func TestResolveBudget(t *testing.T) {
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"tiny": {Tools: config.SurfaceTools{Packs: []string{"generate"}}, Policy: config.SurfacePolicy{MaxSchemaBytes: 10}},
		"big":  {Tools: config.SurfaceTools{Packs: []string{"generate"}}, Policy: config.SurfacePolicy{MaxSchemaBytes: 1 << 20}},
	}
	_, err := Resolve(cfg, "tiny", toolbox.Capabilities{})
	if err == nil || !strings.Contains(err.Error(), "over maxSchemaBytes 10") {
		t.Fatalf("budget err = %v", err)
	}
	res, err := Resolve(cfg, "big", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	if res.MaxSchemaBytes != 1<<20 || res.Bytes == 0 {
		t.Fatalf("budget fields: %+v", res)
	}
	if _, err := Resolve(cfg, "missing", toolbox.Capabilities{}); !IsUnknownSurface(err) {
		t.Fatalf("unknown surface err = %v", err)
	}
}

func TestNarrowConfig(t *testing.T) {
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"s": {Models: config.SurfaceModels{
			Providers: []string{"ark-main"},
			Allow:     []string{"seedream-5-lite", "seedance-*"},
			Defaults:  map[string]string{"image": "ark-main/seedance-pro", "text": "ark-main/seedream-5-lite"},
		}},
	}
	view, err := NarrowConfig(cfg, "s")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Providers) != 1 || view.Providers["ark-main"].Protocol != "volcengine-ark-video" {
		t.Fatalf("providers view = %+v", view.Providers)
	}
	if view.Models.Defaults["image"] != "ark-main/seedance-pro" || view.Models.Defaults["text"] != "ark-main/seedream-5-lite" {
		t.Fatalf("defaults view = %+v", view.Models.Defaults)
	}
	if view.Models.Aliases["fast"] != "ark-main/seedream-5-lite" {
		t.Fatalf("aliases dropped: %+v", view.Models.Aliases)
	}
	// The input config is untouched.
	if len(cfg.Providers) != 2 || cfg.Models.Defaults["image"] != "ark-main/seedream-5-lite" || cfg.Models.Defaults["text"] != "deepseek-chat" {
		t.Fatalf("input config mutated: %+v", cfg)
	}
}

func TestAllowModel(t *testing.T) {
	cases := []struct {
		allow    []string
		provider string
		model    string
		want     bool
	}{
		{nil, "ark-main", "anything", true},
		{[]string{"seedance-*"}, "ark-main", "seedance-pro", true},
		{[]string{"seedance-*"}, "ark-main", "seedream-5-lite", false},
		{[]string{"ark-main/*"}, "ark-main", "seedance-pro", true},
		{[]string{"ark-main/*"}, "deepseek", "deepseek-chat", false},
		{[]string{"ark-main/seedance-*"}, "ark-main", "seedance-pro", true},
		{[]string{"ark-main/seedance-*"}, "ark-main", "seedream-5-lite", false},
		{[]string{"*"}, "deepseek", "deepseek-chat", true},
	}
	for _, tc := range cases {
		if got := AllowModel(tc.allow, tc.provider, tc.model); got != tc.want {
			t.Fatalf("AllowModel(%v, %q, %q) = %v, want %v", tc.allow, tc.provider, tc.model, got, tc.want)
		}
	}
}

func TestResolveTargetWithSurface(t *testing.T) {
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"s": {Models: config.SurfaceModels{Providers: []string{"ark-main"}, Allow: []string{"seedream-5-lite"}}},
	}
	setActive("s")
	t.Cleanup(Reset)

	// Defaults resolve inside the surface.
	p, m, err := ResolveTarget(cfg, protocol.CapabilityImage, "", "")
	if err != nil || p != "ark-main" || m != "seedream-5-lite" {
		t.Fatalf("default target = %s/%s (%v)", p, m, err)
	}
	// Alias whose target is allowed.
	if p, m, err := ResolveTarget(cfg, protocol.CapabilityImage, "", "fast"); err != nil || p != "ark-main" || m != "seedream-5-lite" {
		t.Fatalf("alias target = %s/%s (%v)", p, m, err)
	}
	// Model outside the allowlist.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityImage, "", "seedance-pro"); err == nil || !strings.Contains(err.Error(), `model "seedance-pro" is not allowed by surface "s"`) || !strings.Contains(err.Error(), "seedream-5-lite") {
		t.Fatalf("disallowed model err = %v", err)
	}
	// Alias whose target is disallowed.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityImage, "", "slow"); err == nil || !strings.Contains(err.Error(), "not allowed by surface") {
		t.Fatalf("disallowed alias err = %v", err)
	}
	// Explicit provider outside the allowlist.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityText, "deepseek", "deepseek-chat"); err == nil || !strings.Contains(err.Error(), `provider "deepseek" is not allowed by surface "s"`) || !strings.Contains(err.Error(), "allowed: ark-main") {
		t.Fatalf("disallowed provider err = %v", err)
	}
	// <provider>/<model> form without --provider.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityText, "", "deepseek/deepseek-chat"); err == nil || !strings.Contains(err.Error(), `provider "deepseek" is not allowed by surface "s"`) {
		t.Fatalf("disallowed provider/model err = %v", err)
	}
	// Default model outside the surface reports the concrete target.
	if _, _, err := ResolveTarget(cfg, protocol.CapabilityText, "", ""); err == nil || !strings.Contains(err.Error(), "not allowed by surface") || !strings.Contains(err.Error(), "deepseek/deepseek-chat") {
		t.Fatalf("disallowed default err = %v", err)
	}

	// Unbound: transparent passthrough to gen.ResolveTarget.
	Reset()
	if p, m, err := ResolveTarget(cfg, protocol.CapabilityText, "", ""); err != nil || p != "deepseek" || m != "deepseek-chat" {
		t.Fatalf("unbound target = %s/%s (%v)", p, m, err)
	}
}

func TestFromArgs(t *testing.T) {
	cases := []struct {
		args []string
		name string
		rest []string
	}{
		{[]string{"gen", "image", "--surface", "x"}, "x", []string{"gen", "image"}},
		{[]string{"--surface=x", "tools", "ls"}, "x", []string{"tools", "ls"}},
		{[]string{"gen", "--surface", "a", "--surface", "b"}, "b", []string{"gen"}},
		{[]string{"gen", "--", "--surface", "x"}, "", []string{"gen", "--", "--surface", "x"}},
		{[]string{"tools", "ls"}, "", []string{"tools", "ls"}},
		{[]string{"gen", "--surface"}, "", []string{"gen"}},
	}
	for _, tc := range cases {
		name, rest := FromArgs(tc.args)
		if name != tc.name || !reflect.DeepEqual(rest, tc.rest) {
			t.Fatalf("FromArgs(%v) = %q, %v; want %q, %v", tc.args, name, rest, tc.name, tc.rest)
		}
	}
}

func TestBindAndLoad(t *testing.T) {
	t.Setenv("VIVAT_HOME", t.TempDir())
	t.Cleanup(Reset)
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"s": {Tools: config.SurfaceTools{Packs: []string{"assets"}}, Models: config.SurfaceModels{Providers: []string{"ark-main"}}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := Bind("nope"); err == nil || !strings.Contains(err.Error(), "unknown surface") {
		t.Fatalf("Bind(nope) err = %v", err)
	}
	if Active() != "" {
		t.Fatalf("active after failed bind = %q", Active())
	}
	if err := Bind("s"); err != nil {
		t.Fatal(err)
	}
	if Active() != "s" {
		t.Fatalf("active = %q", Active())
	}
	view, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Providers) != 1 {
		t.Fatalf("bound Load providers = %d", len(view.Providers))
	}
	Reset()
	raw, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Providers) != 2 {
		t.Fatalf("unbound Load providers = %d", len(raw.Providers))
	}
}

func TestConfigWritesAllowed(t *testing.T) {
	t.Cleanup(Reset)
	yes, no := true, false
	cfg := &config.Config{Tools: config.ToolsConfig{AllowConfig: false}}
	// unbound: global only
	if ConfigWritesAllowed(cfg) {
		t.Fatal("unbound global false must deny")
	}
	cfg.Tools.AllowConfig = true
	if !ConfigWritesAllowed(cfg) {
		t.Fatal("unbound global true must allow")
	}
	cfg.Surfaces = map[string]config.Surface{
		"off": {Policy: config.SurfacePolicy{AllowConfig: &no}},
		"on":  {Policy: config.SurfacePolicy{AllowConfig: &yes}},
		"nil": {},
	}
	setActive("off")
	if ConfigWritesAllowed(cfg) {
		t.Fatal("surface false must deny")
	}
	setActive("nil")
	if !ConfigWritesAllowed(cfg) {
		t.Fatal("surface unset must inherit global true")
	}
	cfg.Tools.AllowConfig = false
	setActive("on")
	if ConfigWritesAllowed(cfg) {
		t.Fatal("surface true must never widen a global false")
	}
	setActive("nil")
	if ConfigWritesAllowed(cfg) {
		t.Fatal("global false must deny even with surface unset")
	}
}

func TestProjectModelPlane(t *testing.T) {
	cfg := testConfig()
	cfg.Surfaces = map[string]config.Surface{
		"p": {
			Tools: config.SurfaceTools{Packs: []string{"generate"}},
			Models: config.SurfaceModels{
				Providers: []string{"ark-main"},
				Allow:     []string{"seedream-5-lite", "seedance-*"},
				Defaults:  map[string]string{"image": "ark-main/seedream-5-lite"},
			},
		},
	}
	res, err := Resolve(cfg, "p", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	var gen0 toolbox.Tool
	for _, tool := range res.Tools {
		if tool.Name == "vivat_generate" {
			gen0 = tool
		}
	}
	if gen0.Name == "" {
		t.Fatal("vivat_generate not resolved")
	}
	props := gen0.InputSchema["properties"].(map[string]any)
	provDesc, _ := props["provider"].(map[string]any)["description"].(string)
	if !strings.Contains(provDesc, `surface "p" allows providers: ark-main`) {
		t.Fatalf("provider description not projected: %q", provDesc)
	}
	modelDesc, _ := props["model"].(map[string]any)["description"].(string)
	if !strings.Contains(modelDesc, `surface "p" allows models: seedream-5-lite, seedance-*`) ||
		!strings.Contains(modelDesc, "defaults: image=ark-main/seedream-5-lite") {
		t.Fatalf("model description not projected: %q", modelDesc)
	}
	// The catalog definition is untouched.
	for _, tool := range toolbox.Catalog() {
		if tool.Name == "vivat_generate" {
			raw := tool.InputSchema["properties"].(map[string]any)["provider"].(map[string]any)["description"].(string)
			if strings.Contains(raw, "surface") {
				t.Fatalf("catalog mutated by projection: %q", raw)
			}
		}
	}
	// Deterministic: resolving twice yields identical bytes.
	res2, err := Resolve(cfg, "p", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Bytes != res2.Bytes {
		t.Fatalf("projection not deterministic: %d vs %d", res.Bytes, res2.Bytes)
	}
	// A surface without model narrowing leaves descriptions unchanged.
	cfg.Surfaces["plain"] = config.Surface{Tools: config.SurfaceTools{Packs: []string{"generate"}}}
	plain, err := Resolve(cfg, "plain", toolbox.Capabilities{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range plain.Tools {
		if tool.Name == "vivat_generate" {
			d := tool.InputSchema["properties"].(map[string]any)["provider"].(map[string]any)["description"].(string)
			if strings.Contains(d, "surface") {
				t.Fatalf("plain surface projected a suffix: %q", d)
			}
		}
	}
}
