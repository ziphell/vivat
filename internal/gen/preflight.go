package gen

import (
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/protocol"
)

// inlineBudgetBytes caps the inline (data URL) media payload carried in a
// single request. Providers enforce their own, generally smaller, request
// limits and only answer an oversized body with 413/400 after it has been
// uploaded; fail locally before sending instead.
//
// Only references whose resolved transport is inline are counted — native
// uploads (Files API) and object-storage URLs carry no bytes in the request.
var inlineBudgetBytes int64 = 16 << 20

// inlinePayloadUsage sums the inline data-URL payload per media kind. A
// reference counts only when it will really travel inline: the kind's
// transport decision is inline, it has no remote URL, and it carries a data
// URL.
func inlinePayloadUsage(req Request, transports map[string]string) (int64, map[string]int64) {
	byKind := map[string]int64{}
	var total int64
	groups := []struct {
		kind string
		refs []protocol.MediaReference
	}{{"image", req.Images}, {"video", req.Videos}, {"audio", req.Audios}, {"subtitle", req.Subtitles}}
	for _, group := range groups {
		if transports[group.kind] != protocol.MediaTransportInline {
			continue
		}
		for _, ref := range group.refs {
			if strings.TrimSpace(ref.URL) != "" {
				continue
			}
			size := int64(len(strings.TrimSpace(ref.DataURL)))
			if size == 0 {
				continue
			}
			byKind[group.kind] += size
			total += size
		}
	}
	return total, byKind
}

// inlineBudgetProblem describes an oversized inline payload, or returns "" when
// the request fits the budget. It is an error for a real send and a note for
// --dry-run.
func inlineBudgetProblem(req Request, md protocol.Metadata, transports map[string]string) string {
	total, byKind := inlinePayloadUsage(req, transports)
	if total <= inlineBudgetBytes {
		return ""
	}
	return fmt.Sprintf("inline media payload %s (%s) exceeds the %s inline budget for protocol %s — the provider would reject the request as too large; move the reference off the inline path (use a protocol with native upload for that kind, or `vivat config set providers.%s.transport.<kind> url` / `upload`), or send a smaller reference",
		formatMediaSize(total), formatInlineBreakdown(byKind), formatMediaSize(inlineBudgetBytes), md.ID, req.ProviderID)
}

func formatMediaSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/1024)
}

func formatInlineBreakdown(byKind map[string]int64) string {
	parts := make([]string, 0, len(byKind))
	for _, kind := range protocol.MediaKinds {
		if byKind[kind] > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", kind, formatMediaSize(byKind[kind])))
		}
	}
	return strings.Join(parts, ", ")
}
