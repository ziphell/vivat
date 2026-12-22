package gen

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// Media reference role prefixes accepted for image references, e.g.
// "first_frame:./start.png" or "last_frame:asset:asset_ab12...".
const (
	MediaRoleFirstFrame     = "first_frame"
	MediaRoleLastFrame      = "last_frame"
	MediaRoleReferenceImage = "reference_image"
)

var mediaRolePrefixes = []string{
	MediaRoleFirstFrame + ":",
	MediaRoleLastFrame + ":",
	MediaRoleReferenceImage + ":",
}

// splitMediaRefRole splits an optional "<role>:" prefix off an image reference.
// Only the known role prefixes are recognized so Windows drive paths and
// schemeless paths pass through unchanged.
func splitMediaRefRole(raw string) (role, value string) {
	trimmed := strings.TrimSpace(raw)
	for _, prefix := range mediaRolePrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return strings.TrimSuffix(prefix, ":"), strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
		}
	}
	return "", trimmed
}

// ResolveMediaRefs resolves a list of references (path | URL | asset:<id>,
// with an optional first_frame: / last_frame: / reference_image: role prefix
// on image references) into protocol media references for the given kind.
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
//   - an optional "first_frame:" / "last_frame:" / "reference_image:" role
//     prefix on image references sets MediaReference.Role (protocols that use
//     first/last-frame image-to-video need it)
//   - "asset:<id>" — or the bare id shown in the dashboard / asset list
//     ("asset_ab12cd34ef56") — loads the asset from the local store and
//     inlines it as a data URL
//   - http(s)://... passes through as a URL
//   - anything else is a local file path, inlined as a data URL
func ResolveMediaRef(raw, kind string) (protocol.MediaReference, error) {
	role, value := splitMediaRefRole(raw)
	if role != "" && kind != "image" {
		return protocol.MediaReference{}, fmt.Errorf("role prefix %q is only supported for image references", role)
	}
	if value == "" {
		return protocol.MediaReference{}, fmt.Errorf("empty %s reference", kind)
	}
	ref, err := resolveMediaRefValue(value, kind)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	if role != "" {
		ref.Role = role
	}
	return ref, nil
}

func resolveMediaRefValue(value, kind string) (protocol.MediaReference, error) {
	if strings.HasPrefix(value, "asset:") || isBareAssetID(value) {
		id := strings.TrimPrefix(value, "asset:")
		return resolveAssetRef(id, kind)
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return protocol.MediaReference{Kind: kind, URL: value}, nil
	}
	data, err := os.ReadFile(value)
	if err != nil {
		return protocol.MediaReference{}, err
	}
	head := data[:min(len(data), 512)]
	mimeType := assets.GuessMime("", head, value)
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

// isBareAssetID reports whether value is an asset id as printed in the
// dashboard and `vivat asset list` ("asset_" followed by hex characters).
func isBareAssetID(value string) bool {
	if !strings.HasPrefix(value, "asset_") {
		return false
	}
	rest := value[len("asset_"):]
	if rest == "" {
		return false
	}
	for _, r := range rest {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func resolveAssetRef(id, kind string) (protocol.MediaReference, error) {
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
