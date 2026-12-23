package protocol

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const volcengineImageSegProvider = "volcengine-image-seg"

var volcengineImageSegPNG = []byte("\x89PNG\r\n\x1a\nout")

func volcengineImageSegAdapter(t *testing.T) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-image-seg.yingce-plugin", volcengineImageSegProvider)
}

func volcengineImageSegRequestBody(t *testing.T, adapter Adapter, request GenerationRequest) map[string]any {
	t.Helper()
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatalf("BuildCreate: %v", err)
	}
	if spec.Method != "POST" || spec.Path != "/api/common/v3/process" || !spec.OriginPath || spec.ContentType != "application/json" {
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

func TestVolcengineImageSegPackageContract(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "plugin-packages", "volcengine-image-seg.yingce-plugin"))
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
	assertManifestContractMatchesPackage(t, "volcengine-image-seg.yingce-plugin", pkg.ManifestRaw, iface)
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

func TestVolcengineImageSegSaliencyDefaultsAndOptions(t *testing.T) {
	adapter := volcengineImageSegAdapter(t)
	rawBase64 := base64.StdEncoding.EncodeToString(volcengineImageSegPNG)
	image := MediaReference{Kind: "image", MIMEType: "image/png", DataURL: "data:image/png;base64," + rawBase64}

	body := volcengineImageSegRequestBody(t, adapter, GenerationRequest{
		Model:  "saliency_seg",
		Images: []MediaReference{image},
	})
	if body["req_key"] != "saliency_seg" {
		t.Fatalf("req_key = %#v", body["req_key"])
	}
	payload, _ := body["binary_data_base64"].([]any)
	if len(payload) != 1 || payload[0] != rawBase64 {
		t.Fatalf("binary_data_base64 = %#v", body["binary_data_base64"])
	}
	if _, ok := body["image_urls"]; ok {
		t.Fatalf("local image must not populate image_urls: %#v", body)
	}
	if body["only_mask"] != float64(3) || body["refine_mask"] != float64(0) {
		t.Fatalf("saliency defaults = only_mask %#v refine_mask %#v", body["only_mask"], body["refine_mask"])
	}
	rgb, _ := body["rgb"].([]any)
	if len(rgb) != 3 || rgb[0] != float64(-1) || rgb[1] != float64(-1) || rgb[2] != float64(-1) {
		t.Fatalf("rgb = %#v, want [-1,-1,-1]", body["rgb"])
	}
	for _, key := range []string{"max_entity", "return_format", "req_json"} {
		if _, ok := body[key]; ok {
			t.Fatalf("saliency request leaked %s: %#v", key, body)
		}
	}

	custom := volcengineImageSegRequestBody(t, adapter, GenerationRequest{
		Model:  "saliency_seg",
		Images: []MediaReference{image},
		ProviderOptions: map[string]map[string]any{
			volcengineImageSegProvider: {"only_mask": 0, "refine_mask": 2, "rgb": []any{255, 255, 255}},
		},
	})
	if custom["only_mask"] != float64(0) || custom["refine_mask"] != float64(2) {
		t.Fatalf("custom only_mask=%#v refine_mask=%#v", custom["only_mask"], custom["refine_mask"])
	}
	if rgb, _ := custom["rgb"].([]any); len(rgb) != 3 || rgb[0] != float64(255) {
		t.Fatalf("custom rgb = %#v", custom["rgb"])
	}
}

