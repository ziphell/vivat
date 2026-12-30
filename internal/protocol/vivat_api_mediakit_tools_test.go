package protocol

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestVivatAPIMediaKitImageToolProviders(t *testing.T) {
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
	enhance := byID["vivat-api-volcengine-mediakit-enhance-image"]
	if enhance == nil {
		t.Fatal("vivat-api-volcengine-mediakit-enhance-image missing")
	}
	bg := byID["vivat-api-volcengine-mediakit-remove-image-background"]
	if bg == nil {
		t.Fatal("vivat-api-volcengine-mediakit-remove-image-background missing")
	}
	if !enhance.Metadata().RequiresPublicMediaURLs || !bg.Metadata().RequiresPublicMediaURLs {
		t.Fatal("MediaKit image tools must require public image URLs")
	}

	// 画质增强：POST /v1/tools/invoke，body {model, input}，input 是 MediaKit 上游字段。
	enhSpec, err := enhance.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage,
		Model:      "volcengine/enhance-image",
		Images:     []MediaReference{{URL: "https://cdn.example/in.jpg"}},
		ProviderOptions: map[string]map[string]any{
			"vivat-api-volcengine-mediakit-enhance-image": {
				"tool_version": "professional", "multiple": 2, "target_width": 1920, "enable_correct_color": true,
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if enhSpec.Method != "POST" || enhSpec.Path != "/v1/tools/invoke" {
		t.Fatalf("enhance spec = %#v", enhSpec)
	}
	enhBody := manifestTestBody(t, enhSpec)
	if enhBody["model"] != "volcengine/enhance-image" {
		t.Fatalf("enhance model = %#v", enhBody["model"])
	}
	enhInput, _ := enhBody["input"].(map[string]any)
	if enhInput["image_url"] != "https://cdn.example/in.jpg" || enhInput["tool_version"] != "professional" ||
		enhInput["multiple"] != float64(2) || enhInput["target_width"] != float64(1920) || enhInput["enable_correct_color"] != true {
		t.Fatalf("enhance input = %#v", enhInput)
	}

	// 背景移除：POST /v1/tools/invoke。
	bgSpec, err := bg.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Capability: CapabilityImage,
		Model:      "volcengine/remove-image-background",
		Images:     []MediaReference{{URL: "https://cdn.example/object.jpg"}},
		ProviderOptions: map[string]map[string]any{
			"vivat-api-volcengine-mediakit-remove-image-background": {
				"scene": "human", "output_format": "webp", "need_contour": true, "contour_size": 12,
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if bgSpec.Method != "POST" || bgSpec.Path != "/v1/tools/invoke" {
		t.Fatalf("bg spec = %#v", bgSpec)
	}
	bgBody := manifestTestBody(t, bgSpec)
	if bgBody["model"] != "volcengine/remove-image-background" {
		t.Fatalf("bg model = %#v", bgBody["model"])
	}
	bgInput, _ := bgBody["input"].(map[string]any)
	if bgInput["image_url"] != "https://cdn.example/object.jpg" || bgInput["scene"] != "human" ||
		bgInput["output_format"] != "webp" || bgInput["need_contour"] != true || bgInput["contour_size"] != float64(12) {
		t.Fatalf("bg input = %#v", bgInput)
	}

	// 同步响应：result.image_url -> images（ephemeral，宿主保存为图片资产）。
	resp := []byte(`{"success":true,"task_id":"amk-tool-enhance-image-1","task_type":"enhance-image","result":{"image_url":"https://output.example/result.png","image_size":45875,"image_format":"png","image_width":800,"image_height":600}}`)
	out, err := enhance.ParseCreate(context.Background(), resp)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != StatusSucceeded || out.Result == nil || len(out.Result.Images) != 1 ||
		out.Result.Images[0].URL != "https://output.example/result.png" || !out.Result.Images[0].Ephemeral {
		t.Fatalf("enhance result = %#v", out)
	}
	fail, err := bg.ParseCreate(context.Background(), []byte(`{"success":false,"error":{"code":"AuthenticationError","type":"Unauthorized","message":"bad key"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if fail.Status != StatusFailed || fail.Message == "" {
		t.Fatalf("bg failure result = %#v", fail)
	}
}
