package modelview

import (
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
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
		if all[i].ID == "tools://bria/remove-background" {
			tool = &all[i]
		}
	}
	if tool == nil || tool.Kind != "processing" || len(tool.Actions) != 1 || tool.Actions[0] != "cutout" || tool.Description == "" {
		t.Fatalf("processing tool view = %+v", tool)
	}
	byAction := Describe(cfg, Options{Action: "cutout"})
	if len(byAction) != 1 || byAction[0].ID != "tools://bria/remove-background" {
		t.Fatalf("action filter = %+v", byAction)
	}
	if none := Describe(cfg, Options{Action: "smart-crop"}); len(none) != 0 {
		t.Fatalf("unexpected smart-crop action candidates = %+v", none)
	}
	var ds *Model
	for i := range all {
		if all[i].ID == "ds://deepseek-chat" {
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
	if len(imageOnly) != 2 || imageOnly[0].ID != "img://agnes-image" || imageOnly[1].ID != "tools://bria/remove-background" || imageOnly[1].Kind != "processing" {
		t.Fatalf("capability filter = %+v", imageOnly)
	}
	allowed := Describe(cfg, Options{Allow: []string{"ds/*"}})
	if len(allowed) != 1 || allowed[0].ID != "ds://deepseek-chat" {
		t.Fatalf("allow filter = %+v", allowed)
	}
}

func TestHappyWanModelViewExposesSelectableModesAndReferenceMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{Providers: map[string]config.Provider{
		"hw": {Protocol: "dashscope-happywan-video", Models: []string{"happywan"}},
	}}
	entries := Describe(cfg, Options{Home: home})
	if len(entries) != 1 {
		t.Fatalf("entries = %d", len(entries))
	}
	m := entries[0]
	if len(m.ReferenceInputs) != 3 {
		t.Fatalf("referenceInputs = %v", m.ReferenceInputs)
	}
	if m.ReferenceLimits == nil || m.ReferenceLimits.PromptMaxChars != 25000 || m.ReferenceLimits.MaxImages != 50 || m.ReferenceLimits.MaxVideos != 10 || m.ReferenceLimits.MaxAudios != 10 || m.ReferenceLimits.MaxVideoDurationSeconds != 45 || m.ReferenceLimits.RoleLimits["first_frame"] != 1 {
		t.Fatalf("referenceLimits = %+v", m.ReferenceLimits)
	}
	if m.SlotNaming["image"] == "" || m.SlotNaming["video"] == "" {
		t.Fatalf("slotNaming = %+v", m.SlotNaming)
	}
	if m.DefaultMode != "generate" || len(m.Modes) != 4 {
		t.Fatalf("modes=%v defaultMode=%q", m.Modes, m.DefaultMode)
	}
	var edit *protocol.ManifestMode
	for i := range m.Modes {
		if m.Modes[i].Selectable == nil || !*m.Modes[i].Selectable {
			t.Fatalf("HappyWan mode %s should expose selectable=true: %+v", m.Modes[i].ID, m.Modes[i])
		}
		if m.Modes[i].ID == "edit" {
			edit = &m.Modes[i]
		}
	}
	if edit == nil || edit.Preset == nil || edit.Preset.Duration == nil || *edit.Preset.Duration != -1 || edit.Preset.AspectRatio != "adaptive" || len(edit.Constraints) == 0 {
		t.Fatalf("edit mode = %+v", edit)
	}
}

func TestAutoDerivedModesAreMarkedNotSelectable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	cfg := &config.Config{Providers: map[string]config.Provider{
		"aud": {Protocol: "volcengine-ark-audio", Models: []string{"doubao-seed-audio-1-5-261128"}},
	}}
	entries := Describe(cfg, Options{Home: home})
	if len(entries) != 1 || len(entries[0].Modes) == 0 {
		t.Fatalf("entries = %+v", entries)
	}
	for _, mode := range entries[0].Modes {
		if protocol.ModeSelectable(mode) {
			t.Fatalf("derived mode %s should not be selectable: %+v", mode.ID, mode)
		}
	}
}
