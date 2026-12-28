// Package materialize makes local media fetchable by remote providers: it
// uploads bytes to the configured object storage on demand and returns a
// public (or signed) URL.
//
// The local asset library is the authority. Bucket objects are a disposable,
// content-addressed cache of outbound reference media:
//
//   - Materialization is never eager. The generation pipeline only calls it
//     for references of a request whose protocol declares
//     requiresPublicMediaURLs, and only for inline data (a local path or
//     asset:<id> resolved to a data URL); http(s) references pass through.
//   - Uploads are content-addressed: object key derived from sha256, uploaded
//     once per storage profile and remembered in a small local index.
//   - Objects expire after storage.oss.objectTtl (default 7d). An expired (or
//     legacy, timeless) index entry is re-uploaded on next use — PUT of the
//     same key is idempotent and renews the object — and `vivat storage gc`
//     deletes expired objects best-effort and drops their index entries. A
//     bucket lifecycle rule on <pathPrefix>/viv/ is recommended as a backstop.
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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/storage"
)

// DefaultObjectTTL is how long a materialized object stays valid when
// storage.oss.objectTtl is unset.
const DefaultObjectTTL = 7 * 24 * time.Hour

// ErrNotConfigured is returned when a request needs public URLs but
// storage.oss is not configured.
var ErrNotConfigured = errors.New("object storage is not configured: set storage.backend=oss and storage.oss.{provider,bucket,endpoint,accessKeyId,accessKeySecret} (optionally publicBaseUrl), or pass http(s) URLs as references")

// putObject is the upload seam (tests replace it; production uses the real OSS client).
var putObject = storage.PutOSSObjectContext

// deleteObject is the delete seam used by GC (tests replace it).
var deleteObject = func(setting storage.Settings, key string) error {
	switch setting.Provider {
	case "tencent":
		return storage.DeleteTencentCOSObject(setting, key)
	case "qiniu":
		return storage.DeleteQiniuObject(setting, key)
	case "s3", "volcengine":
		return storage.DeleteS3Object(setting, key)
	default:
		return storage.DeleteAliyunOSSObject(setting, key)
	}
}

// ParseObjectTTL parses storage.oss.objectTtl: "" → DefaultObjectTTL, "0" /
// "off" / "never" → 0 (never expire), otherwise a Go duration ("24h") or a
// day/week shorthand ("7d", "2w").
func ParseObjectTTL(value string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(value))
	if s == "" {
		return DefaultObjectTTL, nil
	}
	switch s {
	case "0", "off", "never", "none", "false":
		return 0, nil
	}
	if strings.HasSuffix(s, "d") || strings.HasSuffix(s, "w") {
		unit := time.Duration(24 * time.Hour)
		if strings.HasSuffix(s, "w") {
			unit = 7 * 24 * time.Hour
		}
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		if strings.HasSuffix(s, "w") {
			n, err = strconv.ParseFloat(strings.TrimSuffix(s, "w"), 64)
		}
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid objectTtl %q (use e.g. 12h, 7d, 0)", value)
		}
		return time.Duration(n * float64(unit)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid objectTtl %q (use e.g. 12h, 7d, 0)", value)
	}
	return d, nil
}

// IndexEntry is one materialized object remembered for this storage profile.
type IndexEntry struct {
	CacheKey   string    `json:"-"` // "<profile>|<sha256>"
	Key        string    `json:"key"`
	UploadedAt time.Time `json:"uploadedAt"`
}

// indexFile is the on-disk shape of materialized.json (version 2). Version 1
// was a bare map[string]string without timestamps; it still loads, and its
// entries count as expired.
type indexFile struct {
	Version int                   `json:"version"`
	Entries map[string]IndexEntry `json:"entries"`
}

// Uploader materializes bytes into one object storage profile.
type Uploader struct {
	Setting storage.Settings

	profile   string // provider|bucket|endpoint — the cache namespace
	indexPath string
	ttl       time.Duration // signed URL lifetime
	objectTTL time.Duration // object lifetime in the bucket (0 = never expires)

	mu    sync.Mutex
	index map[string]IndexEntry
}

