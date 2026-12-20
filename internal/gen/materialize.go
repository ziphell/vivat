package gen

import (
	"context"
	"fmt"
	"strings"

	"github.com/vivat-ai/vivat/internal/materialize"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// countInlineRefs counts references that carry inline data instead of an
// http(s) URL — exactly the ones that need object storage for protocols
// requiring public media URLs.
func countInlineRefs(groups ...[]protocol.MediaReference) int {
	n := 0
	for _, group := range groups {
		for _, ref := range group {
			if strings.TrimSpace(ref.URL) == "" && strings.TrimSpace(ref.DataURL) != "" {
				n++
			}
		}
	}
	return n
}

// materializeRefs replaces inline data references with object-storage URLs
// (uploaded on demand, sha256-deduplicated). References that already carry a
// URL are left alone. It mutates req in place; the caller rebuilds the
// generation request from it afterwards.
func materializeRefs(ctx context.Context, up *materialize.Uploader, req *Request) error {
	for _, group := range []*[]protocol.MediaReference{&req.Images, &req.Videos, &req.Audios, &req.Subtitles} {
		for i := range *group {
			ref := &(*group)[i]
			if t, _ := ref.Metadata[protocol.MediaTransportKey].(string); t != "" && t != protocol.MediaTransportURL {
				// native upload or inline: object storage is not involved
				continue
			}
			if strings.TrimSpace(ref.URL) != "" || strings.TrimSpace(ref.DataURL) == "" {
				continue
			}
			data, err := decodeDataURLBytes(ref.DataURL)
			if err != nil {
				return fmt.Errorf("decode inline %s reference %q: %w", ref.Kind, ref.Name, err)
			}
			mimeType := strings.TrimSpace(ref.MIMEType)
			if mimeType == "" {
				mimeType = dataURLMime(ref.DataURL)
			}
			publicURL, _, err := up.PublicURL(ctx, data, mimeType)
			if err != nil {
				return err
			}
			ref.URL = publicURL
			ref.DataURL = ""
			if ref.Metadata == nil {
				ref.Metadata = map[string]any{}
			}
			ref.Metadata["materialized"] = true
		}
	}
	return nil
}

// dataURLMime returns the MIME type of a data URL header ("data:image/png;base64,…").
func dataURLMime(value string) string {
	if !strings.HasPrefix(value, "data:") {
		return ""
	}
	header, _, ok := strings.Cut(value, ",")
	if !ok {
		return ""
	}
	header = strings.TrimPrefix(header, "data:")
	if i := strings.Index(header, ";"); i >= 0 {
		header = header[:i]
	}
	return strings.TrimSpace(header)
}
