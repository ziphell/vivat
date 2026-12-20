package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestVoicesCLI(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"voices", "list", "--family", "tts-3.0", "--search", "tuanzi"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	text := out.String()
	if !strings.Contains(text, "tts-3.0") || !strings.Contains(text, "multi_female_tuanzi_v3_uranus_bigtts") || !strings.Contains(text, "团子 3.0") {
		t.Fatalf("voices text = %s", text)
	}
	if strings.Contains(text, "zh_female_vv_uranus_bigtts") {
		t.Fatalf("family filter leaked tts-2.0 voices: %s", text)
	}

	out.Reset()
	errb.Reset()
	if code := run([]string{"voices", "--family", "seed-audio-1.5", "--search", "Vivi", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, errb.String())
	}
	var payload struct {
		Format   string `json:"format"`
		Families []struct {
			ID     string `json:"id"`
			Count  int    `json:"count"`
			Voices []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"voices"`
		} `json:"families"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("bad json: %v\n%s", err, out.String())
	}
	if payload.Format != "vivat.cli-voices@1" || len(payload.Families) != 1 || payload.Families[0].ID != "tts-2.0" || len(payload.Families[0].Voices) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.Families[0].Voices[0].ID != "zh_female_vv_uranus_bigtts" {
		t.Fatalf("voice = %+v", payload.Families[0].Voices[0])
	}

	// families summary + unknown family usage error
	out.Reset()
	errb.Reset()
	if code := run([]string{"voices", "families", "--json"}, &out, &errb); code != ExitOK || !strings.Contains(out.String(), `"tts-3.0"`) {
		t.Fatalf("families: code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"voices", "list", "--family", "nope"}, &out, &errb); code != ExitUsage || !strings.Contains(errb.String(), "unknown voice family") {
		t.Fatalf("unknown family: code=%d err=%s", code, errb.String())
	}
}
