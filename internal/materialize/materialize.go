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
//   - Objects do not expire by default (storage.oss.objectTtl unset / "0"):
//     deleting materialized copies is an explicit operation (`vivat storage rm`
//     or `vivat storage gc` once an objectTtl is configured). When
//     storage.oss.objectTtl is set (e.g. "7d"), an expired index entry is
//     re-uploaded on next use — PUT of the same key is idempotent and renews
//     the object — and `vivat storage gc` deletes expired objects best-effort
//     and drops their index entries. A bucket lifecycle rule on
//     <pathPrefix>/viv/ is optional as a backstop.
package materialize

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
// storage.oss.objectTtl is unset. Zero means never expires: deleting
// materialized copies is a delete operation and stays explicit (vivat storage
// rm / gc with an opted-in TTL).
const DefaultObjectTTL time.Duration = 0

// credentialTag returns a short stable fingerprint of storage credentials /
// URL-affecting configuration. It is part of the profile key so switching
// account/bucket/credentials never reuses cache entries from another profile.
func credentialTag(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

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

// ParseObjectTTL parses storage.oss.objectTtl: "" / "0" / "off" / "never" →
// 0 (never expire, the default), otherwise a Go duration ("24h") or a
// day/week shorthand ("7d", "2w") to opt into automatic expiry.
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
	CacheKey string `json:"-"` // "<profile>|<sha256>"
	Key      string `json:"key"`
	// FileID is the vivat Files API id (storage.backend=vivat); Key mirrors it.
	FileID string `json:"fileId,omitempty"`
	// ServerExpiresAt is the server-side file expiry (vivat backend); the
	// entry is refreshed (re-uploaded) once it is close or past.
	ServerExpiresAt *time.Time `json:"expiresAt,omitempty"`
	UploadedAt      time.Time  `json:"uploadedAt"`
	// Management metadata (local object-storage usage view):
	SHA        string     `json:"sha256,omitempty"`
	Backend    string     `json:"backend,omitempty"` // oss | vivat
	Size       int64      `json:"size,omitempty"`
	Source     string     `json:"source,omitempty"` // local path, asset:<id>, ref name
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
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

	// vivat backend fields (storage.backend=vivat): Files API client state.
	mode       string // "oss" (default) | "vivat"
	vivatBase  string
	vivatKey   string
	httpClient *http.Client

	mu       sync.Mutex
	index    map[string]IndexEntry
	verified map[string]time.Time // key -> last successful existence check
}

// verifyCacheTTL bounds how often a reused index entry is checked against the
// bucket with a tiny ranged GET (object gone → re-upload instead of handing the
// provider a dead URL).
const verifyCacheTTL = 60 * time.Second

// verifyObject is the existence-check seam (tests replace it).
var verifyObject = defaultVerifyObject

func defaultVerifyObject(ctx context.Context, u *Uploader, key string) (bool, error) {
	loc, err := u.ObjectURL(key)
	if err != nil {
		return true, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	if err != nil {
		return true, nil
	}
	// A ranged GET of one byte: cheaper than the full object and valid for the
	// signed/public URL on every provider.
	req.Header.Set("Range", "bytes=0-0")
	client := u.httpClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// Transient network errors must not trigger re-upload storms; assume
		// the object is still there.
		return true, nil
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return false, nil
	}
	return true, nil
}

// verifyReusable reports whether an index entry's object still exists. A
// positive result is cached for verifyCacheTTL so repeated references in one
// process do not each pay a request.
func (u *Uploader) verifyReusable(ctx context.Context, key string) bool {
	if key == "" {
		return false
	}
	u.mu.Lock()
	if t, ok := u.verified[key]; ok && time.Since(t) < verifyCacheTTL {
		u.mu.Unlock()
		return true
	}
	u.mu.Unlock()
	exists, err := verifyObject(ctx, u, key)
	if err != nil {
		return true
	}
	if !exists {
		return false
	}
	u.mu.Lock()
	if u.verified == nil {
		u.verified = map[string]time.Time{}
	}
	u.verified[key] = time.Now()
	u.mu.Unlock()
	return true
}

