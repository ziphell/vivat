package gen

import (
	"context"
	"fmt"
	"net/url"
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
//
// throughGateway marks providers whose requests go to the vivat-api gateway:
// with storage.backend=vivat the reference stays a stable handle
// (vivat_file://<file_id>) the gateway resolves per protocol. Direct
// providers (custom providers, third-party gateways) get a fetchable URL
// instead (same as the OSS backend returns).
// vivatGatewayAcceptsFileRef reports whether requests sent to providerBaseURL
// will reach the same vivat-maas gateway that owns the Files API storage: only
// then may the daemon hand out "vivat_file://<file_id>" handles. A provider
// that merely uses a vibat-api-* protocol manifest but points at some third
// party (or another host) must receive a fetchable URL instead.
func vivatGatewayAcceptsFileRef(providerBaseURL, storageBaseURL string) bool {
	storageBaseURL = strings.TrimSpace(storageBaseURL)
	if storageBaseURL == "" {
		return false
	}
	su, err := url.Parse(storageBaseURL)
	if err != nil || su.Host == "" {
		return false
	}
	pu, err := url.Parse(strings.TrimSpace(providerBaseURL))
	if err != nil || pu.Host == "" {
		return false
	}
	return strings.EqualFold(pu.Scheme, su.Scheme) && strings.EqualFold(pu.Host, su.Host)
}

func materializeRefs(ctx context.Context, up *materialize.Uploader, req *Request, throughGateway bool) error {
	if up == nil {
		return fmt.Errorf("no storage uploader for reference materialization")
	}
	// Architecture guard: official Files API storage is only for official
	// gateway providers (which receive vivat_file://<id> handles); third-party
	// providers must materialize to the user's own OSS URLs.
	if throughGateway && up.Mode() != "vivat" {
		return fmt.Errorf("official gateway provider requires the official Files API uploader (got %s)", up.Mode())
	}
	if !throughGateway && up.Mode() == "vivat" {
		return fmt.Errorf("official Files API storage cannot be used for third-party direct providers; configure storage.oss (the user's own OSS)")
	}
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
			var publicURL string
			var upErr error
			source := strings.TrimSpace(ref.Name)
			if source == "" {
				source = "reference"
			}
			if throughGateway {
				publicURL, _, upErr = up.PublicURLFrom(ctx, data, mimeType, source)
			} else {
				publicURL, _, upErr = up.PublicFetchURLFrom(ctx, data, mimeType, source)
			}
			if upErr != nil {
				return upErr
			}
			ref.URL = publicURL
			ref.DataURL = ""
			if ref.Metadata == nil {
				ref.Metadata = map[string]any{}
			}
			ref.Metadata["materialized"] = true
		}
	}
	// Defensive: a direct provider must never receive a vivat_file:// handle
	// (it cannot resolve the gateway handle). The gateway path is the only one
	// allowed to keep handles in the request.
	if throughGateway {
		for _, group := range []*[]protocol.MediaReference{&req.Images, &req.Videos, &req.Audios, &req.Subtitles} {
			for i := range *group {
				u := strings.TrimSpace((*group)[i].URL)
				if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "vivat_file://") {
					return fmt.Errorf("unexpected reference url %q", u)
				}
			}
		}
	} else {
		for _, group := range []*[]protocol.MediaReference{&req.Images, &req.Videos, &req.Audios, &req.Subtitles} {
			for i := range *group {
				if strings.HasPrefix(strings.TrimSpace((*group)[i].URL), "vivat_file://") {
					return fmt.Errorf("internal: vivat_file reference must not be sent to a direct provider")
				}
			}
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
