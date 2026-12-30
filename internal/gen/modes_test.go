package gen

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func happyWanTestConfig() *config.Config {
	return &config.Config{Providers: map[string]config.Provider{
		"hw": {Protocol: "dashscope-happywan-video", Models: []string{"happywan", "happywan-prime"}},
	}}
}

func TestApplyModePresetFillsHappyWanEditDefaults(t *testing.T) {
	cfg := happyWanTestConfig()
	req := Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "edit the sign", Mode: "edit"}
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatalf("ApplyRequestDefaults: %v", err)
	}
	if req.Mode != "edit" || req.Duration != -1 || req.AspectRatio != "adaptive" {
		t.Fatalf("mode edit request = %+v", req)
	}
	if got := req.ProviderOptions["dashscope-happywan-video"]["reference_task_type"]; got != "edit" {
		t.Fatalf("reference_task_type = %#v", got)
	}
	// Re-applying is idempotent (the preset values now equal what was filled).
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	if req.AspectRatio != "adaptive" || req.Duration != -1 || req.Mode != "edit" {
		t.Fatalf("re-apply changed values: %+v", req)
	}
}

func TestModePresetRejectsConflictingExplicitFlags(t *testing.T) {
	cfg := happyWanTestConfig()
	cases := []struct {
		name string
		req  Request
		want string
	}{
		{"aspect ratio", Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: "edit", AspectRatio: "16:9"}, "--mode edit requires --aspect-ratio adaptive (got 16:9)"},
		{"duration", Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: "edit", Duration: 5}, "--mode edit requires --duration -1 (got 5)"},
		{"provider option", Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: "edit", ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "reference"}}}, "providerOptions.dashscope-happywan-video.reference_task_type=edit"},
	}
	for _, tc := range cases {
		err := ApplyRequestDefaults(cfg, &tc.req)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want contains %q", tc.name, err, tc.want)
		}
	}
	// The protocol validation still catches callers that bypass --mode and set
	// the provider option directly.
	adapter, err := LoadAdapter("dashscope-happywan-video", protocol.CapabilityVideo)
	if err != nil {
		t.Fatal(err)
	}
	raw := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", AspectRatio: "16:9", Duration: 5,
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "edit"}},
	}
	if _, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Request: buildGenerationRequest(raw, adapter, "")}); err == nil || !strings.Contains(err.Error(), "ratio=adaptive") {
		t.Fatalf("raw providerOptions edit conflict should fail validation, got %v", err)
	}
}

func TestVivatAPISeedanceEditModeBillingHint(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"maas-video": {Protocol: "vivat-api-seedance", BaseURL: "https://api.vivat-ai.com", Models: []string{"volcengine/doubao-seedance-2-5-260628"}},
	}}
	req := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "maas-video", Model: "volcengine/doubao-seedance-2-5-260628",
		Prompt: "edit the sign", Mode: "edit", DryRun: true,
		Videos: []protocol.MediaReference{{
			URL: "https://media.vivat-ai.com/in.mp4", Kind: "video", Role: "reference_video",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: 12.5},
		}},
	}
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatalf("ApplyRequestDefaults: %v", err)
	}
	if req.Duration != -1 || req.AspectRatio != "adaptive" || req.ProviderOptions["vivat-api-seedance"]["omni_reference_task_type"] != "edit" {
		t.Fatalf("seedance edit preset = %+v / %+v", req, req.ProviderOptions)
	}
	res, err := Run(context.Background(), cfg, req)
	if err != nil || res == nil || res.Plan == nil {
		t.Fatalf("edit dry-run: res=%+v err=%v", res, err)
	}
	raw, _ := json.Marshal(res.Plan.Body)
	for _, want := range []string{`"duration":-1`, `"ratio":"adaptive"`, `"omni_reference_task_type":"edit"`, `"reference_video_duration":12.5`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("edit plan body missing %s: %s", want, raw)
		}
	}
	// Extend keeps the caller's extension duration and only adds the mode flag.
	ext := req
	ext.Mode = "extend"
	ext.Duration = 5
	ext.ProviderOptions = nil
	ext.DryRun = true
	if err := ApplyRequestDefaults(cfg, &ext); err != nil {
		t.Fatalf("extend defaults: %v", err)
	}
	res, err = Run(context.Background(), cfg, ext)
	if err != nil || res == nil || res.Plan == nil {
		t.Fatalf("extend dry-run: res=%+v err=%v", res, err)
	}
	raw, _ = json.Marshal(res.Plan.Body)
	for _, want := range []string{`"duration":5`, `"ratio":"adaptive"`, `"omni_reference_task_type":"extend"`, `"reference_video_duration":12.5`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("extend plan body missing %s: %s", want, raw)
		}
	}
}

