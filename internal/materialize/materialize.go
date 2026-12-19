// Package materialize makes local media fetchable by remote providers: it
// uploads bytes to the configured object storage on demand and returns a
// public (or signed) URL.
//
// Materialization is never eager. The generation pipeline only calls it for
// references of a request whose protocol declares requiresPublicMediaURLs,
// and only for references that are inline data (a local path or asset:<id>
// resolved to a data URL). References that are already http(s) URLs pass
// through untouched, and nothing is uploaded when the protocol accepts inline
// media. Uploads are content-addressed (object key derived from sha256) and
// remembered in a small local index, so the same bytes are uploaded once per
// storage profile.
package materialize

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/storage"
)

// ErrNotConfigured is returned when a request needs public URLs but
// storage.oss is not configured.
var ErrNotConfigured = errors.New("object storage is not configured: set storage.backend=oss and storage.oss.{provider,bucket,endpoint,accessKeyId,accessKeySecret} (optionally publicBaseUrl), or pass http(s) URLs as references")

// putObject is the upload seam (tests replace it; production uses the real OSS client).
var putObject = storage.PutOSSObjectContext

// Uploader materializes bytes into one object storage profile.
type Uploader struct {
	Setting storage.Settings

	profile   string // provider|bucket|endpoint — the cache namespace
	indexPath string
	ttl       time.Duration

	mu    sync.Mutex
	index map[string]string // "<profile>|<sha256>" -> object key
}

// New builds an Uploader from config. It fails with ErrNotConfigured when no
// object storage is configured, and with a descriptive error when it is
// incomplete.
func New(cfg *config.Config) (*Uploader, error) {
	if cfg == nil || cfg.Storage.OSS == nil {
		return nil, ErrNotConfigured
	}
	if backend := strings.ToLower(strings.TrimSpace(cfg.Storage.Backend)); backend != "" && backend != "oss" && backend != "s3" {
		return nil, fmt.Errorf("storage.backend=%q is not object storage (use \"oss\")", cfg.Storage.Backend)
	}
	oss := *cfg.Storage.OSS
	var missing []string
	if strings.TrimSpace(oss.Provider) == "" {
		missing = append(missing, "provider (aliyun | tencent | qiniu | volcengine | s3)")
	}
	if strings.TrimSpace(oss.Bucket) == "" {
		missing = append(missing, "bucket")
	}
	if strings.TrimSpace(oss.Endpoint) == "" {
		missing = append(missing, "endpoint")
	}
	if strings.TrimSpace(oss.AccessKeyID) == "" || strings.TrimSpace(oss.AccessKeySecret) == "" {
		missing = append(missing, "accessKeyId/accessKeySecret")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("object storage is incomplete: storage.oss.%s missing", strings.Join(missing, ", storage.oss."))
	}
	if strings.TrimSpace(oss.PathPrefix) == "" {
		oss.PathPrefix = "vivat"
	}
	setting := storage.NormalizeSettings(storage.Settings{
		Enabled:         true,
		Provider:        oss.Provider,
		Region:          oss.Region,
		Endpoint:        oss.Endpoint,
		Bucket:          oss.Bucket,
		AccessKeyID:     oss.AccessKeyID,
		AccessKeySecret: oss.AccessKeySecret,
		PublicBaseURL:   oss.PublicBaseURL,
		PathPrefix:      oss.PathPrefix,
		Delivery:        storage.DeliverySettings{CDNAuthMode: "public"},
	})
	u := &Uploader{
		Setting:   setting,
		profile:   setting.Provider + "|" + setting.Bucket + "|" + setting.Endpoint,
		indexPath: filepath.Join(config.Home(), "storage", "materialized.json"),
		ttl:       setting.Runtime.ProviderAccessURLTTL,
		index:     map[string]string{},
	}
	u.loadIndex()
	return u, nil
}

// PublicURL returns a URL a remote provider can fetch for data, uploading it
// on demand. uploaded reports whether this call performed the upload (false
// when the content was already materialized for this storage profile).
// Signed URLs are re-signed on every call, so their expiry never goes stale.
func (u *Uploader) PublicURL(ctx context.Context, data []byte, mimeType string) (url string, uploaded bool, err error) {
	if len(data) == 0 {
		return "", false, errors.New("materialize: empty media")
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	key, ok := u.lookup(sha)
	if !ok {
		key = ObjectKey(u.Setting.PathPrefix, sha, extForMime(mimeType))
		if _, perr := putObject(ctx, u.Setting, key, mimeType, int64(len(data)), bytes.NewReader(data)); perr != nil {
			return "", false, fmt.Errorf("upload media to object storage: %w", perr)
		}
		u.remember(sha, key)
		uploaded = true
	}
	out, err := u.ObjectURL(key)
	if err != nil {
		return "", uploaded, err
	}
	return out, uploaded, nil
}

// ObjectURL builds the fetchable URL for an object key: the public base URL
// when configured (public bucket / CDN), otherwise a signed origin URL.
func (u *Uploader) ObjectURL(key string) (string, error) {
	if base := strings.TrimRight(strings.TrimSpace(u.Setting.PublicBaseURL), "/"); base != "" {
		return base + "/" + storage.EscapeObjectKey(key), nil
	}
	return storage.SignedOSSObjectURL(u.Setting, key, time.Now().Add(u.ttl))
}

// ObjectKey is the deterministic, content-addressed object key:
// <prefix>/viv/<sha[0:2]>/<sha><ext>.
func ObjectKey(prefix, sha, ext string) string {
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	if len(sha) < 2 {
		return prefix + "/viv/" + sha + ext
	}
	return prefix + "/viv/" + sha[:2] + "/" + sha + ext
}

func (u *Uploader) cacheKey(sha string) string { return u.profile + "|" + sha }

func (u *Uploader) lookup(sha string) (string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	key, ok := u.index[u.cacheKey(sha)]
	return key, ok
}

func (u *Uploader) remember(sha, key string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.index[u.cacheKey(sha)] = key
	u.saveIndexLocked()
}

func (u *Uploader) loadIndex() {
	data, err := os.ReadFile(u.indexPath)
	if err != nil {
		return
	}
	var idx map[string]string
	if err := json.Unmarshal(data, &idx); err != nil || idx == nil {
		return
	}
	u.index = idx
}

func (u *Uploader) saveIndexLocked() {
	if u.indexPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.indexPath), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(u.index, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(u.indexPath, append(data, '\n'), 0o600)
}

func extForMime(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0])) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "audio/mp4":
		return ".m4a"
	case "audio/ogg":
		return ".ogg"
	default:
		return ""
	}
}
