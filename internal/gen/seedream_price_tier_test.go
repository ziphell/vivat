package gen

import (
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/pricing"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSeedream55QuoteUsesResolutionTier(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	const pack = `{
  "schemaVersion":1,"name":"seedream-tiers","currency":"CNY",
  "entries":{"vivat-api-ark-image/volcengine/doubao-seedream-5-5-261028":{"tiers":[
    {"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1,"selectorRange":{"image_pixels":{"lte":2360000}}},
    {"meter":"images","unit":"per_item","unitPrice":0.23,"inputImagePrice":0.05,"freeInputImages":1}
  ],"estimateTiers":[
    {"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1,"selectorRange":{"image_pixels":{"lte":2360000}}},
    {"meter":"images","unit":"per_item","unitPrice":0.23,"inputImagePrice":0.05,"freeInputImages":1}
  ]}}}`
	if _, _, err := pricing.Install(home, []byte(pack)); err != nil {
		t.Fatalf("install pack: %v", err)
	}
	adapter, err := LoadAdapter("vivat-api-ark-image", protocol.CapabilityImage)
	if err != nil {
		t.Fatalf("load adapter: %v", err)
	}
	cases := []struct {
		name     string
		aspect   string
		res      string
		count    int
		images   int
		wantCost int64
		wantTier int
	}{
		{"1k 16:9 low", "16:9", "1k", 1, 0, 130000, 1},
		{"1.5k 16:9 exactly under threshold", "16:9", "1.5k", 1, 0, 130000, 1},
		{"1.5k 4:3 over threshold", "4:3", "1.5k", 1, 0, 230000, 2},
		{"default resolution is 2k", "1:1", "", 1, 0, 230000, 2},
		{"count 2 low", "16:9", "1k", 2, 0, 260000, 1},
		{"low + 2 input images (1 free)", "1024x1024", "", 1, 2, 180000, 1},
	}
	for _, tc := range cases {
		req := Request{
			Capability: protocol.CapabilityImage, ProviderID: "vivat-api",
			Model: "volcengine/doubao-seedream-5-5-261028", Prompt: "a cat",
			AspectRatio: tc.aspect, Resolution: tc.res, ImageCount: tc.count,
		}
		for i := 0; i < tc.images; i++ {
			req.Images = append(req.Images, protocol.MediaReference{Kind: "image", URL: "https://example.test/in.png"})
		}
		q := computeQuote(req, adapter, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
		if q == nil || q.Microcredits != tc.wantCost || q.Tier != tc.wantTier {
			t.Fatalf("%s: quote = %+v, want cost %d tier %d", tc.name, q, tc.wantCost, tc.wantTier)
		}
	}
}
