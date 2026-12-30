package protocol

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestHappyWanManifestDeclaresSelectableModesAndReferenceMetadata(t *testing.T) {
	data, err := os.ReadFile("../manifests/dashscope-happywan-video/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := LoadManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	md := adapter.Metadata()
	if want := []string{"image", "video", "audio"}; !reflect.DeepEqual(md.ReferenceInputs, want) {
		t.Fatalf("referenceInputs = %v", md.ReferenceInputs)
	}
	lim := md.ReferenceLimits
	if lim == nil || lim.PromptMaxChars != 25000 || lim.MaxImages != 50 || lim.MaxVideos != 10 || lim.MaxAudios != 10 ||
		lim.MaxVideoDurationSeconds != 45 || lim.MaxAudioDurationSeconds != 45 {
		t.Fatalf("referenceLimits = %+v", lim)
	}
	if lim.RoleLimits["first_frame"] != 1 || lim.RoleLimits["last_frame"] != 1 {
		t.Fatalf("roleLimits = %+v", lim.RoleLimits)
	}
	if md.SlotNaming["image"] == "" || md.SlotNaming["video"] == "" || md.SlotNaming["audio"] == "" {
		t.Fatalf("slotNaming = %+v", md.SlotNaming)
	}
	if len(md.ReferenceRoles) == 0 {
		t.Fatalf("referenceRoles missing")
	}
	if md.DefaultMode != "generate" {
		t.Fatalf("defaultMode = %q", md.DefaultMode)
	}
	if got := SelectableModeIDs(md.Modes); !reflect.DeepEqual(got, []string{"reference", "edit", "extend", "generate"}) {
		t.Fatalf("selectable modes = %v", got)
	}
	edit, ok := FindSelectableMode(md.Modes, "EDIT")
	if !ok || edit.Preset == nil || edit.Preset.Duration == nil || *edit.Preset.Duration != -1 || edit.Preset.AspectRatio != "adaptive" {
		t.Fatalf("edit mode = %+v ok=%v", edit, ok)
	}
	if edit.Preset.ProviderOptions["reference_task_type"] != "edit" || len(edit.Constraints) == 0 {
		t.Fatalf("edit preset/constraints = %+v / %v", edit.Preset, edit.Constraints)
	}
	if edit.Estimate["video_out_seconds"] != "video_in_seconds" {
		t.Fatalf("edit estimate = %v", edit.Estimate)
	}
	if !strings.Contains(strings.Join(edit.Constraints, "|"), "requires reference_video") {
		t.Fatalf("edit constraints missing requires reference_video: %v", edit.Constraints)
	}
	extend, ok := FindSelectableMode(md.Modes, "extend")
	if !ok || !strings.Contains(strings.Join(extend.Constraints, "|"), "requires reference_video") {
		t.Fatalf("extend mode = %+v ok=%v", extend, ok)
	}
	// The same modes list still drives request-derived pricing resolution.
	if got := ResolveMode(md.Modes, GenerationRequest{
		Capability:      CapabilityVideo,
		ProviderOptions: map[string]map[string]any{"dashscope-happywan-video": {"reference_task_type": "edit"}},
	}); got != "edit" {
		t.Fatalf("ResolveMode(edit) = %q", got)
	}
	if got := ResolveMode(md.Modes, GenerationRequest{Capability: CapabilityVideo}); got != "generate" {
		t.Fatalf("ResolveMode(default) = %q", got)
	}
}

func TestModeSelectableDefaultsAndOverrides(t *testing.T) {
	presetMode := ManifestMode{ID: "edit", Preset: &ManifestModePreset{AspectRatio: "adaptive"}}
	if !ModeSelectable(presetMode) {
		t.Fatal("mode with preset should be selectable")
	}
	derived := ManifestMode{ID: "t2a", When: map[string]any{"$eq": []any{1, 1}}, Estimate: map[string]string{"audio_out_seconds": "audio_in_seconds"}}
	if ModeSelectable(derived) {
		t.Fatal("derived mode without preset/selectable should not be selectable")
	}
	f := false
	overridden := ManifestMode{ID: "internal", Preset: &ManifestModePreset{AspectRatio: "adaptive"}, Selectable: &f}
	if ModeSelectable(overridden) {
		t.Fatal("explicit selectable=false should win")
	}
	if got := SelectableModeIDs([]ManifestMode{derived, presetMode, overridden}); !reflect.DeepEqual(got, []string{"edit"}) {
		t.Fatalf("SelectableModeIDs = %v", got)
	}
}

func TestInferReferenceInputsFromMediaParameters(t *testing.T) {
	params := []Parameter{
		{Name: "model", Type: "string"},
		{Name: "images", Type: "media[]"},
		{Name: "audios", Type: "media[]"},
	}
	if got := InferReferenceInputs(params); !reflect.DeepEqual(got, []string{"image", "audio"}) {
		t.Fatalf("inferred = %v", got)
	}
	if got := InferReferenceInputs([]Parameter{{Name: "model", Type: "string"}}); got != nil {
		t.Fatalf("no media params inferred = %v", got)
	}
}
