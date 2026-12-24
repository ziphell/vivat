package capability

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/toolbox"
)

func testConfig() *config.Config {
	return &config.Config{
		Providers: map[string]config.Provider{
			"p":   {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}},
			"ark": {Protocol: "volcengine-ark-audio", APIKey: "k", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "p/m"}},
	}
}

func ossConfig() *config.OSS {
	return &config.OSS{Provider: "aliyun", Bucket: "b", Endpoint: "oss-test", AccessKeyID: "k", AccessKeySecret: "s"}
}

func TestCatalogToolsSkillsModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := testConfig()
	reg := LoadWith(cfg, home, toolbox.Capabilities{Browser: true})

	if got, want := len(reg.List(KindTool)), len(toolbox.Catalog()); got != want {
		t.Fatalf("tools = %d, want %d", got, want)
	}
	gen, ok := reg.Get(KindTool, "vivat_generate")
	if !ok || gen.Kind != KindTool || gen.Policy != "spend" || gen.Source != "builtin" || gen.Bytes <= 0 {
		t.Fatalf("vivat_generate descriptor = %+v (ok=%v)", gen, ok)
	}
	if !gen.Available {
		t.Fatalf("vivat_generate should be available: %+v", gen)
	}

	model, ok := reg.Get(KindModel, "ark://doubao-seed-audio-1-5-261128")
	if !ok || model.Kind != KindModel || model.Protocol != "volcengine-ark-audio" || !model.Available {
		t.Fatalf("model descriptor = %+v (ok=%v)", model, ok)
	}
	if len(model.Capabilities) == 0 || model.Capabilities[0] != "audio" {
		t.Fatalf("model capabilities = %v", model.Capabilities)
	}
	joined := strings.Join(model.Limitations, " | ")
	if !strings.Contains(joined, "video references need a public URL") || !strings.Contains(joined, "storage.oss") {
		t.Fatalf("expected object-storage limitation for video refs, got %q", joined)
	}
	if reg.Facts().PublicURL.Ready {
		t.Fatal("public URL should not be ready without storage.oss")
	}
	if reg.Facts().Models != 2 || reg.Facts().Tools != len(toolbox.Catalog()) {
		t.Fatalf("facts = %+v", reg.Facts())
	}

	sa, ok := reg.Get(KindSkill, "seed-audio-1-5")
	if !ok || sa.Source != "bundled" || !sa.Scope.Scoped() || !sa.Available {
		t.Fatalf("seed-audio-1-5 descriptor = %+v (ok=%v)", sa, ok)
	}
	matched := reg.SkillsForModel("ark", "doubao-seed-audio-1-5-261128", "volcengine-ark-audio")
	found := false
	for _, d := range matched {
		if d.Name == "seed-audio-1-5" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SkillsForModel did not match seed-audio-1-5: %+v", matched)
	}
	if got := reg.SkillsForModel("p", "m", "deepseek-chat"); len(got) != 0 {
		t.Fatalf("text model should not match audio skills: %+v", got)
	}

	// The skill-tool description got shorter after moving model-specific prose
	// out; this regression guard just checks the pointer to usageSkills.
	if !strings.Contains(gen.Description, "usageSkills") {
		t.Fatal("vivat_generate description should point at usageSkills")
	}
}

func TestRequiresObjectStorageAndDynamicReload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := testConfig()
	// No OSS: dubbing skill declares requires public-url → unavailable with reason.
	reg := LoadWith(cfg, home, toolbox.Capabilities{Browser: true})
	dub, ok := reg.Get(KindSkill, "seed-audio-dubbing")
	if !ok {
		t.Fatal("seed-audio-dubbing missing")
	}
	if dub.Available || !strings.Contains(dub.Reason, "object storage") {
		t.Fatalf("dubbing without OSS = available:%v reason:%q", dub.Available, dub.Reason)
	}
	// The mixed-scenario skill stays available (T2A/TA2A/TI2A work without OSS).
	if sa, _ := reg.Get(KindSkill, "seed-audio-1-5"); !sa.Available {
		t.Fatalf("seed-audio-1-5 should stay available without OSS: %+v", sa)
	}

	// Configure object storage in-process and reload: availability updates
	// without any restart (the catalog is never cached across Load calls).
	cfg.Storage = config.Storage{Backend: "oss", OSS: ossConfig()}
	reg2 := LoadWith(cfg, home, toolbox.Capabilities{Browser: true})
	if !reg2.Facts().PublicURL.Ready || reg2.Facts().PublicURL.Storage != "aliyun" {
		t.Fatalf("public URL facts = %+v", reg2.Facts().PublicURL)
	}
	dub2, _ := reg2.Get(KindSkill, "seed-audio-dubbing")
	if !dub2.Available {
		t.Fatalf("dubbing with OSS = %+v", dub2)
	}
	model2, _ := reg2.Get(KindModel, "ark/doubao-seed-audio-1-5-261128")
	if len(model2.Limitations) != 0 {
		t.Fatalf("no limitation expected when OSS ready: %v", model2.Limitations)
	}

	// A provider transport override can remove the public-URL need per kind.
	cfg2 := testConfig()
	p := cfg2.Providers["ark"]
	p.Transport = map[string]string{"video": "inline"}
	cfg2.Providers["ark"] = p
	reg3 := LoadWith(cfg2, home, toolbox.Capabilities{Browser: true})
	model3, _ := reg3.Get(KindModel, "ark/doubao-seed-audio-1-5-261128")
	if len(model3.Limitations) != 0 {
		t.Fatalf("inline transport should clear the limitation: %v", model3.Limitations)
	}
}

func TestCatalogFollowsConfiguredModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{
		Providers: map[string]config.Provider{"p": {Protocol: "deepseek-chat", APIKey: "k", Models: []string{"m"}}},
		Models:    config.Models{Defaults: map[string]string{"text": "p/m"}},
	}
	reg := LoadWith(cfg, home, toolbox.Capabilities{})
	if got := reg.SkillsForModel("ark", "doubao-seed-audio-1-5-261128", "volcengine-ark-audio"); len(got) != 0 {
		t.Fatalf("no audio model configured, SkillsForModel should be empty: %+v", got)
	}
	if got := reg.List(KindModel); len(got) != 1 {
		t.Fatalf("models = %+v", got)
	}
}
