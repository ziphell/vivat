package modelcaps

import (
	"reflect"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestResolveWithInputsFromManifest(t *testing.T) {
	caps := ResolveWithInputs(&config.Config{}, "maas-omni", "dashscope/qwen3.8-omni-flash", "maas-qwen-omni", []string{"image", "video", "audio"})
	if !caps.Text || !caps.Image || !caps.Audio || !caps.Video {
		t.Fatalf("caps = %+v, want all modalities", caps)
	}
	if want := []string{"audio", "image", "text", "video"}; !reflect.DeepEqual(caps.Inputs, want) {
		t.Fatalf("inputs = %v, want %v", caps.Inputs, want)
	}
	if caps.Source != "manifest:maas-qwen-omni" {
		t.Fatalf("source = %q", caps.Source)
	}
	if caps.MaxImages != 0 {
		t.Fatalf("maxImages = %d, want omitted default 0", caps.MaxImages)
	}
}

func TestResolveWithInputsConfigOverrideWins(t *testing.T) {
	cfg := &config.Config{Models: config.Models{Capabilities: map[string]config.ModelCapabilities{
		"maas-chat/dashscope/qwen3.8-flash": {Inputs: []string{"text", "image"}, MaxImages: 4},
	}}}
	caps := ResolveWithInputs(cfg, "maas-chat", "dashscope/qwen3.8-flash", "maas-chat", []string{"image", "video", "audio"})
	if !caps.Text || !caps.Image || caps.Audio || caps.Video {
		t.Fatalf("caps = %+v, want config override text+image only", caps)
	}
	if caps.MaxImages != 4 || caps.Source != "config:maas-chat/dashscope/qwen3.8-flash" {
		t.Fatalf("caps = %+v", caps)
	}
}

func TestResolveDefaultWithoutManifestInputs(t *testing.T) {
	caps := Resolve(&config.Config{}, "p", "m", "proto")
	if !caps.Image || caps.Audio || caps.Video || caps.Source != "protocol-default" {
		t.Fatalf("caps = %+v", caps)
	}
	if caps.MaxImages != 0 {
		t.Fatalf("maxImages = %d, want 0", caps.MaxImages)
	}
}
