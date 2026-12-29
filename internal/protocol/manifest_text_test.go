package protocol

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestManifestTextProjectionPreservesHistoryAndMedia(t *testing.T) {
	history := []Message{
		{Role: "system", Content: "system instruction"},
		{Role: "user", Content: []any{map[string]any{"type": "text", "text": "earlier"}, map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64,QUJD"}}}},
		{Role: "assistant", Content: "previous answer"},
	}
	before, _ := json.Marshal(history)
	request := GenerationRequest{Capability: CapabilityText, Prompt: "inspect", Messages: history, Images: []MediaReference{{URL: "https://example.test/product.jpg", MIMEType: "image/jpeg"}}}
	values := manifestRequestValues(request)
	messages, ok := values["textMessages"].([]any)
	if !ok || len(messages) != 4 {
		t.Fatalf("normalized messages = %#v", values["textMessages"])
	}
	previous := messages[1].(map[string]any)
	parts := previous["parts"].([]any)
	image := parts[1].(map[string]any)
	if image["type"] != "image" || image["data"] != "QUJD" || image["mimeType"] != "image/png" || image["isInline"] != true || image["valid"] != true {
		t.Fatalf("history image = %#v", image)
	}
	last := messages[3].(map[string]any)
	if last["text"] != "inspect" || last["role"] != "user" {
		t.Fatalf("current message = %#v", last)
	}
	input := values["textInput"].(map[string]any)
	if input["invalidCount"] != 0 || input["remoteImageCount"] != 1 {
		t.Fatalf("input summary = %#v", input)
	}
	after, _ := json.Marshal(history)
	if string(before) != string(after) {
		t.Fatal("projection mutated caller history")
	}
	legacy := values["messages"].([]any)
	if !reflect.DeepEqual(legacy[1].(map[string]any)["content"], history[1].Content) {
		t.Fatal("new projection changed legacy messages")
	}
}

func TestManifestHistoryTurnsReplayAsMessages(t *testing.T) {
	firstImage := MediaReference{DataURL: "data:image/png;base64,QUJD", Label: "Frame 1 at 0.0s"}
	first := GenerationRequest{Capability: CapabilityText, Instructions: "rules", Prompt: "Media context:\nfirst\n\nRequest:\nq1", Images: []MediaReference{firstImage}}
	replayed := GenerationRequest{
		Capability: CapabilityText, Instructions: "rules", Prompt: "Media context:\nsecond\n\nRequest:\nq2",
		History: []RequestTurn{
			{Role: "user", Prompt: first.Prompt, Images: first.Images},
			{Role: "assistant", Prompt: "a1"},
		},
		Images: []MediaReference{{DataURL: "data:image/png;base64,REVG"}},
	}
	firstMessages := manifestRequestValues(first)["messages"].([]any)
	messages := manifestRequestValues(replayed)["messages"].([]any)
	if len(messages) != 4 || len(firstMessages) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	if !reflect.DeepEqual(messages[:2], firstMessages) {
		t.Fatalf("replayed prefix differs from the first request:\nfirst=%#v\nreplay=%#v", firstMessages, messages[:2])
	}
	if messages[2].(map[string]any)["role"] != "assistant" || messages[2].(map[string]any)["content"] != "a1" {
		t.Fatalf("assistant history = %#v", messages[2])
	}
	if text := manifestRequestValues(replayed)["textMessages"].([]any); len(text) != 4 || text[1].(map[string]any)["role"] != "user" {
		t.Fatalf("textMessages history = %#v", text)
	}
	claude := replayed
	claude.InterfaceType = TextWireClaude
	claudeMessages := manifestRequestValues(claude)["messages"].([]any)
	historyContent := claudeMessages[1].(map[string]any)["content"].([]any)
	if len(historyContent) != 3 || historyContent[2].(map[string]any)["type"] != "image" {
		t.Fatalf("claude history content = %#v", historyContent)
	}
}

func TestManifestHistoryTurnVideoFPS(t *testing.T) {
	request := GenerationRequest{
		Capability: CapabilityText, Prompt: "q2", VideoFPS: 1,
		History: []RequestTurn{
			{Role: "user", Prompt: "q1", Videos: []MediaReference{{DataURL: "data:video/mp4;base64,QUJD"}}, VideoFPS: 2},
			{Role: "assistant", Prompt: "a1"},
		},
		Videos: []MediaReference{{DataURL: "data:video/mp4;base64,REVG"}},
	}
	messages := manifestRequestValues(request)["textMessages"].([]any)
	historyParts := messages[0].(map[string]any)["parts"].([]any)
	if len(historyParts) != 2 || historyParts[1].(map[string]any)["fps"] != float64(2) {
		t.Fatalf("history video fps = %#v, want 2", historyParts)
	}
	currentParts := messages[2].(map[string]any)["parts"].([]any)
	if len(currentParts) != 2 || currentParts[1].(map[string]any)["fps"] != float64(1) {
		t.Fatalf("current video fps = %#v, want 1", currentParts)
	}
}

func TestManifestTextProjectionInterleavesMediaLabels(t *testing.T) {
	request := GenerationRequest{
		Capability: CapabilityText, Prompt: "describe",
		Images: []MediaReference{
			{URL: "https://example.test/f1.jpg", Label: "Frame 1 at 0.0s"},
			{URL: "https://example.test/f2.jpg", Label: "Frame 2 at 0.5s"},
		},
	}
	values := manifestRequestValues(request)
	messages := values["messages"].([]any)
	content := messages[0].(map[string]any)["content"].([]any)
	if len(content) != 5 {
		t.Fatalf("messages content = %#v", content)
	}
	if content[1].(map[string]any)["type"] != "text" || content[1].(map[string]any)["text"] != "Frame 1 at 0.0s" ||
		content[2].(map[string]any)["type"] != "image_url" ||
		content[3].(map[string]any)["text"] != "Frame 2 at 0.5s" ||
		content[4].(map[string]any)["type"] != "image_url" {
		t.Fatalf("messages content label order = %#v", content)
	}
	textMessages := values["textMessages"].([]any)
	parts := textMessages[0].(map[string]any)["parts"].([]any)
	if len(parts) != 5 || parts[1].(map[string]any)["type"] != "text" || parts[1].(map[string]any)["text"] != "Frame 1 at 0.0s" ||
		parts[2].(map[string]any)["type"] != "image" || parts[3].(map[string]any)["text"] != "Frame 2 at 0.5s" ||
		parts[4].(map[string]any)["type"] != "image" {
		t.Fatalf("textMessages parts label order = %#v", parts)
	}
}

func TestManifestTextProjectionCurrentReferences(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		request                GenerationRequest
		wantParts, wantInvalid int
	}{
		{"inputs-only", GenerationRequest{Prompt: "inspect", Inputs: []MediaReference{{Kind: "image", DataURL: "data:image/png;base64,QUJD"}}}, 2, 0},
		{"media-only", GenerationRequest{Images: []MediaReference{{DataURL: "data:image/png;base64,QUJD"}}}, 1, 0},
		{"missing-image", GenerationRequest{Images: []MediaReference{{}}}, 1, 1},
		{"mixed-missing", GenerationRequest{Prompt: "inspect", Images: []MediaReference{{}, {DataURL: "data:image/png;base64,QUJD"}}}, 3, 1},
		{"no-duplicate-inputs", GenerationRequest{Images: []MediaReference{{DataURL: "data:image/png;base64,QUJD"}}, Inputs: []MediaReference{{Kind: "image", DataURL: "data:image/png;base64,QUJD"}}}, 1, 0},
		{"metadata", GenerationRequest{Images: []MediaReference{{URL: "https://example.test/p", MIMEType: "image/jpeg"}}}, 1, 0},
		{"wrong-metadata", GenerationRequest{Images: []MediaReference{{URL: "https://example.test/p", MIMEType: "audio/wav"}}}, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.request.Capability = CapabilityText
			tc.request.Messages = []Message{{Role: "assistant", Content: "history"}}
			values := manifestRequestValues(tc.request)
			messages := values["textMessages"].([]any)
			if len(messages) != 2 || messages[0].(map[string]any)["text"] != "history" {
				t.Fatalf("history changed: %#v", messages)
			}
			parts := messages[1].(map[string]any)["parts"].([]any)
			if len(parts) != tc.wantParts {
				t.Fatalf("parts = %#v", parts)
			}
			if values["textInput"].(map[string]any)["invalidCount"] != tc.wantInvalid {
				t.Fatalf("summary = %#v", values["textInput"])
			}
		})
	}
}

