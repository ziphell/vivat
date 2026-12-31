package materialize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// Local object-storage management: helps the user see and clean what the
// materialize cache has placed in their own OSS bucket and/or the vivat-maas
// Files API. The local index is the bookkeeping; the remote store is the
// truth, so `Verify` reconciles the two (objects deleted by a bucket
// lifecycle, server TTL, or another machine show up as drift).

// EntryView is one index entry as shown by `vivat storage ls/where/status`.
type EntryView struct {
	CacheKey   string     `json:"-"`
	Backend    string     `json:"backend"` // oss | vivat
	Profile    string     `json:"profile"`
	Key        string     `json:"key,omitempty"`
	FileID     string     `json:"fileId,omitempty"`
	SHA        string     `json:"sha256,omitempty"`
	Size       int64      `json:"size,omitempty"`
	Source     string     `json:"source,omitempty"`
	UploadedAt time.Time  `json:"uploadedAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	Expired    bool       `json:"expired"`
	URL        string     `json:"url,omitempty"`
}

func backendOfCacheKey(ck string) string {
	if strings.HasPrefix(ck, "vivat|") {
		return "vivat"
	}
	return "oss"
}

func profileOfCacheKey(ck, sha string) string {
	if sha != "" {
		return strings.TrimSuffix(ck, "|"+sha)
	}
	if i := strings.LastIndex(ck, "|"); i > 0 {
		return ck[:i]
	}
	return ck
}

func entrySHA(e IndexEntry, ck string) string {
	if e.SHA != "" {
		return e.SHA
	}
	if i := strings.LastIndex(ck, "|"); i >= 0 && i+1 < len(ck) {
		return ck[i+1:]
	}
	return ""
}

func entryExpiry(u *Uploader, e IndexEntry) time.Time {
	if e.ServerExpiresAt != nil {
		return *e.ServerExpiresAt
	}
	if !e.UploadedAt.IsZero() {
		ttl := DefaultObjectTTL
		if u != nil && u.objectTTL > 0 {
			ttl = u.objectTTL
		}
		return e.UploadedAt.Add(ttl)
	}
	return time.Time{}
}

func makeEntryView(u *Uploader, ck string, e IndexEntry, now time.Time) EntryView {
	sha := entrySHA(e, ck)
	v := EntryView{
		CacheKey:   ck,
		Backend:    e.Backend,
		Profile:    profileOfCacheKey(ck, sha),
		Key:        e.Key,
		FileID:     e.FileID,
		SHA:        sha,
		Size:       e.Size,
		Source:     e.Source,
		UploadedAt: e.UploadedAt,
		LastUsedAt: e.LastUsedAt,
	}
	if v.Backend == "" {
		v.Backend = backendOfCacheKey(ck)
	}
	exp := entryExpiry(u, e)
	if !exp.IsZero() && exp.Year() < 9000 { // 9999-… = never expires sentinel
		ev := exp
		v.ExpiresAt = &ev
		v.Expired = now.After(exp)
	}
	if u != nil && u.mode != "" && u.mode != "vivat" && v.Backend == "oss" {
		if loc, herr := u.ObjectURL(e.Key); herr == nil {
			v.URL = loc
		}
	}
	return v
}

// AllViews lists every index entry (all backends/profiles this uploader knows).
func (u *Uploader) AllViews(now time.Time) []EntryView {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]EntryView, 0, len(u.index))
	for ck, e := range u.index {
		out = append(out, makeEntryView(u, ck, e, now))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.After(out[j].UploadedAt) })
	return out
}

// ReadIndexViews lists the materialize index without needing a configured
// storage backend (used by `vivat storage ls/where`).
func ReadIndexViews(now time.Time) ([]EntryView, error) {
	u := &Uploader{indexPath: filepath.Join(config.Home(), "storage", "materialized.json"), index: map[string]IndexEntry{}}
	u.loadIndex()
	return u.AllViews(now), nil
}

func isHexSHA(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// ResolveTargetSHA maps a storage target — an asset id (asset:<id> /
// asset_xxx), a sha256 hex digest, or an existing local file path — to the
// content sha that indexes materialized objects.
func ResolveTargetSHA(target string) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", fmt.Errorf("a local file path, sha256, or asset:<id> is required")
	}
	if strings.HasPrefix(target, "asset:") || strings.HasPrefix(target, "asset_") {
		id := strings.TrimPrefix(target, "asset:")
		store := assets.NewStore(config.Home())
		a, err := store.Get(id)
		if err != nil {
			return "", err
		}
		return a.Sha256, nil
	}
	if isHexSHA(strings.ToLower(target)) {
		return strings.ToLower(target), nil
	}
	f, err := os.Open(target)
	if err != nil {
		return "", fmt.Errorf("%q is neither an asset id, a sha256, nor a readable local file: %w", target, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, cerr := io.Copy(h, f); cerr != nil {
		return "", cerr
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Where lists every materialized copy of the content behind target (a local
// file path, sha256, or asset id) across configured backends.
func (u *Uploader) Where(target string, now time.Time) ([]EntryView, error) {
	sha, err := ResolveTargetSHA(target)
	if err != nil {
		return nil, err
	}
	all := u.AllViews(now)
	out := make([]EntryView, 0)
	for _, v := range all {
		// Only entries belonging to this uploader's profile can be deleted via
		// this backend configuration; entries from other buckets/accounts must
		// not be sent to the wrong bucket or file id.
		if v.SHA == sha && v.Profile == u.profile {
			out = append(out, v)
		}
	}
	return out, nil
}

// VerifyItem is one entry checked against the remote store.
type VerifyItem struct {
	Backend   string     `json:"backend"`
	Profile   string     `json:"profile"`
	Key       string     `json:"key,omitempty"`
	FileID    string     `json:"fileId,omitempty"`
	SHA       string     `json:"sha256,omitempty"`
	Source    string     `json:"source,omitempty"`
	Status    string     `json:"status"` // ok | missing | expired | error
	Error     string     `json:"error,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// VerifyResult summarizes one reconciliation pass.
type VerifyResult struct {
	Backend string       `json:"backend"`
	Checked int          `json:"checked"`
	OK      int          `json:"ok"`
	Missing int          `json:"missing"`
	Expired int          `json:"expired"`
	Errors  int          `json:"errors"`
	Pruned  int          `json:"pruned"`
	Items   []VerifyItem `json:"items"`
	// Skipped marks a backend that was not reconciled because remote probes
	// are opt-in for it (OSS requests are billable).
	Skipped bool   `json:"skipped,omitempty"`
	Note    string `json:"note,omitempty"`
}

// VerifyOptions controls a Verify pass.
type VerifyOptions struct {
	Prune bool
	Now   time.Time
	// ScanOSS enables per-object network probes against the user's OSS bucket.
	// Every probe is a billable OSS request (ranged GET/HEAD), so it is OFF by
	// default and the CLI never turns it on: user-triggered verification only
	// checks the vivat-maas metadata database (file rows rarely drift from OSS
	// anyway). Reserved for internal/offline tooling.
	ScanOSS bool
}

// strictVerifyObject checks one OSS object with a tiny ranged GET; tests stub
// it.
var strictVerifyObject = defaultStrictVerifyObject

func defaultStrictVerifyObject(ctx context.Context, u *Uploader, key string) (bool, error) {
	loc, err := u.ObjectURL(key)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Range", "bytes=0-0")
	client := u.httpClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return false, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return true, nil
	default:
		return false, fmt.Errorf("remote returned HTTP %d", resp.StatusCode)
	}
}

