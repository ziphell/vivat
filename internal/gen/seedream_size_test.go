package gen

import (
	"context"
	"testing"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

func TestSeedreamSizeResolutionMapping(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.Provider{
		"ark": {Protocol: "volcengine-ark-image", APIKey: "k", BaseURL: "https://ark.example.test", Models: []string{"doubao-seedream-5-5-261028"}},
	}}
	cases := []struct {
		aspect, resolution, want string
	}{
		{"3:4", "1k", "864x1152"},
		{"3:4", "1.5k", "1344x1792"},
		{"3:4", "2k", "1776x2368"},
		{"3:4", "", "1776x2368"}, // default 2K when resolution omitted
		{"16:9", "1k", "1424x800"},
		{"1024x1024", "1k", "1024x1024"}, // explicit pixels win
		{"", "1k", "1k"},
		{"auto", "1.5k", "1.5k"},
		{"", "", "2k"},
	}
	for _, tc := range cases {
		res, err := Run(context.Background(), cfg, Request{
			Capability:  protocol.CapabilityImage,
			ProviderID:  "ark",
			Model:       "doubao-seedream-5-5-261028",
			Prompt:      "a cat",
			AspectRatio: tc.aspect,
			Resolution:  tc.resolution,
			DryRun:      true,
			Timeout:     time.Second,
		})
		if err != nil {
			t.Fatalf("aspect=%q resolution=%q: %v", tc.aspect, tc.resolution, err)
		}
		body, ok := res.Plan.Body.(map[string]any)
		if !ok {
			t.Fatalf("plan body = %#v", res.Plan.Body)
		}
		if body["size"] != tc.want {
			t.Errorf("aspect=%q resolution=%q: size = %v, want %s", tc.aspect, tc.resolution, body["size"], tc.want)
		}
	}
}
