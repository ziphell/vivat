package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// 水印在协议层统一默认显式 false，覆盖上游默认（包括上游默认 true 或跟随控制台/省略的协议）。
func TestWatermarkDefaultsExplicitFalse(t *testing.T) {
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

	build := func(t *testing.T, adapter Adapter, req GenerationRequest) map[string]any {
		t.Helper()
		if adapter == nil {
			t.Fatal("adapter missing")
		}
		spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: req})
		if err != nil {
			t.Fatal(err)
		}
		return manifestTestBody(t, spec)
	}
	paramWatermark := func(body map[string]any) any {
		params, _ := body["parameters"].(map[string]any)
		return params["watermark"]
	}

	// 顶层 request.watermark → parameters.watermark（显式 false，true 可开启）
	paramCases := []struct {
		name    string
		adapter Adapter
		req     GenerationRequest
	}{
		{"dashscope-qwen-image", officialPackageAdapter(t, "dashscope-qwen-image.yingce-plugin", "dashscope-qwen-image"),
			GenerationRequest{Capability: CapabilityImage, Model: "qwen-image-3.0-pro", Prompt: "灰色圆点", AspectRatio: "1:1"}},
		{"qianwenai-maas-image", officialPackageAdapter(t, "qianwenai-maas-image.yingce-plugin", "qianwenai-maas-image"),
			GenerationRequest{Capability: CapabilityImage, Model: "qwen-image-3.0-pro", Prompt: "灰色圆点", AspectRatio: "1:1"}},
		{"tokendance-qwen-image", officialPackageAdapter(t, "tokendance.yingce-plugin", "tokendance-qwen-image"),
			GenerationRequest{Capability: CapabilityImage, Model: "qwen-image-3.0-pro", Prompt: "灰色圆点", AspectRatio: "1:1"}},
		{"vivat-api-qwen-image", vivat["vivat-api-qwen-image"],
			GenerationRequest{Capability: CapabilityImage, Model: "qwen-image-3.0-pro", Prompt: "灰色圆点", AspectRatio: "1:1"}},
		{"dashscope-happywan-video", officialPackageAdapter(t, "dashscope-happywan-video.yingce-plugin", "dashscope-happywan-video"),
			GenerationRequest{Capability: CapabilityVideo, Model: "happywan", Prompt: "a cat", Duration: 5, AspectRatio: "16:9"}},
		{"vivat-api-dashscope-happywan-video", vivat["vivat-api-dashscope-happywan-video"],
			GenerationRequest{Capability: CapabilityVideo, Model: "dashscope/happywan", Prompt: "a cat", Duration: 5, AspectRatio: "16:9"}},
	}
	for _, c := range paramCases {
		t.Run(c.name, func(t *testing.T) {
			if got := paramWatermark(build(t, c.adapter, c.req)); got != false {
				t.Fatalf("default parameters.watermark = %#v, want false", got)
			}
			req := c.req
			req.Watermark = true
			if got := paramWatermark(build(t, c.adapter, req)); got != true {
				t.Fatalf("parameters.watermark with Watermark=true = %#v, want true", got)
			}
		})
	}

	// H3 Image（providerOptions.aigc_watermark；默认显式 false）
	imageCases := []struct {
		name    string
		adapter Adapter
		model   string
		ns      string
	}{
		{"minimax-image", officialPackageAdapter(t, "minimax-image.yingce-plugin", "minimax-image"), "MiniMax-H3-Image", "minimax-image"},
		{"vivat-api-minimax-image", vivat["vivat-api-minimax-image"], "minimax/MiniMax-H3-Image", "vivat-api-minimax-image"},
	}
	for _, c := range imageCases {
		t.Run(c.name, func(t *testing.T) {
			req := GenerationRequest{Capability: CapabilityImage, Model: c.model, Prompt: "一只猫", AspectRatio: "1:1"}
			if got := build(t, c.adapter, req)["aigc_watermark"]; got != false {
				t.Fatalf("default aigc_watermark = %#v, want false", got)
			}
			req.ProviderOptions = map[string]map[string]any{c.ns: {"aigc_watermark": true}}
			if got := build(t, c.adapter, req)["aigc_watermark"]; got != true {
				t.Fatalf("aigc_watermark override = %#v, want true", got)
			}
		})
	}

	// metaso-h3 / 再生成（request.watermark 优先，providerOptions.aigc_watermark 可覆盖，未传显式 false）
	metasoVideo := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")
	t.Run("metaso-h3", func(t *testing.T) {
		req := GenerationRequest{Model: "MiniMax-H3", Prompt: "a clip", Duration: 5, AspectRatio: "16:9"}
		if got := build(t, metasoVideo, req)["aigc_watermark"]; got != false {
			t.Fatalf("default aigc_watermark = %#v, want false", got)
		}
		req.ProviderOptions = map[string]map[string]any{"metaso-h3": {"aigc_watermark": true}}
		if got := build(t, metasoVideo, req)["aigc_watermark"]; got != true {
			t.Fatalf("aigc_watermark override = %#v, want true", got)
		}
		req.ProviderOptions = nil
		req.Watermark = true
		if got := build(t, metasoVideo, req)["aigc_watermark"]; got != true {
			t.Fatalf("aigc_watermark with Watermark=true = %#v, want true", got)
		}
	})
	metasoRegen := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3-regeneration")
	t.Run("metaso-h3-regeneration", func(t *testing.T) {
		req := GenerationRequest{Model: "MiniMax-H3", ProviderOptions: map[string]map[string]any{"metaso-h3-regeneration": {"source_task_id": "task-src"}}}
		if got := build(t, metasoRegen, req)["aigc_watermark"]; got != false {
			t.Fatalf("default aigc_watermark = %#v, want false", got)
		}
		req.Watermark = true
		if got := build(t, metasoRegen, req)["aigc_watermark"]; got != true {
			t.Fatalf("aigc_watermark with Watermark=true = %#v, want true", got)
		}
	})
	t.Run("vivat-api-minimax-regeneration-v2", func(t *testing.T) {
		adapter := vivat["vivat-api-minimax-regeneration-v2"]
		req := GenerationRequest{Model: "minimax/MiniMax-H3", ProviderOptions: map[string]map[string]any{"vivat-api-minimax-regeneration-v2": {"source_task_id": "src-1"}}}
		if got := build(t, adapter, req)["aigc_watermark"]; got != false {
			t.Fatalf("default aigc_watermark = %#v, want false", got)
		}
		req.Watermark = true
		if got := build(t, adapter, req)["aigc_watermark"]; got != true {
			t.Fatalf("aigc_watermark with Watermark=true = %#v, want true", got)
		}
	})

	// happyshrimp 音乐：此前协议层默认 true（enable_aigc_watermark），现默认 false
	t.Run("dashscope-happyshrimp-music", func(t *testing.T) {
		adapter := officialPackageAdapter(t, "dashscope-happyshrimp-music.yingce-plugin", "dashscope-happyshrimp-music")
		req := GenerationRequest{Model: "happyshrimp-2.0", Prompt: "一段 30 秒的纯音乐，钢琴与弦乐"}
		body := build(t, adapter, req)
		params, _ := body["parameters"].(map[string]any)
		if params["enable_aigc_watermark"] != false {
			t.Fatalf("default enable_aigc_watermark = %#v, want false", params["enable_aigc_watermark"])
		}
		req.ProviderOptions = map[string]map[string]any{"dashscope-happyshrimp-music": {"enable_aigc_watermark": true}}
		body = build(t, adapter, req)
		params, _ = body["parameters"].(map[string]any)
		if params["enable_aigc_watermark"] != true {
			t.Fatalf("enable_aigc_watermark override = %#v, want true", params["enable_aigc_watermark"])
		}
	})

	// 豆包 TTS 3.0（官方 + 网关）：request.watermark → watermark.aigc_watermark，默认显式 false
	tts3Cases := []struct {
		name    string
		adapter Adapter
		model   string
	}{
		{"doubao-voice-tts-3-0", officialPackageAdapter(t, "doubao-voice-tts-3-0.yingce-plugin", "doubao-voice-tts-3-0"), "doubao-seed-tts-3.0"},
		{"vivat-api-ark-tts-3-0", vivat["vivat-api-ark-tts-3-0"], "doubao-seed-tts-3.0"},
	}
	for _, c := range tts3Cases {
		t.Run(c.name, func(t *testing.T) {
			req := GenerationRequest{
				Capability: CapabilityAudio, Model: c.model, Prompt: "你好",
				Extra: map[string]any{"audioVoice": "voice-1"},
			}
			watermark := func(body map[string]any) any {
				wm, _ := body["watermark"].(map[string]any)
				return wm["aigc_watermark"]
			}
			if got := watermark(build(t, c.adapter, req)); got != false {
				t.Fatalf("default watermark.aigc_watermark = %#v, want false", got)
			}
			req.Watermark = true
			if got := watermark(build(t, c.adapter, req)); got != true {
				t.Fatalf("watermark.aigc_watermark with Watermark=true = %#v, want true", got)
			}
		})
	}
}
