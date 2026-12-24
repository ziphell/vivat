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
			"tools": {Protocol: "image-tools-remove-background", Models: []string{"bria/remove-background"}},
		},
	}
	all := Describe(cfg, Options{})
	if len(all) != 3 {
		t.Fatalf("all models = %d (%+v)", len(all), all)
	}
	var tool *Model
	for i := range all {
		if all[i].ID == "bria/remove-background" && all[i].Ref == "tools://bria/remove-background" {
			tool = &all[i]
		}
	}
	if tool == nil || tool.Kind != "processing" || len(tool.Actions) != 1 || tool.Actions[0] != "cutout" || tool.Description == "" {
		t.Fatalf("processing tool view = %+v", tool)
	}
	byAction := Describe(cfg, Options{Action: "cutout"})
	if len(byAction) != 1 || byAction[0].ID != "bria/remove-background" {
		t.Fatalf("action filter = %+v", byAction)
	}
	if none := Describe(cfg, Options{Action: "smart-crop"}); len(none) != 0 {
		t.Fatalf("unexpected smart-crop action candidates = %+v", none)
	}
	var ds *Model
	for i := range all {
		if all[i].ID == "deepseek-chat" && all[i].Ref == "ds://deepseek-chat" {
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
	if len(imageOnly) != 2 || imageOnly[0].ID != "agnes-image" || imageOnly[1].ID != "bria/remove-background" || imageOnly[1].Kind != "processing" {
		t.Fatalf("capability filter = %+v", imageOnly)
	}
	allowed := Describe(cfg, Options{Allow: []string{"ds/*"}})
	if len(allowed) != 1 || allowed[0].ID != "deepseek-chat" {
		t.Fatalf("allow filter = %+v", allowed)
	}
}
