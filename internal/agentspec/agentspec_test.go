package agentspec

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/agent"
	"github.com/vivat-ai/vivat/internal/agentllm"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func writeRaw(home, id, content string) error {
	if err := os.MkdirAll(StoreDir(home), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(StoreDir(home), id+".json"), []byte(content), 0o644)
}

func testCfg() *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"p": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}, Defaults: map[string]string{"text": "m"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
	}
}

func audioCfg() *config.Config {
	cfg := testCfg()
	cfg.Providers["ark"] = config.Provider{Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}}
	return cfg
}

func toolSet(def *agent.Definition) map[string]bool {
	out := map[string]bool{}
	for _, b := range def.Tools {
		out[b.Name] = true
	}
	return out
}

func toolBytes(def *agent.Definition) int {
	total := 0
	for _, b := range def.Tools {
		data, _ := json.Marshal(b.Tool)
		total += len(data)
	}
	return total
}

func TestResolveBuiltinsAndPolicy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := testCfg()

	def, err := ResolveSpec(cfg, home, "default", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if def.Provider != "p" || def.Model != "m" {
		t.Fatalf("model = %s/%s", def.Provider, def.Model)
	}
	if def.Policy.Spend != "ask" || def.Policy.Write != "ask" {
		t.Fatalf("policy = %+v", def.Policy)
	}
	if def.Limits.MaxSteps != agent.DefaultMaxSteps || def.Limits.ContextBudgetTokens != agent.DefaultContextBudgetTokens || def.Limits.ToolTimeoutSec != 1800 {
		t.Fatalf("limits = %+v", def.Limits)
	}
	tools := toolSet(def)
	for _, name := range []string{"vivat_generate", "vivat_understand", "vivat_asset", "vivat_timeline", "vivat_config", "vivat_doctor"} {
		if !tools[name] {
			t.Errorf("default tools missing %s", name)
		}
	}
	for _, b := range []string{"memory", "skill", "note", "session_search", "report"} {
		if !tools[b] {
			t.Errorf("default builtin missing %s", b)
		}
	}
	names := map[string]bool{}
	for _, s := range def.Prompt.Skills {
		names[s.Name] = true
	}
	if !names["vivat-workflow"] || !names["timeline-editing"] {
		t.Fatalf("default skill catalog = %v", names)
	}
	if names["seed-audio-1-5"] {
		t.Fatalf("no audio model configured; seed-audio-1-5 must not be in the catalog: %v", names)
	}
	defaultBytes := toolBytes(def)

	editor, err := ResolveSpec(cfg, home, "editor", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatalf("editor: %v", err)
	}
	etools := toolSet(editor)
	for _, name := range []string{"vivat_timeline", "vivat_project", "vivat_asset", "vivat_models", "vivat_recording", "vivat_video", "vivat_image"} {
		if !etools[name] {
			t.Errorf("editor tools missing %s", name)
		}
	}
	for _, name := range []string{"vivat_generate", "vivat_understand", "vivat_ask", "vivat_config", "vivat_doctor", "vivat_voices", "vivat_task"} {
		if etools[name] {
			t.Errorf("editor tools should not include %s", name)
		}
	}
	if editor.Policy.Spend != "deny" || editor.Policy.Write != "ask" {
		t.Fatalf("editor policy = %+v", editor.Policy)
	}
	if len(editor.Prompt.Skills) != 0 {
		t.Fatalf("editor catalog should be empty (timeline-editing is preloaded): %+v", editor.Prompt.Skills)
	}
	if len(editor.Prompt.Preloaded) != 1 || editor.Prompt.Preloaded[0].Name != "timeline-editing" || !strings.Contains(editor.Prompt.Preloaded[0].Body, "Timeline editing") {
		t.Fatalf("editor preloaded = %+v", editor.Prompt.Preloaded)
	}
	editorBytes := toolBytes(editor)
	if editorBytes >= defaultBytes {
		t.Fatalf("editor schema bytes %d should be smaller than default %d", editorBytes, defaultBytes)
	}

	analyst, err := ResolveSpec(cfg, home, "analyst", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatalf("analyst: %v", err)
	}
	atools := toolSet(analyst)
	for _, name := range []string{"vivat_understand", "vivat_ask", "vivat_recording", "vivat_asset", "vivat_models"} {
		if !atools[name] {
			t.Errorf("analyst tools missing %s", name)
		}
	}
	for _, name := range []string{"vivat_timeline", "vivat_generate", "vivat_image", "vivat_video", "vivat_config"} {
		if atools[name] {
			t.Errorf("analyst tools should not include %s", name)
		}
	}
	if analyst.Policy.Spend != "ask" || analyst.Policy.Write != "deny" {
		t.Fatalf("analyst policy = %+v", analyst.Policy)
	}
	analystBytes := toolBytes(analyst)
	if analystBytes >= editorBytes {
		t.Fatalf("analyst schema bytes %d should be smaller than editor %d", analystBytes, editorBytes)
	}
	t.Logf("tool schema bytes: default=%d editor=%d analyst=%d", defaultBytes, editorBytes, analystBytes)

	// The time-limited skill tool is restricted to the analyst's selected skills.
	for _, b := range analyst.Tools {
		if b.Name == "skill" {
			if out, isErr := b.Execute(t.Context(), map[string]any{"name": "vivat-workflow"}); isErr {
				t.Fatalf("analyst should load vivat-workflow: %s", out)
			}
			if out, isErr := b.Execute(t.Context(), map[string]any{"name": "timeline-editing"}); !isErr || !strings.Contains(out, "not enabled") {
				t.Fatalf("analyst should not load timeline-editing: %s (err=%v)", out, isErr)
			}
		}
	}
}

func TestSkillCatalogFollowsConfiguredModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := audioCfg()
	def, err := ResolveSpec(cfg, home, "default", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range def.Prompt.Skills {
		if s.Name == "seed-audio-1-5" {
			found = true
			if !strings.Contains(s.AppliesTo, "volcengine-ark-audio") {
				t.Fatalf("catalog scope hint = %q", s.AppliesTo)
			}
		}
		if s.Name == "seed-audio-dubbing" || s.Name == "doubao-tts" {
			t.Fatalf("unmatched scoped skill should not be in the catalog: %s", s.Name)
		}
	}
	if !found {
		t.Fatalf("seed-audio-1-5 should be catalogued when its model is configured: %+v", def.Prompt.Skills)
	}

	// An explicit include of a scoped skill with no matching configured model
	// is allowed (user intent) but flagged with a warning.
	inc := &Spec{ID: "aud", Skills: SkillsSpec{Include: []string{"seed-audio-1-5"}}}
	cfg2 := testCfg()
	def2, err := Resolve(cfg2, home, inc, ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if len(def2.Warnings) == 0 || !strings.Contains(strings.Join(def2.Warnings, "|"), "no configured model matches") {
		t.Fatalf("expected scoped-skill warning without audio model, got %v", def2.Warnings)
	}
	// With the audio model configured the explicit include matches (no warning).
	def3, err := Resolve(cfg, home, inc, ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if len(def3.Warnings) != 0 {
		t.Fatalf("unexpected warnings with matching model: %v", def3.Warnings)
	}
}

func TestExtendsMergeAndCycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	maxSteps9 := 9
	maxCost := 2.5
	base := Spec{
		ID: "base", Extends: "editor", Instructions: "BASE RULE",
		Limits: &LimitsSpec{MaxSteps: &maxSteps9},
	}
	if _, err := Save(home, base); err != nil {
		t.Fatal(err)
	}
	child := Spec{
		ID: "child", Extends: "base", Name: "Child", Instructions: "CHILD RULE",
		Limits: &LimitsSpec{MaxCost: &maxCost},
	}
	if _, err := Save(home, child); err != nil {
		t.Fatal(err)
	}
	def, err := ResolveSpec(testCfg(), home, "child", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if def.Policy.Spend != "deny" || def.Policy.Write != "ask" {
		t.Fatalf("policy not inherited from editor: %+v", def.Policy)
	}
	if def.Limits.MaxSteps != 9 || def.Limits.MaxCost != 2.5 {
		t.Fatalf("limits merge = %+v", def.Limits)
	}
	if def.Prompt.Instructions != "BASE RULE\n\nCHILD RULE" {
		t.Fatalf("instructions merge = %q", def.Prompt.Instructions)
	}
	if def.SpecName != "Child" {
		t.Fatalf("name = %q", def.SpecName)
	}
	tools := toolSet(def)
	if !tools["vivat_timeline"] || tools["vivat_generate"] {
		t.Fatalf("editor tools not inherited: %v", tools)
	}
	preloaded := def.Prompt.Preloaded
	if len(preloaded) != 1 || preloaded[0].Name != "timeline-editing" {
		t.Fatalf("skills not inherited from editor: %+v", def.Prompt.Preloaded)
	}

	// Extends cycle is rejected.
	cycA := Spec{ID: "a", Extends: "b"}
	cycB := Spec{ID: "b", Extends: "a"}
	if _, err := Save(home, cycA); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(home, cycB); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := LoadMerged(home, "a"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle error = %v", err)
	}
	// Unknown extends parent is a clear error.
	if _, err := Save(home, Spec{ID: "orphan", Extends: "nope"}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := LoadMerged(home, "orphan"); err == nil || !strings.Contains(err.Error(), "unknown agent") {
		t.Fatalf("unknown parent error = %v", err)
	}
	// Strict decoding rejects unknown fields.
	if err := writeRaw(home, "typo", `{"id":"typo","toolz":{}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(home, "typo"); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("strict decode error = %v", err)
	}
}

func TestSurfaceCeilingAndModelScope(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := audioCfg()
	cfg.Surfaces = map[string]config.Surface{
		"narrow": {
			Tools:  config.SurfaceTools{Packs: []string{"assets", "models"}},
			Models: config.SurfaceModels{Providers: []string{"p"}, Allow: []string{"m"}},
		},
		"other": {Tools: config.SurfaceTools{Packs: []string{"assets"}}},
	}
	def, err := ResolveSpec(cfg, home, "editor", ResolveOptions{Home: home, Surface: "narrow", Platform: "cli"})
	if err != nil {
		t.Fatalf("resolve under surface: %v", err)
	}
	tools := toolSet(def)
	for _, n := range []string{"vivat_timeline", "vivat_project", "vivat_recording", "vivat_video", "vivat_image"} {
		if tools[n] {
			t.Errorf("tool %s leaked past the narrow surface ceiling", n)
		}
	}
	if !tools["vivat_asset"] || !tools["vivat_models"] {
		t.Fatalf("ceiling-allowed tools missing: %v", tools)
	}
	warns := strings.Join(def.Warnings, " | ")
	if !strings.Contains(warns, "not allowed by surface") {
		t.Fatalf("expected ceiling warnings, got %q", warns)
	}
	if def.Surface != "narrow" || def.Provider != "p" || def.Model != "m" {
		t.Fatalf("resolved model/surface = %s %s/%s", def.Surface, def.Provider, def.Model)
	}

	// A model outside the surface allowlist is refused.
	if _, err := ResolveSpec(cfg, home, "default", ResolveOptions{Home: home, Surface: "narrow", Platform: "cli", Provider: "ark", Model: "doubao-seed-audio-1-5-261128"}); err == nil {
		t.Fatal("model outside the surface allowlist should be refused")
	}

	// A spec naming a different surface than the bound one cannot widen/swap it.
	if _, err := Save(home, Spec{ID: "bad-surface", Surface: "other"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpec(cfg, home, "bad-surface", ResolveOptions{Home: home, Surface: "narrow", Platform: "cli"}); err == nil || !strings.Contains(err.Error(), "cannot be widened") {
		t.Fatalf("surface mismatch error = %v", err)
	}
	// With no bound surface the spec's own surface applies.
	def2, err := ResolveSpec(cfg, home, "bad-surface", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if def2.Surface != "other" {
		t.Fatalf("spec surface = %q", def2.Surface)
	}
	if tset := toolSet(def2); tset["vivat_generate"] || !tset["vivat_asset"] {
		t.Fatalf("spec surface tools = %v", tset)
	}
}

func TestUnknownNamesAreHardErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := testCfg()
	for _, tc := range []struct {
		name string
		spec Spec
		want string
	}{
		{"unknown tool", Spec{ID: "x", Tools: ToolsSpec{Include: []string{"vivat_nope"}}}, "unknown tool"},
		{"unknown pack", Spec{ID: "x", Tools: ToolsSpec{Packs: []string{"nope-pack"}}}, "unknown pack"},
		{"unknown skill include", Spec{ID: "x", Skills: SkillsSpec{Include: []string{"nope-skill"}}}, "unknown skill"},
		{"unknown skill preload", Spec{ID: "x", Skills: SkillsSpec{Preload: []string{"nope-skill"}}}, "unknown skill"},
		{"unknown skill exclude", Spec{ID: "x", Skills: SkillsSpec{Exclude: []string{"nope-skill"}}}, "unknown skill"},
	} {
		if _, err := Resolve(cfg, home, &tc.spec, ResolveOptions{Home: home, Platform: "cli"}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if _, err := ResolveSpec(cfg, home, "nope-agent", ResolveOptions{Home: home}); err == nil || !strings.Contains(err.Error(), "unknown agent") {
		t.Fatalf("unknown agent error = %v", err)
	}
	// No text model configured → driver model error.
	if _, err := ResolveSpec(&config.Config{}, home, "default", ResolveOptions{Home: home}); err == nil {
		t.Fatal("missing driver model should be a hard error")
	}
}

func TestLimitsOverridesAndPreloadConflict(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := testCfg()
	ms := 7
	cost := 3.0
	toolSec := 10
	stepSec := 5
	spec := Spec{
		ID: "limited", Tools: ToolsSpec{Include: []string{"vivat_models"}},
		Limits: &LimitsSpec{MaxSteps: &ms, MaxCost: &cost, ToolTimeoutSec: &toolSec, StepTimeoutSec: &stepSec},
		Policy: &PolicySpec{Spend: "deny"},
	}
	// Model pinned in the spec, then overridden by explicit run flags.
	spec.Model = ModelSpec{Provider: "p", Model: "m"}
	def, err := Resolve(cfg, home, &spec, ResolveOptions{Home: home, Platform: "cli", MaxSteps: 4, MaxCost: floatPtr(1.5)})
	if err != nil {
		t.Fatal(err)
	}
	if def.Limits.MaxSteps != 4 || def.Limits.MaxCost != 1.5 || def.Limits.ToolTimeoutSec != 10 || def.Limits.StepTimeoutSec != 5 {
		t.Fatalf("limits = %+v", def.Limits)
	}
	if def.Policy.Spend != "deny" || def.Policy.Write != "ask" {
		t.Fatalf("policy = %+v", def.Policy)
	}

	// Exclude + preload of the same skill is a configuration error.
	conflict := Spec{ID: "c", Skills: SkillsSpec{Exclude: []string{"timeline-editing"}, Preload: []string{"timeline-editing"}}}
	if _, err := Resolve(cfg, home, &conflict, ResolveOptions{Home: home, Platform: "cli"}); err == nil || !strings.Contains(err.Error(), "both excluded and preloaded") {
		t.Fatalf("preload conflict error = %v", err)
	}
	// Unknown policy values are rejected by Validate.
	bad := Spec{ID: "bad", Policy: &PolicySpec{Spend: "always"}}
	if _, err := Resolve(cfg, home, &bad, ResolveOptions{Home: home, Platform: "cli"}); err == nil || !strings.Contains(err.Error(), "ask or deny") {
		t.Fatalf("bad policy error = %v", err)
	}
}

func floatPtr(v float64) *float64 { return &v }

func TestExplainAndCompositionRecord(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := audioCfg()
	ex, err := ExplainSpec(cfg, home, "default", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Facts.Models != 2 || ex.ToolCount == 0 || ex.ToolBytes <= 0 || ex.PromptBytes <= 0 {
		t.Fatalf("explain = %+v", ex)
	}
	matched := ex.SkillMatches["seed-audio-1-5"]
	if len(matched) != 1 || matched[0] != "ark://doubao-seed-audio-1-5-261128" {
		t.Fatalf("skill matches = %+v", ex.SkillMatches)
	}
	if ex.Composition.Spec != "default" || ex.Composition.Digest == "" || ex.Composition.PromptDigest == "" {
		t.Fatalf("composition = %+v", ex.Composition)
	}
	if ex.Facts.PublicURL.Ready {
		t.Fatal("public URL should not be ready without storage.oss")
	}

	// Composition records are deduplicated by digest and appended when changed.
	sess, err := agent.CreateSession(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, added, err := sess.RecordComposition(ex.Composition, false); err != nil || !added {
		t.Fatalf("first record added=%v err=%v", added, err)
	}
	if _, added, err := sess.RecordComposition(ex.Composition, false); err != nil || added {
		t.Fatalf("duplicate record should be skipped: added=%v err=%v", added, err)
	}
	changed := ex.Composition
	changed.Model = "other"
	changed.Digest = "different"
	if _, added, err := sess.RecordComposition(changed, false); err != nil || !added {
		t.Fatalf("changed record should append: added=%v err=%v", added, err)
	}
	loaded, err := agent.LoadSession(home, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	last, ok := loaded.LastComposition()
	if !ok || last.Model != "other" {
		t.Fatalf("last composition = %+v (ok=%v)", last, ok)
	}
}

func TestToolsExcludeOnlyStartsFromCeiling(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	def, err := Resolve(testCfg(), home, &Spec{ID: "no-config", Tools: ToolsSpec{Exclude: []string{"vivat_config", "vivat_doctor"}}}, ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	tools := toolSet(def)
	if tools["vivat_config"] || tools["vivat_doctor"] {
		t.Fatalf("excluded tools still present: %v", tools)
	}
	if !tools["vivat_generate"] || !tools["vivat_models"] || !tools["memory"] {
		t.Fatalf("exclude-only spec should start from the ceiling set: %v", tools)
	}
	if got, want := len(tools), len(toolbox.Catalog())-2+5; got != want {
		t.Fatalf("tool count = %d, want %d", got, want)
	}
}

func TestPreloadScopedSkillWithoutModelWarns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	def, err := Resolve(testCfg(), home, &Spec{ID: "pre", Skills: SkillsSpec{Preload: []string{"seed-audio-1-5"}}}, ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if len(def.Prompt.Preloaded) != 1 || def.Prompt.Preloaded[0].Name != "seed-audio-1-5" {
		t.Fatalf("preloaded = %+v", def.Prompt.Preloaded)
	}
	if !strings.Contains(strings.Join(def.Warnings, "|"), "preload skill seed-audio-1-5 is scoped") {
		t.Fatalf("expected preload warning, got %v", def.Warnings)
	}
}

func TestModelFuncIgnoresProcessSurface(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok-from-target"}}]}`))
	}))
	defer srv.Close()
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: "deepseek-chat", APIKey: "k", BaseURL: srv.URL, Models: []string{"m1"}},
			"ark":  {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
		Surfaces: map[string]config.Surface{
			"ark-only": {Models: config.SurfaceModels{Providers: []string{"ark"}}},
		},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	surface.Reset()
	t.Cleanup(surface.Reset)
	def, err := ResolveSpec(cfg, home, "default", ResolveOptions{Home: home, Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	// Bind an unrelated process surface AFTER resolving: the Definition's model
	// caller must keep hitting its own resolved target (no surface.Active()).
	if err := surface.Bind("ark-only"); err != nil {
		t.Fatal(err)
	}
	res, err := def.Chat(context.Background(), agentllm.Request{Messages: []agentllm.Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat with a different bound surface: %v", err)
	}
	if res.Text != "ok-from-target" {
		t.Fatalf("text = %q", res.Text)
	}
}