func TestApplyModePresetHappyWanReferenceExtendAndGenerate(t *testing.T) {
	cfg := happyWanTestConfig()
	cases := []struct {
		mode      string
		wantTask  string
		wantRatio string
		wantDur   int
	}{
		{"reference", "reference", "", 0},
		{"extend", "extend", "adaptive", 0},
		{"generate", "", "", 0},
		{"auto", "", "", 0},
	}
	for _, tc := range cases {
		req := Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: tc.mode}
		if err := ApplyRequestDefaults(cfg, &req); err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		gotTask := ""
		if ns := req.ProviderOptions["dashscope-happywan-video"]; ns != nil {
			gotTask, _ = ns["reference_task_type"].(string)
		}
		if gotTask != tc.wantTask || req.AspectRatio != tc.wantRatio || req.Duration != tc.wantDur {
			t.Fatalf("%s: task=%q ratio=%q duration=%d", tc.mode, gotTask, req.AspectRatio, req.Duration)
		}
	}
}

func TestApplyModePresetExtendValidation(t *testing.T) {
	cfg := happyWanTestConfig()
	adapter, err := LoadAdapter("dashscope-happywan-video", protocol.CapabilityVideo)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "extend", Mode: "extend",
		Videos: []protocol.MediaReference{{URL: "https://cdn.example/v.mp4", Kind: "video", Role: "reference_video"}},
	}
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatalf("extend defaults: %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Request: buildGenerationRequest(req, adapter, "")}); err != nil {
		t.Fatalf("extend with reference video rejected: %v", err)
	}
	req.Images = []protocol.MediaReference{{URL: "https://cdn.example/i.png", Kind: "image", Role: "reference_image"}}
	if _, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Request: buildGenerationRequest(req, adapter, "")}); err == nil || !strings.Contains(err.Error(), "仅接受 reference_video") {
		t.Fatalf("extend with image should be rejected with actionable message, got %v", err)
	}
}

func TestApplyModePresetErrorsAndUndeclaredProtocol(t *testing.T) {
	cfg := happyWanTestConfig()
	req := Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Mode: "bogus"}
	if err := ApplyRequestDefaults(cfg, &req); err == nil || !strings.Contains(err.Error(), "does not support --mode") || !strings.Contains(err.Error(), "edit") {
		t.Fatalf("unknown mode error = %v", err)
	}
	cfg2 := &config.Config{Providers: map[string]config.Provider{
		"w3": {Protocol: "dashscope-wan3-video", Models: []string{"wan3.0-video"}},
	}}
	// A protocol without selectable modes accepts only auto; any named mode
	// fails fast (including "generate", which is selectable only when declared).
	for _, mode := range []string{"edit", "generate"} {
		req2 := Request{Capability: protocol.CapabilityVideo, ProviderID: "w3", Model: "wan3.0-video", Mode: mode}
		if err := ApplyRequestDefaults(cfg2, &req2); err == nil || !strings.Contains(err.Error(), "declares no selectable modes") {
			t.Fatalf("no-selectable-modes protocol mode %q error = %v", mode, err)
		}
	}
	// Request-derived (auto) modes are not accepted as --mode values.
	cfg3 := &config.Config{Providers: map[string]config.Provider{
		"aud": {Protocol: "volcengine-ark-audio", Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	reqDerived := Request{Capability: protocol.CapabilityAudio, ProviderID: "aud", Model: "doubao-seed-audio-1-5-261128", Mode: "video_ref"}
	if err := ApplyRequestDefaults(cfg3, &reqDerived); err == nil || !strings.Contains(err.Error(), "declares no selectable modes") {
		t.Fatalf("derived-only mode should be rejected as --mode, got %v", err)
	}
	req3 := Request{Capability: protocol.CapabilityVideo, ProviderID: "w3", Model: "wan3.0-video", Mode: "auto", Prompt: "x"}
	if err := ApplyRequestDefaults(cfg2, &req3); err != nil {
		t.Fatalf("auto on undeclared protocol: %v", err)
	}
}

func TestModePresetBeatsProviderRequestDefaults(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"hw": {
			Protocol:        "dashscope-happywan-video",
			Models:          []string{"happywan"},
			RequestDefaults: &config.RequestDefaults{AspectRatio: "16:9", Duration: 5},
		},
	}}
	req := Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: "edit"}
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatal(err)
	}
	if req.AspectRatio != "adaptive" || req.Duration != -1 {
		t.Fatalf("mode preset should be filled before provider defaults: ratio=%q duration=%d", req.AspectRatio, req.Duration)
	}
}

