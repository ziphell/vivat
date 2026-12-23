package protocol

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mediaKitEraseProvider  = "volcengine-mediakit-erase-image"
	mediaKitCropProvider   = "volcengine-mediakit-smart-crop-image"
	mediaKitExpandProvider = "volcengine-mediakit-expand-image-canvas"
)

func mediaKitImageToolRequest(t *testing.T, providerID, path string, request GenerationRequest) map[string]any {
	t.Helper()
	adapter := officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", providerID)
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatalf("BuildCreate: %v", err)
	}
	if spec.Method != "POST" || spec.Path != path || spec.ContentType != "application/json" || spec.Auth.Type != "bearer" {
		t.Fatalf("spec = %#v", spec)
	}
	raw, err := json.Marshal(spec.Body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func mediaKitUploadedImage(id string) MediaReference {
	return MediaReference{
		Kind: "image", MIMEType: "image/png", Name: id + ".png", DataURL: "data:image/png;base64,AAAA",
		Metadata: map[string]any{MediaUploadIDKey: "mediakit://" + id},
	}
}

func TestMediaKitImagePluginProvidersAndContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin-packages", "volcengine-mediakit-image.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"volcengine-mediakit-remove-image-background", mediaKitEraseProvider, mediaKitCropProvider, mediaKitExpandProvider}
	if len(pkg.Manifest.Contributes.Providers) != len(want) {
		t.Fatalf("providers = %d, want %d", len(pkg.Manifest.Contributes.Providers), len(want))
	}
	for i, id := range want {
		if pkg.Manifest.Contributes.Providers[i].ID != id {
			t.Fatalf("provider[%d] = %s, want %s", i, pkg.Manifest.Contributes.Providers[i].ID, id)
		}
	}
	iface := string(pkg.Files["docs/interface.md"])
	expected := strings.TrimSpace(string(pkg.Files["README.md"])) + "\n\n---\n\n" + strings.TrimSpace(iface)
	if strings.TrimSpace(pkg.Manifest.Metadata.Documentation) != expected {
		t.Fatal("manifest.documentation does not contain the packaged README and interface document")
	}
	assertManifestContractMatchesPackage(t, "volcengine-mediakit-image.yingce-plugin", pkg.ManifestRaw, iface)
}

