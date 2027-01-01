package pricing

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateSelectorRange(t *testing.T) {
	const pack = `{
  "schemaVersion":1,"name":"seedream-pixel-tiers","currency":"CNY",
  "entries":{"p/seedream-5.5":{"tiers":[
    {"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1,"selectorRange":{"image_pixels":{"lte":2360000}}},
    {"meter":"images","unit":"per_item","unitPrice":0.23,"inputImagePrice":0.05,"freeInputImages":1}
  ],"estimateTiers":[
    {"meter":"images","unit":"per_item","unitPrice":0.13,"inputImagePrice":0.05,"freeInputImages":1,"selectorRange":{"image_pixels":{"lte":2360000}}},
    {"meter":"images","unit":"per_item","unitPrice":0.23,"inputImagePrice":0.05,"freeInputImages":1}
  ]}}}`
	ix := mustIndex(t, pack)
	at := time.Now()
	low := ix.Quote([]string{"p/seedream-5.5"}, QuoteInput{
		Usage:    Usage{Images: 1, InputImages: 1},
		Selector: map[string]string{"image_pixels": "2359296"},
	}, at)
	if low == nil || low.Microcredits != 130000 || low.Tier != 1 {
		t.Fatalf("low quote = %+v", low)
	}
	high := ix.Quote([]string{"p/seedream-5.5"}, QuoteInput{
		Usage:    Usage{Images: 1, InputImages: 2},
		Selector: map[string]string{"image_pixels": "2408448"},
	}, at)
	if high == nil || high.Microcredits != 280000 || high.Tier != 2 {
		t.Fatalf("high quote = %+v", high)
	}
	// Missing numeric fact cannot match the range tier; falls back to default.
	missing := ix.Quote([]string{"p/seedream-5.5"}, QuoteInput{Usage: Usage{Images: 1}}, at)
	if missing == nil || missing.Microcredits != 230000 || missing.Tier != 2 {
		t.Fatalf("missing fact quote = %+v", missing)
	}
	if _, err := ParseAndValidate([]byte(`{"schemaVersion":1,"name":"bad","entries":{"p/m":{"tiers":[{"meter":"images","unit":"per_item","unitPrice":1,"selectorRange":{"image_pixels":{}}}]}}}`)); err == nil || !strings.Contains(err.Error(), "no bounds") {
		t.Fatalf("empty selectorRange err = %v", err)
	}
}