func (u *Uploader) markVerified(key string) {
	if key == "" {
		return
	}
	u.mu.Lock()
	if u.verified == nil {
		u.verified = map[string]time.Time{}
	}
	u.verified[key] = time.Now()
	u.mu.Unlock()
}

// Mode reports the backend mode: "oss" (self-hosted bucket) or "vivat".
func (u *Uploader) Mode() string {
	if u == nil || u.mode == "" {
		return "oss"
	}
	return u.mode
}

// BackendURL is the vivat API base URL when Mode()=="vivat".
func (u *Uploader) BackendURL() string { return u.vivatBase }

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
	if cfg != nil && strings.EqualFold(strings.TrimSpace(cfg.Storage.Backend), "vivat") {
		if _, _, err := vivatSettings(cfg); err != nil {
			return false, err.Error(), ""
		}
		return true, "", "vivat"
	}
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
	if cfg == nil {
		return nil, ErrNotConfigured
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Storage.Backend), "vivat") {
		return newVivatUploader(cfg)
	}
	if b := strings.ToLower(strings.TrimSpace(cfg.Storage.Backend)); b != "" && b != "oss" && b != "s3" {
		return nil, fmt.Errorf("storage.backend=%q is not object storage (use \"oss\")", cfg.Storage.Backend)
	}
	return NewOSS(cfg)
}

// IsOfficialGatewayProvider reports whether a protocol/provider is the
// official vivat-api gateway (which accepts vivat_file://<file_id> handles).
func IsOfficialGatewayProvider(protocolID string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(protocolID)), "vivat-api")
}

// NewForProvider picks the reference materialization route per provider:
//   - official vivat-api gateway providers: upload to the gateway Files API
//     using the provider's own base URL/API key and hand out vivat_file://<id>
//     handles (never a public URL; throughGateway=true);
//   - third-party providers: materialize to the USER'S configured OSS only
//     (storage.oss); official storage is never used for them, and
//     throughGateway=false (they receive the user's OSS URL).
func NewForProvider(cfg *config.Config, protocolID, providerBaseURL, providerAPIKey string) (up *Uploader, throughGateway bool, err error) {
	if IsOfficialGatewayProvider(protocolID) {
		u, verr := NewVivatFor(providerBaseURL, providerAPIKey)
		return u, verr == nil, verr
	}
	if cfg == nil || cfg.Storage.OSS == nil {
		return nil, false, errors.New("third-party providers require your own object storage: set storage.oss.{provider,bucket,endpoint,accessKeyId,accessKeySecret} (official vivat-api providers use file ids and need no OSS)")
	}
	u, oerr := NewOSS(cfg)
	return u, false, oerr
}