func TestHappyWanBodyUsesModePreset(t *testing.T) {
	adapter, err := LoadAdapter("dashscope-happywan-video", protocol.CapabilityVideo)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "edit the sign", Mode: "edit",
		Videos: []protocol.MediaReference{{URL: "https://cdn.example/in.mp4", Kind: "video", Role: "reference_video"}},
	}
	if err := ApplyRequestDefaults(happyWanTestConfig(), &req); err != nil {
		t.Fatal(err)
	}
	spec, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Request: buildGenerationRequest(req, adapter, "")})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(spec.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	params, _ := body["parameters"].(map[string]any)
	if params["reference_task_type"] != "edit" || params["ratio"] != "adaptive" || params["duration"] != float64(-1) {
		t.Fatalf("body parameters = %#v", params)
	}
	// Edit requires a reference video.
	noVideo := Request{Capability: protocol.CapabilityVideo, ProviderID: "hw", Model: "happywan", Prompt: "x", Mode: "edit"}
	if err := ApplyRequestDefaults(happyWanTestConfig(), &noVideo); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.BuildCreate(context.Background(), protocol.RequestContext{BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Request: buildGenerationRequest(noVideo, adapter, "")}); err == nil || !strings.Contains(err.Error(), "必须提供参考视频") {
		t.Fatalf("edit without reference video should fail, got %v", err)
	}
}

func TestVivatAPIHappyWanEditModeSendsHint(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"gw": {Protocol: "vivat-api-dashscope-happywan-video", BaseURL: "https://api.vivat-ai.com", Models: []string{"dashscope/happywan"}},
	}}
	req := Request{
		Capability: protocol.CapabilityVideo, ProviderID: "gw", Model: "dashscope/happywan",
		Prompt: "edit the sign", Mode: "edit", DryRun: true,
		Videos: []protocol.MediaReference{{
			URL: "https://media.vivat-ai.com/in.mp4", Kind: "video", Role: "reference_video",
			Metadata: map[string]any{protocol.MediaDurationSecondsKey: 12.5},
		}},
	}
	if err := ApplyRequestDefaults(cfg, &req); err != nil {
		t.Fatalf("ApplyRequestDefaults: %v", err)
	}
	res, err := Run(context.Background(), cfg, req)
	if err != nil || res == nil || res.Plan == nil {
		t.Fatalf("edit dry-run: res=%+v err=%v", res, err)
	}
	raw, _ := json.Marshal(res.Plan.Body)
	for _, want := range []string{`"reference_video_duration":12.5`, `"reference_task_type":"edit"`, `"duration":-1`, `"ratio":"adaptive"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("HappyWan gateway edit body missing %s: %s", want, raw)
		}
	}
}
