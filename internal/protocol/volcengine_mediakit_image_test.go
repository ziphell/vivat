package protocol

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mediaKitImageProvider = "volcengine-mediakit-remove-image-background"

func mediaKitImageAdapter(t *testing.T) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", mediaKitImageProvider)
}

func mediaKitImageRequestBody(t *testing.T, adapter Adapter, request GenerationRequest) map[string]any {
	t.Helper()
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatalf("BuildCreate: %v", err)
	}
	if spec.Method != "POST" || spec.Path != "/api/v1/tools-sync/remove-image-background" || spec.ContentType != "application/json" {
		t.Fatalf("spec = %#v", spec)
	}
	if spec.Auth.Type != "bearer" {
		t.Fatalf("auth = %#v, want bearer", spec.Auth)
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

func TestMediaKitImageBackgroundRemovalDefaultsAndOptions(t *testing.T) {
	adapter := mediaKitImageAdapter(t)
	md := adapter.Metadata()
	if md.Kind != ProviderKindProcessing || md.UploadFlow() != "mediakit-upload" || md.RequiresPublicMediaURLs {
		t.Fatalf("metadata = %#v", md)
	}
	uploaded := MediaReference{
		Kind: "image", MIMEType: "image/png", Name: "photo.png",
		DataURL:  "data:image/png;base64,AAAA",
		Metadata: map[string]any{MediaUploadIDKey: "mediakit://file-1"},
	}
	request := GenerationRequest{
		Model:  "remove-image-background",
		Images: []MediaReference{uploaded},
		ProviderOptions: map[string]map[string]any{
			mediaKitImageProvider: {
				"scene": "human", "output_format": "webp", "need_contour": true,
				"contour_color": "#FF0000", "contour_size": 5, "need_crop_background": true,
				"queue_id": "q-1",
			},
		},
	}
	body := mediaKitImageRequestBody(t, adapter, request)
	if body["image_url"] != "mediakit://file-1" {
		t.Fatalf("image_url = %#v", body["image_url"])
	}
	if body["scene"] != "human" || body["output_format"] != "webp" || body["need_contour"] != true || body["need_crop_background"] != true {
		t.Fatalf("body = %#v", body)
	}
	if body["contour_color"] != "#FF0000" || body["contour_size"] != float64(5) || body["queue_id"] != "q-1" {
		t.Fatalf("contour/queue = %#v", body)
	}

	// Defaults: general / png / no contour (contour details omitted) / no crop.
	remote := MediaReference{Kind: "image", URL: "https://cdn.example/product.jpg"}
	defaults := mediaKitImageRequestBody(t, adapter, GenerationRequest{Model: "remove-image-background", Images: []MediaReference{remote}})
	if defaults["image_url"] != remote.URL {
		t.Fatalf("url fallback image_url = %#v", defaults["image_url"])
	}
	if defaults["scene"] != "general" || defaults["output_format"] != "png" || defaults["need_contour"] != false || defaults["need_crop_background"] != false {
		t.Fatalf("defaults = %#v", defaults)
	}
	for _, key := range []string{"contour_color", "contour_size", "queue_id"} {
		if _, ok := defaults[key]; ok {
			t.Fatalf("default request leaked %s: %#v", key, defaults)
		}
	}
}

func TestMediaKitImageBackgroundRemovalValidations(t *testing.T) {
	adapter := mediaKitImageAdapter(t)
	img := MediaReference{Kind: "image", URL: "https://cdn.example/a.png"}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "remove-image-background"}}); err == nil || !strings.Contains(err.Error(), "1 张源图片") {
		t.Fatalf("missing image error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "remove-image-background", Images: []MediaReference{img, img}}}); err == nil || !strings.Contains(err.Error(), "1 张源图片") {
		t.Fatalf("two images error = %v", err)
	}
	for _, tc := range []struct {
		name string
		opts map[string]any
		want string
	}{
		{"bad scene", map[string]any{"scene": "animal"}, "scene 需为"},
		{"bad format", map[string]any{"output_format": "gif"}, "output_format 需为"},
		{"bad contour size", map[string]any{"contour_size": 101}, "contour_size"},
	} {
		_, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
			Model: "remove-image-background", Images: []MediaReference{img},
			ProviderOptions: map[string]map[string]any{mediaKitImageProvider: tc.opts},
		}})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s error = %v", tc.name, err)
		}
	}
}

func TestMediaKitImageBackgroundRemovalParseCreate(t *testing.T) {
	adapter := mediaKitImageAdapter(t)
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"task-1","task_type":"remove-image-background","result":{"image_url":"https://output.volcvideo.com/removed_bg_image.png?auth_key=x","image_size":45875,"image_width":800,"image_height":1200,"image_format":"png"},"request_id":"req-1"}`))
	if err != nil {
		t.Fatalf("ParseCreate: %v", err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Images) != 1 {
		t.Fatalf("created = %#v", created)
	}
	image := created.Result.Images[0]
	if image.URL != "https://output.volcvideo.com/removed_bg_image.png?auth_key=x" || !image.Ephemeral {
		t.Fatalf("image = %#v", image)
	}

	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"request_id":"req-2","error":{"code":"InvalidParameter","message":"The parameter scene is invalid.","type":"BadRequest"}}`))
	if err != nil {
		t.Fatalf("ParseCreate failure: %v", err)
	}
	if failed.Status != StatusFailed || failed.Message != "The parameter scene is invalid." {
		t.Fatalf("failed = %#v", failed)
	}
}

func TestMediaKitImagePackageContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin-packages", "volcengine-mediakit-image.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	iface := string(pkg.Files["docs/interface.md"])
	if !strings.Contains(iface, "响应") {
		t.Fatal("interface documentation must describe response mapping")
	}
	expected := strings.TrimSpace(string(pkg.Files["README.md"])) + "\n\n---\n\n" + strings.TrimSpace(iface)
	if strings.TrimSpace(pkg.Manifest.Metadata.Documentation) != expected {
		t.Fatal("manifest.documentation does not contain the packaged README and interface document")
	}
	assertManifestContractMatchesPackage(t, "volcengine-mediakit-image.yingce-plugin", pkg.ManifestRaw, iface)
	for _, field := range pkg.Manifest.Configuration.Fields {
		if !strings.Contains(iface, field.Name) {
			t.Fatalf("interface documentation is missing configuration field %q", field.Name)
		}
	}
	for _, provider := range pkg.Manifest.Contributes.Providers {
		for _, parameter := range provider.Parameters {
			if strings.TrimSpace(parameter.Name) == "" || strings.TrimSpace(parameter.Type) == "" || strings.TrimSpace(parameter.Mapping) == "" || strings.TrimSpace(parameter.Description) == "" {
				t.Fatalf("incomplete parameter documentation: %#v", parameter)
			}
			if !strings.Contains(iface, parameter.Name) {
				t.Fatalf("interface documentation is missing provider parameter %q", parameter.Name)
			}
		}
	}
}