// validateStorage validates cfg into normalized object-storage settings without
// reading the local upload index. It returns the same errors New reports.
func validateStorage(cfg *config.Config) (storage.Settings, time.Duration, error) {
	if cfg == nil || cfg.Storage.OSS == nil {
		return storage.Settings{}, 0, ErrNotConfigured
	}
	if backend := strings.ToLower(strings.TrimSpace(cfg.Storage.Backend)); backend != "" && backend != "oss" && backend != "s3" {
		return storage.Settings{}, 0, fmt.Errorf("storage.backend=%q is not object storage (use \"oss\")", cfg.Storage.Backend)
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
		return storage.Settings{}, 0, fmt.Errorf("object storage is incomplete: storage.oss.%s missing", strings.Join(missing, ", storage.oss."))
	}
	objectTTL, err := ParseObjectTTL(oss.ObjectTTL)
	if err != nil {
		return storage.Settings{}, 0, fmt.Errorf("storage.oss.objectTtl: %w", err)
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
	return setting, objectTTL, nil
}

// Status reports whether object-storage materialization (public URLs for local
// references) is usable from cfg, without loading the upload index. ready=false
// carries the same reason New would fail with; backend is the storage provider
// (e.g. "aliyun") when ready.
func Status(cfg *config.Config) (ready bool, reason, backend string) {
	setting, _, err := validateStorage(cfg)
	if err != nil {
		return false, err.Error(), ""
	}
	return true, "", setting.Provider
}

// New builds an Uploader from config. It fails with ErrNotConfigured when no
// object storage is configured, and with a descriptive error when it is
// incomplete.
func New(cfg *config.Config) (*Uploader, error) {
	if cfg == nil || cfg.Storage.OSS == nil {
		return nil, ErrNotConfigured
	}
	setting, objectTTL, err := validateStorage(cfg)
	if err != nil {
		return nil, err
	}
	u := &Uploader{
		Setting:   setting,
		profile:   setting.Provider + "|" + setting.Bucket + "|" + setting.Endpoint,
		indexPath: filepath.Join(config.Home(), "storage", "materialized.json"),
		ttl:       setting.Runtime.ProviderAccessURLTTL,
		objectTTL: objectTTL,
		index:     map[string]IndexEntry{},
	}
	u.loadIndex()
	return u, nil
}

// IndexPath is where the materialized-object index lives.
func (u *Uploader) IndexPath() string { return u.indexPath }

// ObjectTTL is the configured object lifetime (0 = never expires).
func (u *Uploader) ObjectTTL() time.Duration { return u.objectTTL }

// ExpiresAt is when an entry expires (zero time = never).
func (u *Uploader) ExpiresAt(e IndexEntry) time.Time {
	if u.objectTTL <= 0 || e.UploadedAt.IsZero() {
		return time.Time{}
	}
	return e.UploadedAt.Add(u.objectTTL)
}

func (u *Uploader) fresh(e IndexEntry, now time.Time) bool {
	if e.Key == "" || e.UploadedAt.IsZero() {
		return false
	}
	if u.objectTTL <= 0 {
		return true
	}
	return now.Sub(e.UploadedAt) < u.objectTTL
}

// PublicURL returns a URL a remote provider can fetch for data, uploading it
// on demand. uploaded reports whether this call performed an upload (false
// when the content was already materialized and fresh for this storage
// profile). An expired entry is re-uploaded under the same content-addressed
// key, which renews the object. Signed URLs are re-signed on every call, so
// their expiry never goes stale.
func (u *Uploader) PublicURL(ctx context.Context, data []byte, mimeType string) (url string, uploaded bool, err error) {
	if len(data) == 0 {
		return "", false, errors.New("materialize: empty media")
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	key := ""
	if entry, ok := u.lookup(sha); ok && u.fresh(entry, time.Now()) {
		key = entry.Key
	}
	if key == "" {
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

// PublicAssetURL materializes a stored asset's blob on demand and returns a
// fetchable URL (see PublicURL). It is not limited to media: text and SRT
// assets work the same way, so a transcript or subtitle file can be handed to
// a provider that only accepts URLs (e.g. video dubbing / translation APIs).
// The object key keeps the asset's extension (<sha>.srt, <sha>.txt, …).
func (u *Uploader) PublicAssetURL(ctx context.Context, store *assets.Store, id string) (url string, uploaded bool, err error) {
	id = strings.TrimPrefix(strings.TrimSpace(id), "asset:")
	if store == nil {
		return "", false, errors.New("materialize: asset store is required")
	}
	asset, err := store.Get(id)
	if err != nil {
		return "", false, err
	}
	data, err := store.Read(id)
	if err != nil {
		return "", false, err
	}
	mimeType := strings.TrimSpace(asset.Mime)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return u.PublicURL(ctx, data, mimeType)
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

func (u *Uploader) lookup(sha string) (IndexEntry, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	entry, ok := u.index[u.cacheKey(sha)]
	return entry, ok
}

func (u *Uploader) remember(sha, key string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.index[u.cacheKey(sha)] = IndexEntry{CacheKey: u.cacheKey(sha), Key: key, UploadedAt: time.Now().UTC()}
	u.saveIndexLocked()
}

// Entries lists this profile's remembered objects, oldest upload first.
func (u *Uploader) Entries() []IndexEntry {
	u.mu.Lock()
	defer u.mu.Unlock()
	prefix := u.profile + "|"
	out := make([]IndexEntry, 0, len(u.index))
	for ck, entry := range u.index {
		if !strings.HasPrefix(ck, prefix) {
			continue
		}
		entry.CacheKey = ck
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.Before(out[j].UploadedAt) })
	return out
}

// Expired lists this profile's objects whose objectTtl has passed (or whose
// timestamp is missing, e.g. legacy index entries). Never returns anything
// when objectTtl is 0.
func (u *Uploader) Expired(now time.Time) []IndexEntry {
	if u.objectTTL <= 0 {
		return nil
	}
	var out []IndexEntry
	for _, entry := range u.Entries() {
		if !u.fresh(entry, now) {
			out = append(out, entry)
		}
	}
	return out
}

// ObjectView is one materialized object as shown by the management API.
type ObjectView struct {
	Key        string     `json:"key"`
	UploadedAt time.Time  `json:"uploadedAt"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	Expired    bool       `json:"expired"`
	URL        string     `json:"url,omitempty"`
}

// Objects lists this profile's remembered objects with their expiry state and
// fetchable URL (signed when no public base URL is configured).
func (u *Uploader) Objects(now time.Time) []ObjectView {
	entries := u.Entries()
	views := make([]ObjectView, 0, len(entries))
	for _, e := range entries {
		v := ObjectView{Key: e.Key, UploadedAt: e.UploadedAt, Expired: !u.fresh(e, now)}
		if exp := u.ExpiresAt(e); !exp.IsZero() {
			v.ExpiresAt = &exp
		}
		if url, err := u.ObjectURL(e.Key); err == nil {
			v.URL = url
		}
		views = append(views, v)
	}
	return views
}

// Summary describes the configured object storage profile and its local
// materialized-object index without exposing credentials.
func (u *Uploader) Summary(now time.Time) map[string]any {
	entries := u.Entries()
	expired := 0
	for _, e := range entries {
		if !u.fresh(e, now) {
			expired++
		}
	}
	return map[string]any{
		"configured":       true,
		"provider":         u.Setting.Provider,
		"bucket":           u.Setting.Bucket,
		"region":           u.Setting.Region,
		"endpoint":         u.Setting.Endpoint,
		"pathPrefix":       u.Setting.PathPrefix,
		"publicBaseUrl":    u.Setting.PublicBaseURL,
		"objectTtl":        u.objectTTL.String(),
		"objectTtlSeconds": int64(u.objectTTL / time.Second),
		"entries":          len(entries),
		"expired":          expired,
		"indexPath":        u.indexPath,
	}
}

// Delete removes one remembered object from the bucket and its index entries
// for this profile. If the bucket delete fails the index entry is kept so the
// caller can retry; it never touches the local asset library.
func (u *Uploader) Delete(key string) (indexRemoved int, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, errors.New("materialize: object key is required")
	}
	u.mu.Lock()
	prefix := u.profile + "|"
	matched := 0
	for ck, entry := range u.index {
		if strings.HasPrefix(ck, prefix) && entry.Key == key {
			matched++
		}
	}
	u.mu.Unlock()
	if matched == 0 {
		return 0, fmt.Errorf("object key %q is not tracked in the materialized index", key)
	}
	if derr := deleteObject(u.Setting, key); derr != nil {
		return 0, fmt.Errorf("delete object %s: %w", key, derr)
	}
	u.mu.Lock()
	for ck, entry := range u.index {
		if strings.HasPrefix(ck, prefix) && entry.Key == key {
			delete(u.index, ck)
			indexRemoved++
		}
	}
	if indexRemoved > 0 {
		u.saveIndexLocked()
	}
	u.mu.Unlock()
	return indexRemoved, nil
}

// GCResult reports what a GC pass found and did.
type GCResult struct {
	ObjectTTL time.Duration `json:"objectTtl"`
	Entries   int           `json:"entries"`
	Expired   int           `json:"expired"`
	Deleted   int           `json:"deleted"`
	Removed   int           `json:"removed"`
	Failed    []string      `json:"failed,omitempty"`
	Keys      []string      `json:"keys,omitempty"`
	DryRun    bool          `json:"dryRun,omitempty"`
}

// GC deletes expired objects from the bucket (best effort) and drops their
// index entries. The local asset library is never touched — bucket objects
// are only a disposable cache. A delete that fails is reported in Failed, and
// the index entry is still dropped: the next use re-uploads, and a bucket
// lifecycle rule on <pathPrefix>/viv/ is the backstop for the orphan.
func (u *Uploader) GC(now time.Time, dryRun bool) GCResult {
	u.mu.Lock()
	defer u.mu.Unlock()
	res := GCResult{ObjectTTL: u.objectTTL, DryRun: dryRun}
	prefix := u.profile + "|"
	for ck := range u.index {
		if !strings.HasPrefix(ck, prefix) {
			continue
		}
		res.Entries++
	}
	for ck, entry := range u.index {
		if !strings.HasPrefix(ck, prefix) || u.fresh(entry, now) {
			continue
		}
		res.Expired++
		res.Keys = append(res.Keys, entry.Key)
		if dryRun {
			continue
		}
		if err := deleteObject(u.Setting, entry.Key); err != nil {
			res.Failed = append(res.Failed, entry.Key+": "+err.Error())
		} else {
			res.Deleted++
		}
		delete(u.index, ck)
		res.Removed++
	}
	sort.Strings(res.Keys)
	if !dryRun && res.Removed > 0 {
		u.saveIndexLocked()
	}
	return res
}

func (u *Uploader) loadIndex() {
	data, err := os.ReadFile(u.indexPath)
	if err != nil {
		return
	}
	var v2 indexFile
	if err := json.Unmarshal(data, &v2); err == nil && v2.Entries != nil {
		u.index = v2.Entries
		return
	}
	// Legacy v1: bare map of cache key -> object key (no timestamp → expired).
	var v1 map[string]string
	if err := json.Unmarshal(data, &v1); err != nil {
		return
	}
	for ck, key := range v1 {
		u.index[ck] = IndexEntry{CacheKey: ck, Key: key}
	}
}

func (u *Uploader) saveIndexLocked() {
	if u.indexPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.indexPath), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(indexFile{Version: 2, Entries: u.index}, "", "  ")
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
	case "audio/mpeg", "audio/mp3", "audio/x-mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave":
		return ".wav"
	case "audio/mp4":
		return ".m4a"
	case "audio/ogg":
		return ".ogg"
	case assets.MimeSRT, "text/srt":
		return ".srt"
	case "text/plain":
		return ".txt"
	case "application/json":
		return ".json"
	case "text/markdown":
		return ".md"
	case "text/html":
		return ".html"
	default:
		return ""
	}
}
