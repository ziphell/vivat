package cli

import (
	"strings"

	"github.com/vivat-ai/vivat/internal/pathx"
)

// normalizeCLIArgs rewrites path spellings the hosting shell did not convert
// (Git Bash/MSYS /c/..., WSL /mnt/c/..., ~/...) so the same path works from
// cmd, PowerShell and bash. Flags, inline JSON and everything after "--" are
// left alone; the value of --flag=value and @file references are normalized.
func normalizeCLIArgs(args []string) []string {
	out := make([]string, len(args))
	afterSentinel := false
	for i, a := range args {
		if a == "--" {
			afterSentinel = true
			out[i] = a
			continue
		}
		if afterSentinel {
			out[i] = a
			continue
		}
		switch {
		case strings.HasPrefix(a, "@") && len(a) > 1:
			if n := pathx.Normalize(a[1:]); n != a[1:] {
				a = "@" + n
			}
		case strings.HasPrefix(a, "-"):
			if k, v, ok := strings.Cut(a, "="); ok {
				if n := pathx.Normalize(v); n != v {
					a = k + "=" + n
				}
			}
		default:
			a = pathx.Normalize(a)
		}
		out[i] = a
	}
	return out
}
