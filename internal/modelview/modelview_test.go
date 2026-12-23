package modelview

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestDescribeUnifiesModelViewAndFilters(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ds":  {Protocol: "deepseek-chat", Models: []string{"deepseek-chat"}},
			"img": {Protocol: "agnes-image", Models: []string{"agnes-image"}},
		},
	}
	all := Describe(cfg, Options{})
	if len(all) != 2 {
		t.Fatalf("all models = %d (%+v)", len(all), all)
	}
	var ds *Model
	for i := range all {
		if all[i].ID == "ds/deepseek-chat" {
			ds = &all[i]
		}
	}
	if ds == nil || ds.Provider != "ds" || ds.Model != "deepseek-chat" || ds.InputCaps == nil {
		t.Fatalf("deepseek model view = %+v", ds)
	}
	if ds.InputCaps.Source == "" {
		t.Fatalf("inputCaps missing source: %+v", ds.InputCaps)
	}
	imageOnly := Describe(cfg, Options{Capability: "image"})
	if len(imageOnly) != 1 || imageOnly[0].ID != "img/agnes-image" {
		t.Fatalf("capability filter = %+v", imageOnly)
	}
	allowed := Describe(cfg, Options{Allow: []string{"ds/*"}})
	if len(allowed) != 1 || allowed[0].ID != "ds/deepseek-chat" {
		t.Fatalf("allow filter = %+v", allowed)
	}
}
