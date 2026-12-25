package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScopeParsingAndMatching(t *testing.T) {
	sc := Scope{
		Protocols:    []string{"volcengine-ark-audio"},
		Models:       []string{"doubao-seed-audio-1-5*", "volcengine/doubao-seed-audio-1-5*"},
		Capabilities: []string{"audio"},
		Modes:        []string{"video_ref", "t2a"},
	}
	facts := ModelFacts{
		Provider: "ark-main", Model: "doubao-seed-audio-1-5-261128",
		Protocol: "volcengine-ark-audio", Capabilities: []string{"audio"},
		Modes: []string{"t2a", "ta2a", "ti2a", "video_ref"},
	}
	if !sc.Matches(facts) {
		t.Fatal("expected scope to match the Seed Audio model")
	}
	if (Scope{Protocols: []string{"other-protocol"}}).Matches(facts) {
		t.Fatal("protocol mismatch must not match")
	}
	if (Scope{Capabilities: []string{"video"}}).Matches(facts) {
		t.Fatal("capability mismatch must not match")
	}
	if (Scope{Modes: []string{"dubbing"}}).Matches(facts) {
		t.Fatal("mode mismatch must not match")
	}
	// Provider/model facts with a provider-prefixed model id (gateway style).
	if !sc.Matches(ModelFacts{Provider: "maas", Model: "volcengine/doubao-seed-audio-1-5-261128", Protocol: "volcengine-ark-audio", Capabilities: []string{"audio"}, Modes: []string{"t2a"}}) {
		t.Fatal("provider/model pattern should match")
	}
	if (Scope{}).Scoped() {
		t.Fatal("empty scope must not be scoped")
	}
	if !(Scope{}).Matches(facts) {
		t.Fatal("empty scope matches everything")
	}
}