func TestManifestTextProjectionValidatesEveryPart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		part  any
		kind  string
		valid bool
	}{
		{"scalar", "hello", "text", true},
		{"claude-base64", map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "QUJD"}}, "image", true},
		{"responses-image", map[string]any{"type": "input_image", "image_url": "https://example.test/a.png"}, "image", true},
		{"bad-base64", map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64,!!"}}, "image", false},
		{"wrong-mime", map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:text/plain;base64,QUJD"}}, "image", false},
		{"internal-resource", map[string]any{"type": "image_url", "image_url": map[string]any{"url": "asset://private"}}, "image", false},
		{"array-text", map[string]any{"type": "text", "text": []any{"not scalar"}}, "text", false},
		{"remote-mismatch", map[string]any{"type": "image_url", "image_url": "https://example.test/p", "mimeType": "audio/wav"}, "image", false},
		{"credentials-in-url", map[string]any{"type": "image_url", "image_url": "https://user@example.test/p"}, "image", false},
		{"unknown", map[string]any{"type": "document", "source": map[string]any{"data": "opaque"}}, "document", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := manifestRequestValues(GenerationRequest{Capability: CapabilityText, Messages: []Message{{Role: "user", Content: []any{tc.part}}}})
			messages, ok := values["textMessages"].([]any)
			if !ok || len(messages) != 1 {
				t.Fatalf("normalized messages = %#v", values["textMessages"])
			}
			parts := messages[0].(map[string]any)["parts"].([]any)
			if len(parts) != 1 {
				t.Fatalf("parts = %#v", parts)
			}
			part := parts[0].(map[string]any)
			if part["type"] != tc.kind || part["valid"] != tc.valid {
				t.Fatalf("part = %#v", part)
			}
			input := values["textInput"].(map[string]any)
			want := 1
			if tc.valid {
				want = 0
			}
			if input["invalidCount"] != want {
				t.Fatalf("invalid count = %#v", input)
			}
		})
	}
}

func TestManifestTextMediaFormatAudioWaveAliases(t *testing.T) {
	for _, m := range []string{"audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave"} {
		if got := manifestTextMediaFormat(m); got != "wav" {
			t.Fatalf("manifestTextMediaFormat(%q) = %q, want wav", m, got)
		}
	}
	// A legacy asset still carrying audio/wave must project format=wav rather
	// than dropping it through omitEmpty.
	values := manifestRequestValues(GenerationRequest{
		Capability: CapabilityText,
		Messages: []Message{{Role: "user", Content: []any{
			map[string]any{"type": "audio_url", "audio_url": "data:audio/wave;base64,UklGRg=="},
		}}},
	})
	parts := values["textMessages"].([]any)[0].(map[string]any)["parts"].([]any)
	part := parts[0].(map[string]any)
	if part["valid"] != true || part["mimeType"] != "audio/wave" || part["format"] != "wav" {
		t.Fatalf("audio part = %#v, want valid with format=wav", part)
	}
}
