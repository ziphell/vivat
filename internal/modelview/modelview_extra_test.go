package modelview

import (
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestModelTransportLimitsUsageSkillsAndArgLabels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ark": {Protocol: "volcengine-ark-audio", Models: []string{"doubao-seed-audio-1-5-261128"}},
		},
	}
	entries := Describe(cfg, Options{Home: home})
	if len(entries) != 1 {
		t.Fatalf("entries = %d", len(entries))
	}
	m := entries[0]
	if m.MediaTransports == nil || m.MediaTransports["video"] != "url" {
		t.Fatalf("mediaTransports = %+v", m.MediaTransports)
	}
	if m.PublicURLMaterialization == nil || m.PublicURLMaterialization.Ready {
		t.Fatalf("publicUrlMaterialization = %+v", m.PublicURLMaterialization)
	}
	if !strings.Contains(strings.Join(m.Limitations, "|"), "video references need a public URL") {
		t.Fatalf("limitations = %v", m.Limitations)
	}
	// Capability-scoped audio-prompt (shared prompt norm) + the model's dialect skill.
	if len(m.UsageSkills) != 2 || m.UsageSkills[0] != "audio-prompt" || m.UsageSkills[1] != "seed-audio-1-5" {
		t.Fatalf("usageSkills = %v", m.UsageSkills)
	}

	// Parameter call hints and mode labels/descriptions come from the manifest.
	args := map[string]string{}
	for _, p := range m.ProtocolParams {
		if p.Arg != "" {
			args[p.Name] = p.Arg
		}
	}
	if args["prompt"] != "prompt" || args["videos"] != "video_refs" || args["audios"] != "audio_refs" || args["images"] != "image_refs" || args["providerOptions"] != "provider_options" {
		t.Fatalf("protocolParams args = %+v", args)
	}
	labels := map[string]string{}
	descs := map[string]string{}
	for _, mode := range m.Modes {
		labels[mode.ID] = mode.Label
		descs[mode.ID] = mode.Description
	}
	for _, id := range []string{"t2a", "ta2a", "ti2a", "video_ref"} {
		if labels[id] == "" || descs[id] == "" {
			t.Fatalf("mode %s missing label/description: %+v %+v", id, labels, descs)
		}
	}

	// Configuring object storage clears the limitation and marks materialization ready.
	cfg.Storage = config.Storage{Backend: "oss", OSS: &config.OSS{Provider: "aliyun", Bucket: "b", Endpoint: "e", AccessKeyID: "k", AccessKeySecret: "s"}}
	m2 := Describe(cfg, Options{Home: home})[0]
	if m2.PublicURLMaterialization == nil || !m2.PublicURLMaterialization.Ready || m2.PublicURLMaterialization.Storage != "aliyun" {
		t.Fatalf("ready status = %+v", m2.PublicURLMaterialization)
	}
	if len(m2.Limitations) != 0 {
		t.Fatalf("limitations after OSS = %v", m2.Limitations)
	}

	// Bundled scoped skills resolve even without a Home (no user/plugin dirs).
	m3 := Describe(cfg, Options{})[0]
	if len(m3.UsageSkills) != 2 || m3.UsageSkills[0] != "audio-prompt" || m3.UsageSkills[1] != "seed-audio-1-5" {
		t.Fatalf("usageSkills without Home = %v", m3.UsageSkills)
	}
}
