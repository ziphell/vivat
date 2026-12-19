package gen

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// ResolveMediaRefs resolves a list of references (path | URL | asset:<id>)
// into protocol media references for the given kind.
func ResolveMediaRefs(values []string, kind string) ([]protocol.MediaReference, error) {
	out := make([]protocol.MediaReference, 0, len(values))
	for i, raw := range values {
		ref, err := ResolveMediaRef(raw, kind)
		if err != nil {
			return nil, err
		}
		ref.Order = i
		out = append(out, ref)
	}
	return out, nil
}

// ResolveMediaRef resolves one reference:
//   - "asset:<id>" loads the asset from the local store and inlines it as a data URL
//   - http(s)://... passes through as a URL
//   - anything else is a local file path, inlined as a data URL
func ResolveMediaRef(raw, kind string) (protocol.MediaReference, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return protocol.MediaReference{}, fmt.Errorf("empty %s reference", kind)
	}
	if strings.HasPrefix(value, "asset:") {
		id := strings.TrimPrefix(value, "asset:")
		store := assets.NewStore(config.Home())
		data, err := store.Read(id)
		if err != nil {
			return protocol.MediaReference{}, err
		}
		asset, err := store.Get(id)
		if err != nil {
			return protocol.MediaReference{}, err
		}
		mimeType := asset.Mime
		if mimeType == "" {
			mimeType = http.DetectContentType(data)
		}
		name := id
		if ext := assets.ExtForMime(mimeType); ext != "" {
			name += ext
		}
		meta := map[string]any{}
		if asset.Sha256 != "" {
			meta[protocol.MediaContentSHA256Key] = asset.Sha256
		} else {
			sum := sha256.Sum256(data)
			meta[protocol.MediaContentSHA256Key] = hex.EncodeToString(sum[:])
		}
		return protocol.MediaReference{
			Kind:     kind,
			MIMEType: mimeType,
			Name:     name,
			DataURL:  EncodeDataURL(mimeType, data),
			Metadata: meta,
		}, nil
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return protocol.MediaReference{Kind: kind, URL: value}, nil
	}
	data, err := os.ReadFile(value)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(value)))
	if idx := strings.Index(mimeType, ";"); idx >= 0 {
		mimeType = mimeType[:idx]
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	sum := sha256.Sum256(data)
	return protocol.MediaReference{
		Kind:     kind,
		MIMEType: mimeType,
		Name:     filepath.Base(value),
		DataURL:  EncodeDataURL(mimeType, data),
		Metadata: map[string]any{protocol.MediaContentSHA256Key: hex.EncodeToString(sum[:])},
	}, nil
}

// EncodeDataURL returns a base64 data URL for the given bytes.
func EncodeDataURL(mimeType string, data []byte) string {
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}
