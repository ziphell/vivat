package gen

import (
	"strings"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestQwen37ContextTierQuote(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion":1,"name":"qwen-tiers","currency":"CNY",
  "entries":{"vivat-api-chat/dashscope/qwen3.7-flash":{"tiers":[
    {"inputPerMillion":0.2,"cachedPerMillion":0.04,"outputPerMillion":0.8,"selectorRange":{"input_tokens":{"lte":32000}}},
    {"inputPerMillion":0.6,"cachedPerMillion":0.12,"outputPerMillion":2.4,"selectorRange":{"input_tokens":{"gt":32000,"lte":256000}}},
    {"inputPerMillion":1.2,"cachedPerMillion":0.24,"outputPerMillion":4.8,"selectorRange":{"input_tokens":{"gt":256000}}}
  ]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-chat", protocol.CapabilityText)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	low := computeQuote(Request{Capability: protocol.CapabilityText, ProviderID: "vivat-api-chat", Model: "dashscope/qwen3.7-flash", Prompt: "hi", Extra: map[string]any{"maxTokens": float64(100)}}, adapter, at)
	if low == nil || low.Tier != 1 || low.Status != pricing.QuoteEstimated {
		t.Fatalf("low context quote = %+v", low)
	}
	// 33K CJK chars ≈ 33K input tokens → middle context tier.
	midReq := Request{Capability: protocol.CapabilityText, ProviderID: "vivat-api-chat", Model: "dashscope/qwen3.7-flash", Prompt: strings.Repeat("你", 33000), Extra: map[string]any{"maxTokens": float64(1000)}}
	mid := computeQuote(midReq, adapter, at)
	if mid == nil || mid.Tier != 2 || mid.Status != pricing.QuoteEstimated {
		t.Fatalf("mid context quote = %+v", mid)
	}
	ctx := selectorContext(Request{Capability: protocol.CapabilityText, ProviderID: "vivat-api-chat", Model: "dashscope/qwen3.7-flash"}, "", adapter, pricing.Usage{InputTextTokens: 300000})
	if ctx["input_tokens"] != "300000" {
		t.Fatalf("high context selector = %#v", ctx)
	}
}

func TestSeedanceQuoteDistinguishesVideoInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion":1,"name":"seedance-tiers","currency":"CNY",
  "entries":{"vivat-api-seedance/volcengine/doubao-seedance-2-5-260628":{"tiers":[
    {"outputPerMillion":19,"selector":{"content.type":"video_url"}},
    {"outputPerMillion":31}
  ]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-seedance", protocol.CapabilityVideo)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	req := Request{Capability: protocol.CapabilityVideo, ProviderID: "vivat-api-seedance", Model: "volcengine/doubao-seedance-2-5-260628", Prompt: "x", Duration: 5, Resolution: "1080P", AspectRatio: "16:9"}
	noVideo := computeQuote(req, adapter, at)
	// 5s × 1920×1080 × 24 / 1024 = 243000 tokens × 31/M = 7.533 元 = 7533000 microcredits
	if noVideo == nil || noVideo.Tier != 2 || noVideo.Microcredits != 7533000 {
		t.Fatalf("no-video quote = %+v", noVideo)
	}
	req.Videos = []protocol.MediaReference{{Kind: "video", URL: "https://example.test/ref.mp4"}}
	withVideo := computeQuote(req, adapter, at)
	// 243000 tokens × 19/M = 4.617 元 = 4617000 microcredits
	if withVideo == nil || withVideo.Tier != 1 || withVideo.Microcredits != 4617000 {
		t.Fatalf("with-video quote = %+v", withVideo)
	}
}

func TestSelectorContextVideoInput(t *testing.T) {
	ctx := selectorContext(Request{Capability: protocol.CapabilityVideo, Videos: []protocol.MediaReference{{Kind: "video"}}}, "", nil, pricing.Usage{})
	if ctx["content.type"] != "video_url" {
		t.Fatalf("video input context = %#v", ctx)
	}
	ctx = selectorContext(Request{Capability: protocol.CapabilityVideo}, "", nil, pricing.Usage{})
	if _, present := ctx["content.type"]; present {
		t.Fatalf("no video refs must not set content.type: %#v", ctx)
	}
}
