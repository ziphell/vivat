// Package uploadcache remembers provider-side media ids (MiniMax
// mm_file://<file_id>, uploaded file ids, asset:// ids …) so the same local
// asset is uploaded once per tenant instead of once per generation.
//
// # Scope
//
// A provider-side media id belongs to the account behind the credential: it
// cannot be shared with another account, and it may become invalid when the
// credential changes. The cache scope is therefore
//
//	protocol + endpoint (base URL) + credential fingerprint
//
// where the fingerprint is an HMAC of the provider's credentials with a random
// per-home salt ($VIVAT_HOME/remote-salt, 0600). Consequences:
//
//   - rotating a key yields a different fingerprint → a fresh scope → the
//     asset is uploaded again (never a stale id from a previous account);
//   - the same key hits the cache, even across provider entries (two provider
//     configs sharing one account share the cache);
//   - the provider entry's name is not part of the scope (renaming or
//     re-pointing a provider does not orphan cached ids, and a name is not an
//     identity);
//   - raw keys are never written: the scope file only stores the fingerprint.
//
// The cache is disposable: deleting $VIVAT_HOME/remote/ costs at most one
// extra upload per asset. The local asset library remains the authority.
package uploadcache

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Scope identifies one tenant (account-ish) for one protocol endpoint.
type Scope struct {
	Protocol   string `json:"protocol"`
	Endpoint   string `json:"endpoint"`
	Credential string `json:"credential"` // HMAC fingerprint, never the key
}

// ID is the file name stem for the scope: 16 hex chars of sha256(scope).
func (s Scope) ID() string {
	sum := sha256.Sum256([]byte(s.Protocol + "\x00" + strings.TrimRight(strings.ToLower(s.Endpoint), "/") + "\x00" + s.Credential))
	return hex.EncodeToString(sum[:8])
}

// Entry is one cached provider-side media id for one asset content hash.
type Entry struct {
	RemoteID   string     `json:"remoteId"`
	UploadedAt time.Time  `json:"uploadedAt"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"` // nil = no declared expiry
}

// Fresh reports whether the entry may still be used at now.
func (e Entry) Fresh(now time.Time) bool {
	if strings.TrimSpace(e.RemoteID) == "" {
		return false
	}
	return e.ExpiresAt == nil || now.Before(*e.ExpiresAt)
}

// Store is one scope's cache file.
type Store struct {
	Scope Scope
	Path  string

	mu      sync.Mutex
	entries map[string]Entry // asset sha256 -> entry
}

// SaltPath is the per-home HMAC salt file.
func SaltPath(home string) string { return filepath.Join(home, "remote-salt") }

// Fingerprint derives the credential fingerprint for a provider's credentials.
// It creates the home salt file on first use (0600).
func Fingerprint(home, apiKey, secretKey string) (string, error) {
	if strings.TrimSpace(apiKey) == "" && strings.TrimSpace(secretKey) == "" {
		return "none", nil
	}
	salt, err := loadOrCreateSalt(home)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, salt)
	_, _ = mac.Write([]byte(apiKey))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(secretKey))
	return hex.EncodeToString(mac.Sum(nil))[:16], nil
}

func loadOrCreateSalt(home string) ([]byte, error) {
	path := SaltPath(home)
	if data, err := os.ReadFile(path); err == nil {
		if salt := strings.TrimSpace(string(data)); len(salt) >= 32 {
			if raw, derr := hex.DecodeString(salt); derr == nil && len(raw) >= 16 {
				return raw, nil
			}
		}
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(buf)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return buf, nil
}

// Open returns the cache store for the given tenant scope. A nil store with an
// error means caching is unavailable (the caller should just upload).
func Open(home, protocolID, endpoint, apiKey, secretKey string) (*Store, error) {
	home = strings.TrimSpace(home)
	if home == "" {
		return nil, errors.New("uploadcache: empty home")
	}
	fp, err := Fingerprint(home, apiKey, secretKey)
	if err != nil {
		return nil, err
	}
	scope := Scope{
		Protocol:   strings.TrimSpace(protocolID),
		Endpoint:   strings.TrimRight(strings.TrimSpace(strings.ToLower(endpoint)), "/"),
		Credential: fp,
	}
	dir := filepath.Join(home, "remote")
	path := filepath.Join(dir, scope.ID()+".json")
	st := &Store{Scope: scope, Path: path, entries: map[string]Entry{}}
	if data, err := os.ReadFile(path); err == nil {
		var file scopeFile
		if json.Unmarshal(data, &file) == nil && file.Entries != nil {
			st.entries = file.Entries
		}
	}
	return st, nil
}

type scopeFile struct {
	Scope   Scope            `json:"scope"`
	Entries map[string]Entry `json:"entries"`
}

// Get returns a fresh cached id for the content hash, if any.
func (s *Store) Get(sha string, now time.Time) (Entry, bool) {
	if s == nil || strings.TrimSpace(sha) == "" {
		return Entry{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[sha]
	if !ok || !entry.Fresh(now) {
		return Entry{}, false
	}
	return entry, true
}

// Put records a freshly uploaded id. ttl <= 0 means "no declared expiry" (the
// id is treated as reusable). Errors are returned but callers may ignore them:
// the cache is only an optimization.
func (s *Store) Put(sha, remoteID string, ttl time.Duration, now time.Time) error {
	if s == nil || strings.TrimSpace(sha) == "" || strings.TrimSpace(remoteID) == "" {
		return nil
	}
	entry := Entry{RemoteID: remoteID, UploadedAt: now.UTC()}
	if ttl > 0 {
		exp := now.UTC().Add(ttl)
		entry.ExpiresAt = &exp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[sha] = entry
	return s.saveLocked()
}

// Delete drops one entry (e.g. after the provider rejected an id as expired).
func (s *Store) Delete(sha string) error {
	if s == nil || strings.TrimSpace(sha) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[sha]; !ok {
		return nil
	}
	delete(s.entries, sha)
	return s.saveLocked()
}

// All returns a copy of the entries (for diagnostics).
func (s *Store) All() map[string]Entry {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Entry, len(s.entries))
	for k, v := range s.entries {
		out[k] = v
	}
	return out
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(scopeFile{Scope: s.Scope, Entries: s.entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}
