package cli

import (
	"os"
	"testing"
)

// TestMain keeps the existing CLI tests deterministic (in-process generation)
// and doubles as the helper process when a taskized-background test re-execs
// the test binary as `gen <capability> --request-file ...`.
func TestMain(m *testing.M) {
	if os.Getenv("VIVAT_TEST_HELPER") == "1" && len(os.Args) > 1 && (os.Args[1] == "gen" || os.Args[1] == "timeline") {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	if os.Getenv("VIVAT_GEN_INLINE") == "" {
		_ = os.Setenv("VIVAT_GEN_INLINE", "1")
	}
	os.Exit(m.Run())
}
