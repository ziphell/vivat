package mcp

import (
	"os"
	"testing"
)

// TestMain runs generation in-process for tests (there is no real CLI binary
// to spawn as the background helper in unit tests).
func TestMain(m *testing.M) {
	if os.Getenv("VIVAT_GEN_INLINE") == "" {
		_ = os.Setenv("VIVAT_GEN_INLINE", "1")
	}
	os.Exit(m.Run())
}