func TestVolcengineImageSegEntityAndRemoteURL(t *testing.T) {
	adapter := volcengineImageSegAdapter(t)
	remote := MediaReference{Kind: "image", URL: "https://cdn.example/src.png"}

	body := volcengineImageSegRequestBody(t, adapter, GenerationRequest{
		Model:  "entity_seg",
		Images: []MediaReference{remote},
	})
	if body["req_key"] != "entity_seg" {
		t.Fatalf("req_key = %#v", body["req_key"])
	}
	if urls, _ := body["image_urls"].([]any); len(urls) != 1 || urls[0] != remote.URL {
		t.Fatalf("image_urls = %#v", body["image_urls"])
	}
	if _, ok := body["binary_data_base64"]; ok {
		t.Fatalf("URL image must not populate binary_data_base64: %#v", body)
	}
	if body["max_entity"] != float64(20) || body["return_format"] != float64(1) {
		t.Fatalf("entity defaults = max_entity %#v return_format %#v", body["max_entity"], body["return_format"])
	}
	for _, key := range []string{"only_mask", "refine_mask", "rgb"} {
		if _, ok := body[key]; ok {
			t.Fatalf("entity request leaked %s: %#v", key, body)
		}
	}

	custom := volcengineImageSegRequestBody(t, adapter, GenerationRequest{
		Model:  "entity_seg",
		Images: []MediaReference{remote},
		ProviderOptions: map[string]map[string]any{
			volcengineImageSegProvider: {"max_entity": 8, "return_format": 0},
		},
	})
	if custom["max_entity"] != float64(8) || custom["return_format"] != float64(0) {
		t.Fatalf("custom entity opts = %#v", custom)
	}
}

func TestVolcengineImageSegValidations(t *testing.T) {
	adapter := volcengineImageSegAdapter(t)
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "saliency_seg"}}); err == nil || !strings.Contains(err.Error(), "1 张源图片") {
		t.Fatalf("missing image error = %v", err)
	}
	img := MediaReference{Kind: "image", URL: "https://cdn.example/a.png"}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "unknown_seg", Images: []MediaReference{img}}}); err == nil || !strings.Contains(err.Error(), "saliency_seg") {
		t.Fatalf("unknown model error = %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "saliency_seg", Images: []MediaReference{img, img},
	}}); err == nil || !strings.Contains(err.Error(), "1 张源图片") {
		t.Fatalf("two images error = %v", err)
	}
}

func TestVolcengineImageSegParseCreate(t *testing.T) {
	adapter := volcengineImageSegAdapter(t)
	raw := base64.StdEncoding.EncodeToString(volcengineImageSegPNG)

	created, err := adapter.ParseCreate(context.Background(), []byte(`{"code":10000,"data":{"algorithm_base_resp":{"status_code":0,"status_message":"Success"},"binary_data_base64":["`+raw+`"]},"message":"Success","request_id":"req-1","status":10000}`))
	if err != nil {
		t.Fatalf("ParseCreate: %v", err)
	}
	if created.Status != StatusSucceeded || created.Result == nil || len(created.Result.Images) != 1 {
		t.Fatalf("created = %#v", created)
	}
	if got := created.Result.Images[0].DataURL; got != "data:image/png;base64,"+raw {
		t.Fatalf("image data URL = %q", got)
	}

	layers, err := adapter.ParseCreate(context.Background(), []byte(`{"code":10000,"data":{"algorithm_base_resp":{"status_code":0,"status_message":"Success"},"binary_data_base64":["`+raw+`","`+raw+`","`+raw+`"]},"message":"Success","status":10000}`))
	if err != nil || layers.Status != StatusSucceeded || layers.Result == nil || len(layers.Result.Images) != 3 {
		t.Fatalf("layers = %#v err = %v", layers, err)
	}

	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"code":61003,"data":null,"message":"Invalid Input Image: Image do not contain segment object","status":61003}`))
	if err != nil {
		t.Fatalf("ParseCreate failure: %v", err)
	}
	if failed.Status != StatusFailed || !strings.Contains(failed.Message, "Invalid Input Image") {
		t.Fatalf("failed = %#v", failed)
	}

	algoFailed, err := adapter.ParseCreate(context.Background(), []byte(`{"code":10000,"data":{"algorithm_base_resp":{"status_code":61003,"status_message":"no segment object"}},"message":"Success","status":10000}`))
	if err != nil {
		t.Fatalf("ParseCreate algorithm failure: %v", err)
	}
	if algoFailed.Status != StatusFailed || algoFailed.Message != "no segment object" {
		t.Fatalf("algoFailed = %#v", algoFailed)
	}
}
