package cli

import (
	"bytes"
	"testing"

	"github.com/vivat-ai/vivat/internal/config"
)

func seedCLIProvider(t *testing.T, protocolID, baseURL string) {
	t.Helper()
	cfg := &config.Config{
		Providers: map[string]config.Provider{
			"fake": {Protocol: protocolID, APIKey: "k", BaseURL: baseURL, Models: []string{"m1"}},
		},
		Models: config.Models{Defaults: map[string]string{"text": "fake/m1"}},
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

func runCLIBuf(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}
