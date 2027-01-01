package onboard

import "testing"

func TestVivatProtocolForKling(t *testing.T) {
	cases := map[string]string{
		"kling:video-t2v":  "vivat-api-kling-3-0-t2v",
		"kling:video-i2v":  "vivat-api-kling-3-0-i2v",
		"kling:video-omni": "vivat-api-kling-3-0-omni",
	}
	for proto, want := range cases {
		if got := vivatProtocolForModel("video", []string{proto}, "kling/kling-3.0-t2v"); got != want {
			t.Errorf("protocol %s = %q, want %q", proto, got, want)
		}
	}
}

func TestVivatCatalogKlingProviderSupport(t *testing.T) {
	cat := &VivatCatalog{Currency: "CNY", Models: []VivatCatalogModel{
		{ID: "kling-3.0-t2v", APIModelID: "kling/kling-3.0-t2v", DisplayName: "Kling 3.0 T2V", Capability: "video", SupportedProtocols: []string{"kling:video-t2v"}},
		{ID: "kling-3.0-omni", APIModelID: "kling/kling-3.0-omni", DisplayName: "Kling 3.0 Omni", Capability: "video", SupportedProtocols: []string{"kling:video-omni"}},
	}}
	p := cat.Provider(Provider{ID: "vivat-api", BaseURL: "https://api.vivat-ai.com"})
	want := map[string]string{
		"kling/kling-3.0-t2v":  "vivat-api-kling-3-0-t2v",
		"kling/kling-3.0-omni": "vivat-api-kling-3-0-omni",
	}
	for _, m := range p.Models {
		if !m.Supported || m.Protocol != want[m.Key] {
			t.Fatalf("kling model %s = %+v, want protocol %s", m.Key, m, want[m.Key])
		}
	}
}