func TestMediaKitEraseImageRequest(t *testing.T) {
	provider := mediaKitEraseProvider
	path := "/api/v1/tools-sync/erase-image"
	ns := "volcengine-mediakit-erase-image"
	img := mediaKitUploadedImage("img-1")
	mask := mediaKitUploadedImage("mask-1")

	defaults := mediaKitImageToolRequest(t, provider, path, GenerationRequest{Model: "erase-image", Images: []MediaReference{img}})
	if defaults["image_url"] != "mediakit://img-1" || defaults["tool_version"] != "standard" || defaults["standard_scene"] != "full_screen_text_erase" || defaults["output_format"] != "webp" {
		t.Fatalf("defaults = %#v", defaults)
	}
	for _, key := range []string{"standard_erase_text", "selected_area", "mask_url", "queue_id"} {
		if _, ok := defaults[key]; ok {
			t.Fatalf("default erase request leaked %s: %#v", key, defaults)
		}
	}

	text := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "erase-image", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {"standard_erase_text": "请勿外传", "output_format": "png"}},
	})
	if text["standard_erase_text"] != "请勿外传" || text["output_format"] != "png" {
		t.Fatalf("text erase body = %#v", text)
	}

	area := map[string]any{"top_left_x": 0.1, "top_left_y": 0.1, "bottom_right_x": 0.4, "bottom_right_y": 0.5}
	selected := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "erase-image", Images: []MediaReference{img, mask},
		ProviderOptions: map[string]map[string]any{ns: {"standard_scene": "selected_area_erase", "selected_area": area}},
	})
	if selected["image_url"] != "mediakit://img-1" || selected["mask_url"] != "mediakit://mask-1" {
		t.Fatalf("selected area media = %#v", selected)
	}
	gotArea, _ := selected["selected_area"].(map[string]any)
	if gotArea["top_left_x"] != 0.1 || gotArea["bottom_right_y"] != 0.5 {
		t.Fatalf("selected_area = %#v", selected["selected_area"])
	}

	// mask_url / selected_area / erase text are only sent for their own scenes.
	icon := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "erase-image", Images: []MediaReference{img, mask},
		ProviderOptions: map[string]map[string]any{ns: {"standard_scene": "full_screen_icon_erase", "standard_erase_text": "x", "selected_area": area}},
	})
	for _, key := range []string{"mask_url", "selected_area", "standard_erase_text"} {
		if _, ok := icon[key]; ok {
			t.Fatalf("icon erase leaked %s: %#v", key, icon)
		}
	}

	for _, tc := range []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"missing image", GenerationRequest{Model: "erase-image"}, "1 张源图片"},
		{"three images", GenerationRequest{Model: "erase-image", Images: []MediaReference{img, mask, img}}, "1 张源图片"},
		{"selected area without range", GenerationRequest{Model: "erase-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"standard_scene": "selected_area_erase"}}}, "selected_area"},
		{"bad scene", GenerationRequest{Model: "erase-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"standard_scene": "erase_all"}}}, "standard_scene 需为"},
		{"bad format", GenerationRequest{Model: "erase-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"output_format": "gif"}}}, "output_format 需为"},
	} {
		adapter := officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", provider)
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestMediaKitSmartCropImageRequest(t *testing.T) {
	provider := mediaKitCropProvider
	path := "/api/v1/tools-sync/smart-crop-image"
	ns := "volcengine-mediakit-smart-crop-image"
	img := MediaReference{Kind: "image", URL: "https://cdn.example/face.jpg"}

	defaults := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "smart-crop-image", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {"target_width": 200, "target_height": 300}},
	})
	if defaults["image_url"] != img.URL || defaults["scene"] != "person_face" || defaults["crop_strategy"] != "top_crop" || defaults["target_width"] != float64(200) || defaults["target_height"] != float64(300) {
		t.Fatalf("defaults = %#v", defaults)
	}
	if _, ok := defaults["frosted_glass_strength"]; ok {
		t.Fatalf("frosted_glass_strength must be omitted unless frosted_glass_fill: %#v", defaults)
	}

	custom := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "smart-crop-image", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {
			"scene": "cartoon_face", "crop_strategy": "frosted_glass_fill", "frosted_glass_strength": 50,
			"target_width": 1080, "target_height": 1920,
		}},
	})
	if custom["scene"] != "cartoon_face" || custom["crop_strategy"] != "frosted_glass_fill" || custom["frosted_glass_strength"] != float64(50) || custom["target_width"] != float64(1080) || custom["target_height"] != float64(1920) {
		t.Fatalf("custom = %#v", custom)
	}
	center := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "smart-crop-image", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {"target_width": 200, "target_height": 200, "crop_strategy": "center_crop", "frosted_glass_strength": 50}},
	})
	if _, ok := center["frosted_glass_strength"]; ok {
		t.Fatalf("center_crop leaked frosted_glass_strength: %#v", center)
	}

	for _, tc := range []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"missing image", GenerationRequest{Model: "smart-crop-image"}, "1 张源图片"},
		{"two images", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img, img}}, "1 张源图片"},
		{"bad scene", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 10, "target_height": 10, "scene": "animal"}}}, "scene 需为"},
		{"bad strategy", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 10, "target_height": 10, "crop_strategy": "left_crop"}}}, "crop_strategy 需为"},
		{"zero width", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 0, "target_height": 10}}}, "target_width 必填"},
		{"zero height", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 10, "target_height": 0}}}, "target_height 必填"},
		{"missing target size", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}}, "target_width 必填"},
		{"missing target height", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 100}}}, "target_height 必填"},
		{"zero strength", GenerationRequest{Model: "smart-crop-image", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"target_width": 10, "target_height": 10, "frosted_glass_strength": 0}}}, "frosted_glass_strength"},
	} {
		adapter := officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", provider)
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestMediaKitExpandImageCanvasRequest(t *testing.T) {
	provider := mediaKitExpandProvider
	path := "/api/v1/tools-sync/expand-image-canvas"
	ns := "volcengine-mediakit-expand-image-canvas"
	img := MediaReference{Kind: "image", URL: "https://cdn.example/vertical.jpg"}

	body := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "expand-image-canvas", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {"expand_left": 0.2, "expand_right": 0.2}},
	})
	if body["image_url"] != img.URL || body["expand_left"] != 0.2 || body["expand_right"] != 0.2 || body["expand_top"] != float64(0) || body["expand_bottom"] != float64(0) {
		t.Fatalf("body = %#v", body)
	}
	single := mediaKitImageToolRequest(t, provider, path, GenerationRequest{
		Model: "expand-image-canvas", Images: []MediaReference{img},
		ProviderOptions: map[string]map[string]any{ns: {"expand_top": 0.1}},
	})
	if single["expand_top"] != 0.1 || single["expand_left"] != float64(0) {
		t.Fatalf("single direction = %#v", single)
	}

	for _, tc := range []struct {
		name string
		req  GenerationRequest
		want string
	}{
		{"missing image", GenerationRequest{Model: "expand-image-canvas"}, "1 张源图片"},
		{"two images", GenerationRequest{Model: "expand-image-canvas", Images: []MediaReference{img, img}}, "1 张源图片"},
		{"no direction", GenerationRequest{Model: "expand-image-canvas", Images: []MediaReference{img}}, "至少需要一个方向"},
		{"all zero", GenerationRequest{Model: "expand-image-canvas", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"expand_left": 0}}}, "至少需要一个方向"},
		{"out of range", GenerationRequest{Model: "expand-image-canvas", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"expand_left": 0.5}}}, "expand_left 需在 0～0.4"},
		{"negative", GenerationRequest{Model: "expand-image-canvas", Images: []MediaReference{img}, ProviderOptions: map[string]map[string]any{ns: {"expand_top": -0.1}}}, "expand_top 需在 0～0.4"},
	} {
		adapter := officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", provider)
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: tc.req}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestMediaKitImageToolsParseCreate(t *testing.T) {
	for _, tc := range []struct{ provider, tool string }{
		{mediaKitEraseProvider, "erase-image"},
		{mediaKitCropProvider, "smart-crop-image"},
		{mediaKitExpandProvider, "expand-image-canvas"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			adapter := officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", tc.provider)
			created, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"amk-tool-`+tc.tool+`-1","task_type":"`+tc.tool+`","result":{"image_url":"https://example.volcvideo.com/out.png?auth_key=x","image_size":123,"image_width":64,"image_height":64,"image_format":"png"},"request_id":"r"}`))
			if err != nil || created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Images) != 1 || created.Result.Images[0].URL != "https://example.volcvideo.com/out.png?auth_key=x" || !created.Result.Images[0].Ephemeral {
				t.Fatalf("created = %#v err = %v", created, err)
			}
			failed, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"error":{"code":"InvalidParameter","message":"bad parameter","type":"BadRequest"}}`))
			if err != nil || failed.Status != StatusFailed || failed.Message != "bad parameter" {
				t.Fatalf("failed = %#v err = %v", failed, err)
			}
		})
	}
}
