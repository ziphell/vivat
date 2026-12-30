package protocol

import (
	"context"
	"testing"
)

// metaso-h3 视频生成的 context_ir_enabled 协议层默认 false（显式覆盖 metaso 控制台全局开关），
// 需要生成侧 Context IR 增强时必须显式传 true。
func TestMetasoH3ContextIRDefaultsOff(t *testing.T) {
	adapter := officialPackageAdapter(t, "metaso-h3.yingce-plugin", "metaso-h3")

	spec, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "MiniMax-H3", Prompt: "a clip", Duration: 5, AspectRatio: "16:9",
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, spec)
	if body["context_ir_enabled"] != false {
		t.Fatalf("default context_ir_enabled = %#v, want false (body=%#v)", body["context_ir_enabled"], body)
	}

	spec, err = adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "MiniMax-H3", Prompt: "a clip", Duration: 5, AspectRatio: "16:9",
		ProviderOptions: map[string]map[string]any{"metaso-h3": {"context_ir_enabled": true}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body = manifestTestBody(t, spec)
	if body["context_ir_enabled"] != true {
		t.Fatalf("context_ir_enabled override = %#v, want true (body=%#v)", body["context_ir_enabled"], body)
	}
}
