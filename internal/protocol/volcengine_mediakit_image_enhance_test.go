package protocol

import (
	"context"
	"strings"
	"testing"
)

func mediaKitEnhanceImageAdapter(t *testing.T) Adapter {
	t.Helper()
	return officialPackageAdapter(t, "volcengine-mediakit-image.yingce-plugin", "volcengine-mediakit-enhance-image")
}

func TestVolcengineMediaKitEnhanceImageBuildsCreateRequest(t *testing.T) {
	adapter := mediaKitEnhanceImageAdapter(t)
	md := adapter.Metadata()
	if !md.Kind.IsProcessing() || md.RequiresPublicMediaURLs {
		t.Fatalf("metadata = %#v", md)
	}
	foundAction := false
	for _, action := range md.Actions {
		if action == "image-enhance" {
			foundAction = true
		}
	}
	if !foundAction {
		t.Fatalf("actions = %#v", md.Actions)
	}
	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "enhance-image",
		Images: []MediaReference{{URL: "https://cdn.example/source.jpg"}},
		ProviderOptions: map[string]map[string]any{
			"volcengine-mediakit-enhance-image": {
				"tool_version": "professional", "multiple": 2.5, "target_width": 1920, "target_height": 1080,
				"enable_correct_color": false, "generative_enhance_mode": "fidelity_first", "queue_id": "q1",
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Method != "POST" || spec.Path != "/api/v1/tools-sync/enhance-image" || spec.ContentType != "application/json" {
		t.Fatalf("create spec = %#v", spec)
	}
	body := manifestTestBody(t, spec)
	want := map[string]any{
		"image_url": "https://cdn.example/source.jpg", "tool_version": "professional", "multiple": float64(2.5),
		"target_width": float64(1920), "target_height": float64(1080),
		"enable_correct_color": false, "generative_enhance_mode": "fidelity_first", "queue_id": "q1",
	}
	for k, v := range want {
		if body[k] != v {
			t.Fatalf("%s = %#v, want %#v (body=%#v)", k, body[k], v, body)
		}
	}
	// Local upload: media.uploadId (mediakit://file_id) wins over raw value.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:  "enhance-image",
		Images: []MediaReference{{URL: "local.png", Metadata: map[string]any{MediaUploadIDKey: "mediakit://file-1"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["image_url"] != "mediakit://file-1" || body["tool_version"] != "standard" {
		t.Fatalf("upload body = %#v", body)
	}
	for _, omit := range []string{"multiple", "target_width", "target_height", "enable_correct_color", "generative_enhance_mode", "queue_id"} {
		if _, ok := body[omit]; ok {
			t.Fatalf("unset %s must be omitted: %#v", omit, body)
		}
	}
}

func TestVolcengineMediaKitEnhanceImageValidation(t *testing.T) {
	adapter := mediaKitEnhanceImageAdapter(t)
	valid := func() GenerationRequest {
		return GenerationRequest{Model: "enhance-image", Images: []MediaReference{{URL: "https://cdn.example/a.jpg"}}}
	}
	tests := []struct {
		name    string
		mutate  func(*GenerationRequest)
		message string
	}{
		{"no image", func(r *GenerationRequest) { r.Images = nil }, "1 张"},
		{"two images", func(r *GenerationRequest) {
			r.Images = append(r.Images, MediaReference{URL: "https://cdn.example/b.jpg"})
		}, "1 张"},
		{"bad version", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"tool_version": "ultra"}}
		}, "tool_version"},
		{"standard multiple too large", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"multiple": 9}}
		}, "multiple"},
		{"multiple below range", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"tool_version": "professional", "multiple": 0.5}}
		}, "multiple"},
		{"target width out of range", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"target_width": 50}}
		}, "target_width"},
		{"bad generative mode", func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"generative_enhance_mode": "creative"}}
		}, "generative_enhance_mode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := valid()
			tt.mutate(&req)
			if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: req}); err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("err = %v, want %q", err, tt.message)
			}
		})
	}
	for _, mutate := range []func(*GenerationRequest){
		func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"tool_version": "professional", "multiple": 30}}
		},
		func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"tool_version": "standard", "multiple": 8}}
		},
		func(r *GenerationRequest) {
			r.ProviderOptions = map[string]map[string]any{"volcengine-mediakit-enhance-image": {"target_width": 10240, "target_height": 64}}
		},
	} {
		req := valid()
		mutate(&req)
		if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: req}); err != nil {
			t.Fatalf("boundary rejected: %v", err)
		}
	}
}

func TestVolcengineMediaKitEnhanceImageResponse(t *testing.T) {
	adapter := mediaKitEnhanceImageAdapter(t)
	ok, err := adapter.ParseCreate(context.Background(), []byte(`{"success":true,"task_id":"amk-tool-enhance-image-1","task_type":"enhance-image","result":{"image_format":"jpg","image_height":3264,"image_size":7346551,"image_url":"https://out.example/enhanced.jpg?auth_key=1","image_width":4896},"expires_at":1778573984}`))
	if err != nil || ok.Status != StatusSucceeded || ok.Result == nil || len(ok.Result.Images) != 1 || ok.Result.Images[0].URL != "https://out.example/enhanced.jpg?auth_key=1" || !ok.Result.Images[0].Ephemeral {
		t.Fatalf("ok = %#v err=%v", ok, err)
	}
	failed, err := adapter.ParseCreate(context.Background(), []byte(`{"success":false,"error":{"code":"InvalidParameter","type":"BadRequest","message":"bad image"}}`))
	if err != nil || failed.Status != StatusFailed || !strings.Contains(failed.Message, "bad image") {
		t.Fatalf("failed = %#v err=%v", failed, err)
	}
}
