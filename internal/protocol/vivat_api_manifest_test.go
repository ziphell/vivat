package protocol

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVivatAPIMinimaxPromptExpansionMapping(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "manifests", "vivat-api", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := LoadInstalledProviders(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var adapter Adapter
	for _, a := range adapters {
		if a.Metadata().ID == "vivat-api-minimax-video" {
			adapter = a
			break
		}
	}
	if adapter == nil {
		t.Fatal("vivat-api-minimax-video not found")
	}
	// The protocol parameter documents the actual providerOptions namespace.
	foundParam := false
	for _, p := range adapter.Metadata().Parameters {
		if p.Name == "promptExpansionMode" {
			foundParam = true
			if p.Mapping != "providerOptions.vivat-api-minimax-video.prompt_expansion_mode" {
				t.Fatalf("promptExpansionMode mapping = %q", p.Mapping)
			}
		}
	}
	if !foundParam {
		t.Fatal("promptExpansionMode parameter missing")
	}

	// providerOptions path (namespaced model id).
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		ProviderOptions: map[string]map[string]any{"vivat-api-minimax-video": {"prompt_expansion_mode": "disabled"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	body := manifestTestBody(t, create)
	extra, _ := body["extra"].(map[string]any)
	if extra["prompt_expansion_mode"] != "disabled" {
		t.Fatalf("body.extra = %#v", body["extra"])
	}

	// --extra prompt_expansion_mode fallback also works.
	createExtra, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "quality"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	extraBody := manifestTestBody(t, createExtra)
	if e, _ := extraBody["extra"].(map[string]any); e["prompt_expansion_mode"] != "quality" {
		t.Fatalf("extra fallback body.extra = %#v", extraBody["extra"])
	}

	// Without the option no extra is sent.
	plain, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, has := manifestTestBody(t, plain)["extra"]; has {
		t.Fatalf("plain body should omit extra: %#v", manifestTestBody(t, plain))
	}

	// Invalid value and non-Max models are rejected.
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3-Max", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "off"},
	}}); err == nil || !strings.Contains(err.Error(), "prompt_expansion_mode") {
		t.Fatalf("invalid prompt_expansion_mode accepted: %v", err)
	}
	if _, err := adapter.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model: "minimax/MiniMax-H3", Prompt: "a cat", Duration: 5,
		Extra: map[string]any{"prompt_expansion_mode": "disabled"},
	}}); err == nil {
		t.Fatal("prompt_expansion_mode accepted on non-Max model")
	}
}
