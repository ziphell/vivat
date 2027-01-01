package protocol

import (
	"context"
	"strings"
	"testing"
)

func TestKlingOfficialImagePlugin(t *testing.T) {
	adapter := officialPackageAdapter(t, "kling-image.yingce-plugin", "kling-image")

	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-image-4.0", Prompt: "a cat poster", Resolution: "2K", AspectRatio: "1:1", ImageCount: 2, Watermark: true,
		Images: []MediaReference{{ID: "cat", Kind: "image", URL: "https://example.test/cat.png"}},
	}})
	if err != nil {
		t.Fatalf("4.0 build: %v", err)
	}
	if spec.Path != "/image-generation/kling-4.0" {
		t.Fatalf("4.0 path = %q", spec.Path)
	}
	body := manifestTestBody(t, spec)
	contents, _ := body["contents"].([]any)
	if len(contents) != 2 {
		t.Fatalf("4.0 contents = %#v", contents)
	}
	if c, _ := contents[0].(map[string]any); c["type"] != "prompt" || c["text"] != "a cat poster" {
		t.Fatalf("4.0 prompt content = %#v", contents[0])
	}
	if c, _ := contents[1].(map[string]any); c["type"] != "refer_image" || c["url"] != "https://example.test/cat.png" || c["id"] != "cat" {
		t.Fatalf("4.0 refer content = %#v", contents[1])
	}
	settings, _ := body["settings"].(map[string]any)
	if settings["resolution"] != "2k" || settings["aspect_ratio"] != "1:1" || settings["n"] != float64(2) {
		t.Fatalf("4.0 settings = %#v", settings)
	}
	opts, _ := body["options"].(map[string]any)
	wm, _ := opts["watermark_info"].(map[string]any)
	if wm["enabled"] != true {
		t.Fatalf("4.0 watermark = %#v", body["options"])
	}

	// 3.0 Omni path.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-image-3.0-omni", Prompt: "poster", Resolution: "4K",
		ProviderOptions: map[string]map[string]any{"kling-image": {"result_type": "series", "series_amount": "auto"}},
	}})
	if err != nil {
		t.Fatalf("3.0 omni build: %v", err)
	}
	if spec.Path != "/image-generation/kling-3.0-omni" {
		t.Fatalf("3.0 omni path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	settings, _ = body["settings"].(map[string]any)
	if settings["result_type"] != "series" || settings["series_amount"] != "auto" || settings["resolution"] != "4k" {
		t.Fatalf("3.0 omni settings = %#v", settings)
	}
	if _, hasN := settings["n"]; hasN {
		t.Fatalf("3.0 omni should omit unset n: %#v", settings)
	}

	// O1 path.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-image-o1", Prompt: "poster", Resolution: "1k",
	}})
	if err != nil {
		t.Fatalf("o1 build: %v", err)
	}
	if spec.Path != "/image-generation/kling-image-o1" {
		t.Fatalf("o1 path = %q", spec.Path)
	}

	// 3.0 default path.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-image-3.0", Prompt: "poster",
	}})
	if err != nil {
		t.Fatalf("3.0 build: %v", err)
	}
	if spec.Path != "/image-generation/kling-3.0" {
		t.Fatalf("3.0 path = %q", spec.Path)
	}

	// 4.0 long image via skill.
	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "kling-image-4.0", Prompt: "detail page", Resolution: "2k",
		ProviderOptions: map[string]map[string]any{"kling-image": {"skill": "ecommerce", "length": "long"}},
	}})
	if err != nil {
		t.Fatalf("long image build: %v", err)
	}
	if spec.Path != "/long-image-generation/kling-4.0" {
		t.Fatalf("long image path = %q", spec.Path)
	}
	body = manifestTestBody(t, spec)
	settings, _ = body["settings"].(map[string]any)
	if settings["skill"] != "ecommerce" || settings["length"] != "long" {
		t.Fatalf("long image settings = %#v", settings)
	}

	// Poll path/query and native Kling envelope parsing.
	pollSpec, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "t-123"})
	if err != nil {
		t.Fatalf("poll build: %v", err)
	}
	if pollSpec.Path != "/tasks" || len(pollSpec.Query["task_ids"]) != 1 || pollSpec.Query["task_ids"][0] != "t-123" {
		t.Fatalf("poll spec = %+v", pollSpec)
	}
	created, err := adapter.ParseCreate(context.Background(), []byte(`{"code":0,"message":"success","request_id":"r1","data":{"id":"t-123","status":"submitted"}}`))
	if err != nil || created.TaskID != "t-123" {
		t.Fatalf("create parse = %+v err=%v", created, err)
	}
	polled, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "t-123"}, []byte(`{"code":0,"message":"success","request_id":"r2","data":[{"id":"t-123","status":"succeeded","outputs":[{"type":"image","url":"https://cdn.example/a.png"},{"type":"image","url":"https://cdn.example/b.png"}]}]}`))
	if err != nil || polled.Status != StatusSucceeded || polled.Result == nil || len(polled.Result.Images) != 2 || polled.Result.Images[1].URL != "https://cdn.example/b.png" {
		t.Fatalf("poll parse = %+v err=%v", polled, err)
	}
	failed, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "t-123"}, []byte(`{"code":1201,"message":"bad task","data":[{"id":"t-123","status":"failed","message":"content blocked"}]}`))
	if err != nil {
		t.Fatalf("failed parse err: %v", err)
	}
	if failed.Status != StatusFailed || !strings.Contains(failed.Message, "content blocked") {
		t.Fatalf("failed parse = %+v", failed)
	}
}
