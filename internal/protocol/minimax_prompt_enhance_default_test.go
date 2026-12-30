package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// MiniMax 系列图像协议的提示词增强在协议层默认关闭（覆盖上游默认 true）：
// - minimax-image / vivat-api-minimax-image：disable_prompt_enhanced 默认 true，传 false 开启增强
// - vivat-api-minimax-image-v2 / metaso-h3-image：enhance_prompt 默认 false，传 true 开启增强
func TestMiniMaxImagePromptEnhanceDefaultsOff(t *testing.T) {
	loadVivat := func(t *testing.T) map[string]Adapter {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		adapters, err := LoadInstalledProviders(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]Adapter{}
		for _, a := range adapters {
			byID[a.Metadata().ID] = a
		}
		return byID
	}
	vivat := loadVivat(t)

	disableCases := []struct {
		name    string
		adapter Adapter
		model   string
		ns      string
	}{
		{"minimax-image", officialPackageAdapter(t, "minimax-image.yingce-plugin", "minimax-image"), "MiniMax-H3-Image", "minimax-image"},
		{"vivat-api-minimax-image", vivat["vivat-api-minimax-image"], "minimax/MiniMax-H3-Image", "vivat-api-minimax-image"},
	}
	for _, c := range disableCases {
		if c.adapter == nil {
			t.Fatalf("%s adapter missing", c.name)
		}
		t.Run(c.name, func(t *testing.T) {
			req := GenerationRequest{Capability: CapabilityImage, Model: c.model, Prompt: "窗台上晒太阳的橘猫", AspectRatio: "16:9"}

			spec, err := c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
			if err != nil {
				t.Fatal(err)
			}
			body := manifestTestBody(t, spec)
			if body["disable_prompt_enhanced"] != true {
				t.Fatalf("default disable_prompt_enhanced = %#v, want true (body=%#v)", body["disable_prompt_enhanced"], body)
			}

			req.ProviderOptions = map[string]map[string]any{c.ns: {"disable_prompt_enhanced": false}}
			spec, err = c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
			if err != nil {
				t.Fatal(err)
			}
			body = manifestTestBody(t, spec)
			if body["disable_prompt_enhanced"] != false {
				t.Fatalf("disable_prompt_enhanced with override = %#v, want false (body=%#v)", body["disable_prompt_enhanced"], body)
			}
		})
	}

	enableCases := []struct {
		name    string
		adapter Adapter
		model   string
		ns      string
	}{
		{"vivat-api-minimax-image-v2", vivat["vivat-api-minimax-image-v2"], "minimax/MiniMax-H3-Image", "vivat-api-minimax-image-v2"},
		{"metaso-h3-image", officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3-image"), "MiniMax-H3-Image", "metaso-h3-image"},
	}
	for _, c := range enableCases {
		if c.adapter == nil {
			t.Fatalf("%s adapter missing", c.name)
		}
		t.Run(c.name, func(t *testing.T) {
			req := GenerationRequest{Capability: CapabilityImage, Model: c.model, Prompt: "一只黄色纸船漂浮在湖面上"}

			spec, err := c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
			if err != nil {
				t.Fatal(err)
			}
			body := manifestTestBody(t, spec)
			if body["enhance_prompt"] != false {
				t.Fatalf("default enhance_prompt = %#v, want false (body=%#v)", body["enhance_prompt"], body)
			}

			req.ProviderOptions = map[string]map[string]any{c.ns: {"enhance_prompt": true}}
			spec, err = c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
			if err != nil {
				t.Fatal(err)
			}
			body = manifestTestBody(t, spec)
			if body["enhance_prompt"] != true {
				t.Fatalf("enhance_prompt with override = %#v, want true (body=%#v)", body["enhance_prompt"], body)
			}
		})
	}
}