func TestScopedSkillFrontmatterAndOverrides(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	dir := filepath.Join(UserDir(home), "my-usage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := `---
name: my-usage
description: Custom usage
whenToUse: when using model X
requires: object-storage, browser
appliesTo:
  protocols: volcengine-ark-audio
  models: doubao-seed-audio-1-5*
  capabilities: audio
---

Body here.
`
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	sk, err := Load(home, "my-usage")
	if err != nil {
		t.Fatal(err)
	}
	if sk.Source != "user" || sk.AppliesTo.Protocols[0] != "volcengine-ark-audio" || len(sk.AppliesTo.Models) != 1 || sk.AppliesTo.Models[0] != "doubao-seed-audio-1-5*" {
		t.Fatalf("parsed scope = %+v source=%s", sk.AppliesTo, sk.Source)
	}
	if len(sk.Requires) != 2 || sk.Requires[0] != "object-storage" || sk.Requires[1] != "browser" {
		t.Fatalf("requires = %v", sk.Requires)
	}
	if sk.Body != "Body here." {
		t.Fatalf("body = %q", sk.Body)
	}
	// User skill overrides a bundled skill of the same name.
	dir2 := filepath.Join(UserDir(home), "vivat-workflow")
	if err := os.MkdirAll(dir2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "SKILL.md"), []byte("---\nname: vivat-workflow\ndescription: override\n---\n\nOVERRIDE BODY\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home, "vivat-workflow")
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != "user" || !strings.Contains(got.Body, "OVERRIDE BODY") {
		t.Fatalf("override = %+v", got)
	}
}

func TestPluginContributedSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	pluginDir := filepath.Join(home, "plugins", "acme-audio")
	if err := os.MkdirAll(filepath.Join(pluginDir, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "apiVersion": "yingce.plugin/v2",
  "id": "acme-audio",
  "name": "Acme Audio",
  "version": "1.0.0",
  "contributes": {
    "providers": [
      {"id": "acme-audio", "label": "Acme Audio", "capabilities": ["audio"], "scopes": ["agent"], "baseUrl": "https://example.test"}
    ],
    "skills": [
      {"name": "acme-usage", "description": "Acme audio usage", "path": "skills/acme.md", "appliesTo": {"protocols": ["acme-audio"], "capabilities": ["audio"]}}
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "skills", "acme.md"), []byte("---\nname: acme-usage\ndescription: md desc\n---\n\nUse acme well.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sk, err := Load(home, "acme-usage")
	if err != nil {
		t.Fatalf("plugin skill load: %v", err)
	}
	if sk.Source != "plugin" || sk.Plugin != "acme-audio" || !strings.Contains(sk.Body, "Use acme well") {
		t.Fatalf("plugin skill = %+v", sk)
	}
	if sk.AppliesTo.Protocols[0] != "acme-audio" {
		t.Fatalf("manifest appliesTo not applied: %+v", sk.AppliesTo)
	}
	list := List(home)
	found := false
	for _, s := range list {
		if s.Name == "acme-usage" {
			found = true
			if s.Source != "plugin" || s.Plugin != "acme-audio" {
				t.Fatalf("summary = %+v", s)
			}
		}
	}
	if !found {
		t.Fatalf("plugin skill missing from List: %+v", list)
	}
}

func TestBundledModelSkillsAndMarkdownIndex(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	list := List(home)
	byName := map[string]Summary{}
	for _, s := range list {
		byName[s.Name] = s
	}
	sa, ok := byName["seed-audio-1-5"]
	if !ok {
		t.Fatal("bundled seed-audio-1-5 missing")
	}
	if len(sa.AppliesTo.Protocols) == 0 || sa.AppliesTo.Protocols[0] != "volcengine-ark-audio" || len(sa.AppliesTo.Models) == 0 || len(sa.AppliesTo.Capabilities) == 0 {
		t.Fatalf("seed-audio-1-5 scope = %+v", sa.AppliesTo)
	}
	if _, ok := byName["seed-audio-dubbing"]; !ok {
		t.Fatal("bundled seed-audio-dubbing missing")
	}
	if _, ok := byName["seed-audio-separate"]; !ok {
		t.Fatal("bundled seed-audio-separate missing")
	}
	dub := byName["seed-audio-dubbing"]
	if len(dub.Requires) == 0 || dub.Requires[0] != "public-url" {
		t.Fatalf("dubbing requires = %v", dub.Requires)
	}
	if _, ok := byName["doubao-tts"]; !ok {
		t.Fatal("bundled doubao-tts missing")
	}
	body, err := Load(home, "seed-audio-1-5")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"T2A", "TA2A", "TI2A", "video_ref", "mute_video_refs", "@音频1"} {
		if !strings.Contains(body.Body, want) {
			t.Errorf("seed-audio-1-5 body missing %q", want)
		}
	}
	md := MarkdownFor(home)
	if !strings.Contains(md, "Model & provider skills") || !strings.Contains(md, "`seed-audio-1-5`") || !strings.Contains(md, "`doubao-tts`") {
		t.Fatal("MarkdownFor index missing model skills")
	}
	if strings.Contains(md, "spoken lines, speakers/delivery") || strings.Contains(md, "Video dubbing (视频翻配) is Seed Audio 1.5") {
		t.Fatal("MarkdownFor still carries the old hardcoded Seed Audio prose")
	}
}

func TestAudioPromptCapabilitySkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	list := List(home)
	byName := map[string]Summary{}
	for _, s := range list {
		byName[s.Name] = s
	}
	ap, ok := byName["audio-prompt"]
	if !ok {
		t.Fatal("bundled audio-prompt missing")
	}
	if len(ap.AppliesTo.Capabilities) != 1 || ap.AppliesTo.Capabilities[0] != "audio" {
		t.Fatalf("audio-prompt scope = %+v (want capabilities: audio only)", ap.AppliesTo)
	}
	if len(ap.AppliesTo.Protocols) != 0 || len(ap.AppliesTo.Models) != 0 || len(ap.AppliesTo.Modes) != 0 {
		t.Fatalf("audio-prompt must be capability-scoped only: %+v", ap.AppliesTo)
	}
	if ap.Source != "bundled" || ap.Description == "" || ap.WhenToUse == "" {
		t.Fatalf("audio-prompt summary = %+v", ap)
	}
	body, err := Load(home, "audio-prompt")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"台词", "时间码", "分轨", "TTS", "limitations", "@音频1"} {
		if !strings.Contains(body.Body, want) {
			t.Errorf("audio-prompt body missing %q", want)
		}
	}

	// Every capability=audio model matches audio-prompt alongside its dialect skill.
	names := func(facts ModelFacts) []string {
		var out []string
		for _, s := range MatchingScoped(list, facts) {
			out = append(out, s.Name)
		}
		return out
	}
	has := func(got []string, want string) bool {
		for _, n := range got {
			if n == want {
				return true
			}
		}
		return false
	}
	ark := names(ModelFacts{Provider: "ark", Model: "doubao-seed-audio-1-5-261128", Protocol: "volcengine-ark-audio", Capabilities: []string{"audio"}, Modes: []string{"t2a", "ta2a", "ti2a", "video_ref"}})
	if !has(ark, "audio-prompt") || !has(ark, "seed-audio-1-5") {
		t.Fatalf("Seed Audio model skills = %v", ark)
	}
	tts := names(ModelFacts{Provider: "dou", Model: "seed-tts-2.0", Protocol: "doubao-voice-tts-2-0", Capabilities: []string{"audio"}})
	if !has(tts, "audio-prompt") || !has(tts, "doubao-tts") {
		t.Fatalf("TTS model skills = %v", tts)
	}
	sep := names(ModelFacts{Provider: "ark", Model: "doubao-seed-audio-1-5-261128", Protocol: "volcengine-ark-audio-separate", Capabilities: []string{"audio"}, Modes: []string{"separate"}})
	if !has(sep, "audio-prompt") || !has(sep, "seed-audio-separate") {
		t.Fatalf("separation model skills = %v", sep)
	}
	dub := names(ModelFacts{Provider: "ark", Model: "doubao-seed-audio-1-5-261128", Protocol: "volcengine-ark-video-dubbing", Capabilities: []string{"video"}, Modes: []string{"dubbing"}})
	if has(dub, "audio-prompt") || !has(dub, "seed-audio-dubbing") {
		t.Fatalf("dubbing model skills = %v (audio-prompt is audio-only)", dub)
	}
	if got := names(ModelFacts{Provider: "ds", Model: "deepseek-chat", Protocol: "deepseek-chat", Capabilities: []string{"text"}}); len(got) != 0 {
		t.Fatalf("text model must not match audio skills: %v", got)
	}

	// Dialect skills point back at the capability skill.
	for _, name := range []string{"seed-audio-1-5", "seed-audio-separate", "doubao-tts"} {
		sk, err := Load(home, name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sk.Body, "audio-prompt") {
			t.Errorf("%s body should point at audio-prompt", name)
		}
	}
	if md := MarkdownFor(home); !strings.Contains(md, "`audio-prompt` [capabilities=audio]") {
		t.Fatal("MarkdownFor index missing audio-prompt with capabilities=audio hint")
	}
}
