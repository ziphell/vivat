package modelview

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func TestDescribeUnifiesModelViewAndFilters(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"ds":    {Protocol: "deepseek-chat", Models: []string{"deepseek-chat"}},
			"img":   {Protocol: "agnes-image", Models: []string{"agnes-image"}},
			"tools": {Protocol: "volcengine-mediakit-smart-crop-image", Models: []string{"smart-crop-image"}},
		},
	}
	all := Describe(cfg, Options{})
	if len(all) != 3 {
		t.Fatalf("all models = %d (%+v)", len(all), all)
	}
	var tool *Model
	for i := range all {
		if all[i].ID == "tools/smart-crop-image" {
			tool = &all[i]
		}
	}
	if tool == nil || tool.Kind != "processing" || len(tool.Roles) != 1 || tool.Roles[0] != "smart-crop" || tool.Description == "" {
		t.Fatalf("processing tool view = %+v", tool)
	}
	byRole := Describe(cfg, Options{Role: "smart-crop"})
	if len(byRole) != 1 || byRole[0].ID != "tools/smart-crop-image" {
		t.Fatalf("role filter = %+v", byRole)
	}
	if none := Describe(cfg, Options{Role: "cutout"}); len(none) != 0 {
		t.Fatalf("unexpected cutout role candidates = %+v", none)
	}
	var ds *Model
	for i := range all {
		if all[i].ID == "ds/deepseek-chat" {
			ds = &all[i]
		}
	}
	if ds == nil || ds.Provider != "ds" || ds.Model != "deepseek-chat" || ds.InputCaps == nil || ds.Kind != "" {
		t.Fatalf("deepseek model view = %+v", ds)
	}
	if ds.InputCaps.Source == "" {
		t.Fatalf("inputCaps missing source: %+v", ds.InputCaps)
	}
	imageOnly := Describe(cfg, Options{Capability: "image"})
	if len(imageOnly) != 2 || imageOnly[0].ID != "img/agnes-image" || imageOnly[1].ID != "tools/smart-crop-image" || imageOnly[1].Kind != "processing" {
		t.Fatalf("capability filter = %+v", imageOnly)
	}
	allowed := Describe(cfg, Options{Allow: []string{"ds/*"}})
	if len(allowed) != 1 || allowed[0].ID != "ds/deepseek-chat" {
		t.Fatalf("allow filter = %+v", allowed)
	}
}
