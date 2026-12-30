package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// HappyWan 4K + output_format=mov 时官方默认 watermark=false，输出 12 bit ProRes 4444；
// watermark=true 会加水印并重新编码为 H.265。协议层默认显式 watermark=false，不应破坏该默认。
func TestHappyWan4KMOVWatermarkDefaultFalse(t *testing.T) {
	vivatData, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	vivatAdapters, err := LoadInstalledProviders(vivatData, nil)
	if err != nil {
		t.Fatal(err)
	}
	var vivatHappy Adapter
	for _, a := range vivatAdapters {
		if a.Metadata().ID == "vivat-api-dashscope-happywan-video" {
			vivatHappy = a
			break
		}
	}
	if vivatHappy == nil {
		t.Fatal("vivat-api-dashscope-happywan-video not found")
	}

	cases := []struct {
		name    string
		adapter Adapter
		ns      string
		model   string
	}{
		{"dashscope-happywan-video", officialPackageAdapter(t, "dashscope-happywan-video.yingce-plugin", "dashscope-happywan-video"), "dashscope-happywan-video", "happywan-prime"},
		{"vivat-api-dashscope-happywan-video", vivatHappy, "vivat-api-dashscope-happywan-video", "dashscope/happywan-prime"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			build := func(req GenerationRequest) map[string]any {
				t.Helper()
				spec, err := c.adapter.BuildCreate(context.Background(), RequestContext{Request: req})
				if err != nil {
					t.Fatal(err)
				}
				params, _ := manifestTestBody(t, spec)["parameters"].(map[string]any)
				return params
			}

			req := GenerationRequest{
				Capability:  CapabilityVideo,
				Model:       c.model,
				Prompt:      "a cat running on a rooftop at night",
				Duration:    5,
				Resolution:  "4K",
				AspectRatio: "16:9",
				ProviderOptions: map[string]map[string]any{c.ns: {
					"output_format": "mov",
				}},
			}
			params := build(req)
			if params["resolution"] != "4K" || params["output_format"] != "mov" {
				t.Fatalf("4K MOV parameters = %#v", params)
			}
			if params["watermark"] != false {
				t.Fatalf("default watermark = %#v, want false (body=%#v)", params["watermark"], params)
			}

			req.Watermark = true
			params = build(req)
			if params["watermark"] != true {
				t.Fatalf("watermark with Watermark=true = %#v, want true (body=%#v)", params["watermark"], params)
			}
		})
	}
}
