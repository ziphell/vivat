package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func happyWanCLIConfig(t *testing.T) {
	t.Helper()
	t.Setenv("VIVAT_HOME", t.TempDir())
	cfg := &config.Config{Providers: map[string]config.Provider{
		"hw": {Protocol: "dashscope-happywan-video", APIKey: "k", BaseURL: "https://ws-demo.cn-beijing.maas.aliyuncs.com", Models: []string{"happywan"}},
	}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

type genPlanPayload struct {
	Plan struct {
		Mode  string         `json:"mode"`
		Notes []string       `json:"notes"`
		Body  map[string]any `json:"body"`
	} `json:"plan"`
	Error string `json:"error"`
}

func TestGenModeEditDryRunAndErrors(t *testing.T) {
	happyWanCLIConfig(t)
	var out, errb bytes.Buffer
	code := run([]string{"gen", "video", "--provider", "hw", "--model", "happywan", "--mode", "edit", "--prompt", "change the sign", "--dry-run", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("mode edit dry-run: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	var p genPlanPayload
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatalf("decode plan: %v (%s)", err, out.String())
	}
	params, _ := p.Plan.Body["parameters"].(map[string]any)
	if p.Plan.Mode != "edit" || params["reference_task_type"] != "edit" || params["ratio"] != "adaptive" || params["duration"] != float64(-1) {
		t.Fatalf("edit plan = %+v body params = %#v", p.Plan, params)
	}
	if !strings.Contains(strings.Join(p.Plan.Notes, "\n"), "mode edit applied") {
		t.Fatalf("plan notes = %v", p.Plan.Notes)
	}

	// Explicit conflicting ratio is rejected locally by the task mode contract.
	out.Reset()
	errb.Reset()
	code = run([]string{"gen", "video", "--provider", "hw", "--model", "happywan", "--mode", "edit", "--aspect-ratio", "16:9", "--prompt", "x", "--dry-run", "--json"}, &out, &errb)
	if code != ExitUsage || !strings.Contains(out.String(), "--mode edit requires --aspect-ratio adaptive") {
		t.Fatalf("conflict: code=%d out=%s err=%s", code, out.String(), errb.String())
	}

	// Unknown mode fails fast with the available modes.
	out.Reset()
	errb.Reset()
	code = run([]string{"gen", "video", "--provider", "hw", "--model", "happywan", "--mode", "bogus", "--prompt", "x", "--dry-run", "--json"}, &out, &errb)
	if code != ExitUsage || !strings.Contains(out.String(), "--mode") || !strings.Contains(out.String(), "edit") {
		t.Fatalf("unknown mode: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
}

func TestGenRefKindPrefixesRouteMedia(t *testing.T) {
	happyWanCLIConfig(t)
	var out, errb bytes.Buffer
	code := run([]string{
		"gen", "video", "--provider", "hw", "--model", "happywan", "--mode", "reference",
		"--ref", "image=https://cdn.example/a.png",
		"--ref", "video=https://cdn.example/b.mp4",
		"--ref", "audio=https://cdn.example/c.mp3",
		"--prompt", "图1 视频1 音频1", "--dry-run", "--json",
	}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("kind refs dry-run: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	var p genPlanPayload
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatalf("decode plan: %v", err)
	}
	input, _ := p.Plan.Body["input"].(map[string]any)
	media, _ := input["media"].([]any)
	if len(media) != 3 {
		t.Fatalf("media = %#v", media)
	}
	want := []string{"reference_image", "reference_video", "reference_audio"}
	for i, w := range want {
		entry, _ := media[i].(map[string]any)
		if entry["type"] != w {
			t.Fatalf("media[%d] = %#v, want type %s", i, entry, w)
		}
	}
}

func TestCapabilitiesShowModelExposesModesAndReferenceLimits(t *testing.T) {
	happyWanCLIConfig(t)
	var out, errb bytes.Buffer
	code := run([]string{"capabilities", "show", "hw://happywan", "--json"}, &out, &errb)
	if code != ExitOK {
		t.Fatalf("capabilities show: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	var payload struct {
		Capability struct {
			Modes       []string `json:"modes"`
			ModeDetails []struct {
				ID          string         `json:"id"`
				Selectable  *bool          `json:"selectable"`
				Preset      map[string]any `json:"preset"`
				Constraints []string       `json:"constraints"`
			} `json:"modeDetails"`
			SelectableModes []string `json:"selectableModes"`
			DefaultMode     string   `json:"defaultMode"`
			ReferenceInputs []string `json:"referenceInputs"`
			ReferenceLimits *struct {
				PromptMaxChars          int            `json:"promptMaxChars"`
				MaxImages               int            `json:"maxImages"`
				MaxVideos               int            `json:"maxVideos"`
				MaxVideoDurationSeconds int            `json:"maxVideoDurationSeconds"`
				MaxAudios               int            `json:"maxAudios"`
				MaxAudioDurationSeconds int            `json:"maxAudioDurationSeconds"`
				RoleLimits              map[string]int `json:"roleLimits"`
			} `json:"referenceLimits"`
			SlotNaming map[string]string `json:"slotNaming"`
		} `json:"capability"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v (%s)", err, out.String())
	}
	c := payload.Capability
	if len(c.Modes) == 0 || len(c.ModeDetails) == 0 || len(c.SelectableModes) == 0 || c.ReferenceLimits == nil || c.DefaultMode != "generate" {
		t.Fatalf("capability payload = %+v", c)
	}
	if c.ReferenceLimits.PromptMaxChars != 25000 || c.ReferenceLimits.MaxImages != 50 || c.ReferenceLimits.MaxVideos != 10 || c.ReferenceLimits.MaxAudios != 10 || c.ReferenceLimits.MaxVideoDurationSeconds != 45 || c.ReferenceLimits.RoleLimits["first_frame"] != 1 {
		t.Fatalf("referenceLimits = %+v", c.ReferenceLimits)
	}
	if len(c.ReferenceInputs) != 3 || c.SlotNaming["image"] == "" {
		t.Fatalf("reference metadata = %+v / %+v", c.ReferenceInputs, c.SlotNaming)
	}
	foundEdit := false
	for _, md := range c.ModeDetails {
		if md.ID == "edit" && md.Selectable != nil && *md.Selectable && md.Preset != nil && len(md.Constraints) > 0 {
			foundEdit = true
		}
	}
	if !foundEdit {
		t.Fatalf("edit selectable mode details missing: %+v", c.ModeDetails)
	}
}
