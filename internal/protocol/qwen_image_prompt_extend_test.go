package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Qwen-Image 系列协议（百炼 / 千问 AI MaaS / TokenDance / vivat-api）的
// parameters.prompt_extend 默认保持官方默认 true，但必须可以通过
// providerOptions.<protocol-id>.prompt_extend=false 显式关闭。
func TestQwenImageProtocolsPromptExtendDefaultAndOverride(t *testing.T) {
	zipAdapters := []struct {
		name      string
		packageID string
		provider  string
	}{
		{"dashscope-qwen-image", "dashscope-qwen-image.yingce-plugin", "dashscope-qwen-image"},
		{"qianwenai-maas-image", "qianwenai-maas-image.yingce-plugin", "qianwenai-maas-image"},
		{"tokendance-qwen-image", "tokendance.yingce-plugin", "tokendance-qwen-image"},
	}

	vivatData, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	vivatAdapters, err := LoadInstalledProviders(vivatData, nil)
	if err != nil {
		t.Fatal(err)
	}
	var vivatQwen Adapter
	for _, a := range vivatAdapters {
		if a.Metadata().ID == "vivat-api-qwen-image" {
			vivatQwen = a
			break
		}
	}
	if vivatQwen == nil {
		t.Fatal("vivat-api-qwen-image not found")
	}

	cases := make([]struct {
		name    string
		adapter Adapter
		id      string
	}, 0, 4)
	for _, c := range zipAdapters {
		cases = append(cases, struct {
			name    string
			adapter Adapter
			id      string
		}{c.name, officialPackageAdapter(t, c.packageID, c.provider), c.provider})
	}
	cases = append(cases, struct {
		name    string
		adapter Adapter
		id      string
	}{"vivat-api-qwen-image", vivatQwen, "vivat-api-qwen-image"})

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := GenerationRequest{
				Capability:  CapabilityImage,
				Model:       "qwen-image-3.0-pro",
				Prompt:      "灰色圆点",
				AspectRatio: "1:1",
			}

			// 不传 providerOptions 时保持官方默认（开启提示词增强）。
			create, err := c.adapter.BuildCreate(context.Background(), RequestContext{Request: base})
			if err != nil {
				t.Fatal(err)
			}
			params, _ := manifestTestBody(t, create)["parameters"].(map[string]any)
			if params["prompt_extend"] != true {
				t.Fatalf("default prompt_extend = %#v, want true (body=%#v)", params["prompt_extend"], params)
			}

			// 显式传 false 时必须关闭。
			req := base
			req.ProviderOptions = map[string]map[string]any{c.id: {"prompt_extend": false}}
			create, err = c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
			if err != nil {
				t.Fatal(err)
			}
			params, _ = manifestTestBody(t, create)["parameters"].(map[string]any)
			got, present := params["prompt_extend"]
			if !present || got != false {
				t.Fatalf("prompt_extend with override = %#v (present=%v, body=%#v), want false", got, present, params)
			}
		})
	}
}