func (u *Uploader) verifyVivatExists(ctx context.Context, fileID string) (bool, error) {
	resp, err := u.vivatRequest(ctx, http.MethodGet, "/v1/files/"+url.PathEscape(fileID), nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return false, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return false, fmt.Errorf("vivat authentication failed (HTTP %d) — check the API key / login state", resp.StatusCode)
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return true, nil
	default:
		return false, fmt.Errorf("vivat returned HTTP %d", resp.StatusCode)
	}
}

// Verify reconciles this uploader's backend entries with the remote store:
// objects that no longer exist are reported as missing (and pruned from the
// local index when prune is true); objects that still exist but are past their
// local expiry are reported as expired (candidates for gc).
//
// OSS probing is opt-in (opts.ScanOSS): OSS requests are billable, so the
// default is to skip the OSS backend entirely rather than issue one request per
// indexed object. The vivat backend checks the gateway's metadata endpoint,
// which is not a user-billed object-store request.
func (u *Uploader) Verify(ctx context.Context, opts VerifyOptions) VerifyResult {
	mode := u.Mode()
	res := VerifyResult{Backend: mode, Items: []VerifyItem{}}
	if mode == "oss" && !opts.ScanOSS {
		res.Skipped = true
		res.Note = "OSS remote scan skipped (each OSS request is billable; user-side verification only checks the vivat-maas metadata database)"
		return res
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	prune := opts.Prune
	u.mu.Lock()
	keys := make([]string, 0, len(u.index))
	for ck := range u.index {
		if (mode == "vivat") != strings.HasPrefix(ck, "vivat|") {
			continue
		}
		keys = append(keys, ck)
	}
	sort.Strings(keys)
	u.mu.Unlock()
	prunedAny := false
	for _, ck := range keys {
		u.mu.Lock()
		e, ok := u.index[ck]
		u.mu.Unlock()
		if !ok {
			continue
		}
		sha := entrySHA(e, ck)
		item := VerifyItem{
			Backend: mode, Profile: profileOfCacheKey(ck, sha), Key: e.Key, FileID: e.FileID,
			SHA: sha, Source: e.Source,
		}
		if exp := entryExpiry(u, e); !exp.IsZero() {
			ev := exp
			item.ExpiresAt = &ev
		}
		res.Checked++
		var exists bool
		var verr error
		if mode == "vivat" {
			id := e.FileID
			if id == "" {
				id = e.Key
			}
			exists, verr = u.verifyVivatExists(ctx, id)
		} else {
			exists, verr = strictVerifyObject(ctx, u, e.Key)
		}
		switch {
		case verr != nil:
			res.Errors++
			item.Status = "error"
			item.Error = verr.Error()
		case !exists:
			res.Missing++
			item.Status = "missing"
			if prune {
				u.mu.Lock()
				delete(u.index, ck)
				u.mu.Unlock()
				prunedAny = true
				res.Pruned++
			}
		case !entryExpiry(u, e).IsZero() && now.After(entryExpiry(u, e)):
			res.Expired++
			item.Status = "expired"
			res.OK++
		default:
			res.OK++
			item.Status = "ok"
		}
		res.Items = append(res.Items, item)
	}
	if prunedAny {
		u.mu.Lock()
		u.saveIndexLocked()
		u.mu.Unlock()
	}
	return res
}

// jsonUnused keeps encoding/json imported for future IndexEntry helpers.
var _ = json.Marshal
