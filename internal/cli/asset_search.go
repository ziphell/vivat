package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
)

// formatCategoryCounts renders {"image":3,"video":2} as "image=3 video=2"
// in the library's category order (unknown categories appended sorted).
func formatCategoryCounts(counts map[string]int) string {
	if len(counts) == 0 {
		return "none"
	}
	seen := map[string]bool{}
	parts := make([]string, 0, len(counts))
	for _, mt := range assets.MediaTypes {
		if n, ok := counts[mt]; ok && n > 0 {
			parts = append(parts, fmt.Sprintf("%s=%d", mt, n))
			seen[mt] = true
		}
	}
	rest := make([]string, 0)
	for mt, n := range counts {
		if !seen[mt] && n > 0 {
			rest = append(rest, mt)
		}
	}
	sort.Strings(rest)
	for _, mt := range rest {
		parts = append(parts, fmt.Sprintf("%s=%d", mt, counts[mt]))
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, " ")
}