// NewOSS builds the OSS-backed uploader regardless of storage.backend (for
// managing an already-configured bucket from `vivat storage … --backend oss`
// and for third-party providers, which must use the user's own OSS).
func NewOSS(cfg *config.Config) (*Uploader, error) {
	if cfg == nil || cfg.Storage.OSS == nil {
		return nil, ErrNotConfigured
	}
	// validateStorage rejects storage.backend values other than oss/s3; for an
	// explicit OSS uploader the backend switch is irrelevant.
	c2 := *cfg
	c2.Storage = cfg.Storage
	c2.Storage.Backend = "oss"
	setting, objectTTL, err := validateStorage(&c2)
	if err != nil {
		return nil, err
	}
	profile := setting.Provider + "|" + setting.Bucket + "|" + setting.Endpoint + "|" +
		credentialTag(cfg.Storage.OSS.AccessKeyID, cfg.Storage.OSS.PathPrefix, cfg.Storage.OSS.PublicBaseURL)
	u := &Uploader{
		Setting:   setting,
		mode:      "oss",
		profile:   profile,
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

// Profile is the storage profile key (backend + bucket/endpoint + credential /
// path fingerprint) that namespaces this uploader's cache entries.
func (u *Uploader) Profile() string { return u.profile }

// ExpiresAt is when an entry expires (zero time = never).
func (u *Uploader) ExpiresAt(e IndexEntry) time.Time {
	if u.mode == "vivat" {
		if e.ServerExpiresAt != nil {
			return *e.ServerExpiresAt
		}
		return time.Time{}
	}
	if u.objectTTL <= 0 || e.UploadedAt.IsZero() {
		return time.Time{}
	}
	return e.UploadedAt.Add(u.objectTTL)
}

func (u *Uploader) fresh(e IndexEntry, now time.Time) bool {
	if e.Key == "" {
		return false
	}
	if u.mode == "vivat" {
		if e.FileID == "" && !strings.HasPrefix(e.Key, "file_") {
			return false
		}
		if e.ServerExpiresAt != nil {
			// Refresh slightly before the server-side expiry so in-flight
			// requests never reference an about-to-expire file.
			return now.Add(5 * time.Minute).Before(*e.ServerExpiresAt)
		}
		if e.UploadedAt.IsZero() {
			return false
		}
		return u.objectTTL <= 0 || now.Sub(e.UploadedAt) < u.objectTTL
	}
	if e.UploadedAt.IsZero() {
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
	return u.PublicURLFrom(ctx, data, mimeType, "")
}

// PublicURLFrom is PublicURL with a provenance label recorded on the index
// entry (local path, asset:<id>, reference name) for `vivat storage ls/where`.
func (u *Uploader) PublicURLFrom(ctx context.Context, data []byte, mimeType, source string) (url string, uploaded bool, err error) {
	if len(data) == 0 {
		return "", false, errors.New("materialize: empty media")
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	if u.mode == "vivat" {
		// Gateway consumers accept the stable handle; the gateway resolves it
		// to a fetchable URL (or inline data) per upstream protocol.
		id, up, uerr := u.vivatEnsure(ctx, data, mimeType, false, source)
		if uerr != nil {
			return "", up, uerr
		}
		return "vivat_file://" + id, up, nil
	}
	sha := shaHex(data)
	key := ""
	if entry, ok := u.lookup(sha); ok && u.fresh(entry, time.Now()) && u.verifyReusable(ctx, entry.Key) {
		key = entry.Key
		u.touch(sha)
	}
	if key == "" {
		key = ObjectKey(u.Setting.PathPrefix, sha, extForMime(mimeType))
		if _, perr := putObject(ctx, u.Setting, key, mimeType, int64(len(data)), bytes.NewReader(data)); perr != nil {
			return "", false, fmt.Errorf("upload media to object storage: %w", perr)
		}
		u.remember(sha, key, int64(len(data)), source)
		u.markVerified(key)
		uploaded = true
	}
	out, err := u.ObjectURL(key)
	if err != nil {
		return "", uploaded, err
	}
	return out, uploaded, nil
}

// PublicFetchURL returns a URL a remote provider can fetch directly. With the
// OSS backend it is the same as PublicURL. With storage.backend=vivat it asks
// the gateway for a short-lived fetchable URL (GET /v1/files/{id}/url) — used
// for providers called directly (custom providers, `vivat asset url`) and for
// non-media documents (srt/txt). If the server reports the file expired, the
// bytes are re-uploaded once (the server refreshes the same file id).
func (u *Uploader) PublicFetchURL(ctx context.Context, data []byte, mimeType string) (string, bool, error) {
	return u.PublicFetchURLFrom(ctx, data, mimeType, "")
}

// PublicFetchURLFrom is PublicFetchURL with a provenance label for the index.
func (u *Uploader) PublicFetchURLFrom(ctx context.Context, data []byte, mimeType, source string) (string, bool, error) {
	if u.mode != "vivat" {
		return u.PublicURLFrom(ctx, data, mimeType, source)
	}
	if len(data) == 0 {
		return "", false, errors.New("materialize: empty media")
	}
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	sha := shaHex(data)
	uploadedAny := false
	for attempt := 0; attempt < 2; attempt++ {
		id, up, err := u.vivatEnsure(ctx, data, mimeType, attempt > 0, source)
		if err != nil {
			return "", uploadedAny, err
		}
		if up {
			uploadedAny = true
		}
		fetchURL, ferr := u.vivatFetchURL(ctx, id)
		if errors.Is(ferr, errVivatFileExpired) && attempt == 0 {
			u.forget(sha)
			continue
		}
		if ferr != nil {
			return "", uploadedAny, ferr
		}
		return fetchURL, uploadedAny, nil
	}
	return "", uploadedAny, errVivatFileExpired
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
	// PublicAssetURL is the fetchable-URL path (`vivat asset url`), so use
	// PublicFetchURL for both backends; record the asset as provenance.
	return u.PublicFetchURLFrom(ctx, data, mimeType, "asset:"+id)
}

// ObjectURL builds the fetchable URL for an object key: the public base URL
// when configured (public bucket / CDN), otherwise a signed origin URL.
func (u *Uploader) ObjectURL(key string) (string, error) {
	if u.mode == "vivat" {
		return "vivat_file://" + key, nil
	}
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

func (u *Uploader) remember(sha, key string, size int64, source string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().UTC()
	entry := IndexEntry{
		CacheKey: u.cacheKey(sha), Key: key, UploadedAt: now, SHA: sha,
		Backend: "oss", Size: size, Source: strings.TrimSpace(source),
	}
	if u.objectTTL > 0 {
		exp := now.Add(u.objectTTL)
		entry.ServerExpiresAt = &exp
	}
	u.index[entry.CacheKey] = entry
	u.saveIndexLocked()
}

// touch records the last time an entry was reused (management visibility).
func (u *Uploader) touch(sha string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ck := u.cacheKey(sha)
	entry, ok := u.index[ck]
	if !ok {
		return
	}
	now := time.Now().UTC()
	entry.LastUsedAt = &now
	u.index[ck] = entry
	u.saveIndexLocked()
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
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
	out := map[string]any{
		"configured":       true,
		"mode":             u.Mode(),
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
	if u.mode == "vivat" {
		out["baseUrl"] = u.vivatBase
	}
	return out
}

// Delete removes one remembered object from the bucket and its index entries
// for this profile. If the bucket delete fails the index entry is kept so the
// caller can retry; it never touches the local asset library.
func (u *Uploader) Delete(key string) (indexRemoved int, err error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, errors.New("materialize: object key is required")
	}
	if u.mode == "vivat" {
		fileID := strings.TrimPrefix(key, "vivat_file://")
		u.mu.Lock()
		prefix := u.profile + "|"
		matched := 0
		for ck, entry := range u.index {
			if strings.HasPrefix(ck, prefix) && (entry.Key == key || entry.FileID == fileID || entry.Key == fileID) {
				matched++
			}
		}
		u.mu.Unlock()
		if matched == 0 {
			return 0, fmt.Errorf("file %q is not tracked in the materialized index", key)
		}
		if derr := u.vivatDelete(context.Background(), fileID); derr != nil {
			return 0, derr
		}
		u.mu.Lock()
		for ck, entry := range u.index {
			if strings.HasPrefix(ck, prefix) && (entry.Key == key || entry.FileID == fileID || entry.Key == fileID) {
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
		if u.mode == "vivat" {
			fileID := entry.FileID
			if fileID == "" {
				fileID = entry.Key
			}
			if err := u.vivatDelete(context.Background(), fileID); err != nil {
				res.Failed = append(res.Failed, entry.Key+": "+err.Error())
			} else {
				res.Deleted++
			}
		} else if err := deleteObject(u.Setting, entry.Key); err != nil {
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
