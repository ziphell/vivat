package materialize

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/storage"
)

// The "vivat" storage backend materializes outbound references through the
// vivat-maas Files API (/v1/files) instead of a self-hosted OSS bucket: one
// account API key replaces bucket/region/AK/SK configuration.
//
//   - Uploads go to POST /v1/files (multipart). The server dedupes identical
//     content by sha256 per account, so re-uploading the same bytes after the
//     server-side expiry refreshes the same file id.
//   - The local index remembers each file's server-side expiry (expiresAt);
//     an entry is reused while fresh and re-uploaded (refreshed) otherwise.
//   - PublicURL returns the stable handle "vivat_file://<file_id>" for
//     requests routed through the vivat-api gateway (the gateway resolves the
//     handle per protocol). PublicFetchURL returns a real fetchable URL via
//     GET /v1/files/{id}/url for providers called directly (custom providers,
//     `vivat asset url`, …).

const defaultVivatAPIBase = "https://api.vivat-ai.com"

var errVivatFileExpired = errors.New("vivat file expired")

// vivatSettings resolves base URL + API key for storage.backend=vivat from
// storage.vivat, falling back to any configured vivat-api protocol provider.
func vivatSettings(cfg *config.Config) (baseURL, apiKey string, err error) {
	if cfg == nil {
		return "", "", ErrNotConfigured
	}
	if cfg.Storage.Vivat != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(cfg.Storage.Vivat.BaseURL), "/")
		apiKey = strings.TrimSpace(cfg.Storage.Vivat.APIKey)
	}
	if baseURL == "" || apiKey == "" {
		for _, p := range cfg.Providers {
			proto := strings.ToLower(strings.TrimSpace(p.Protocol))
			if !strings.HasPrefix(proto, "vivat-api") {
				continue
			}
			if apiKey == "" {
				apiKey = strings.TrimSpace(p.APIKey)
			}
			if baseURL == "" {
				baseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
				if baseURL == "" {
					baseURL = defaultVivatAPIBase
				}
			}
			if baseURL != "" && apiKey != "" {
				break
			}
		}
	}
	if baseURL == "" {
		baseURL = defaultVivatAPIBase
	}
	if apiKey == "" {
		return "", "", fmt.Errorf("object storage is not configured: set storage.backend=vivat needs a vivat-api API key — run `vivat connect vivat-api` or set storage.vivat.apiKey")
	}
	return baseURL, apiKey, nil
}

// VivatStorageSettings resolves the vivat-maas API base URL and API key for
// storage.vivat (falling back to a configured vivat-api provider). Exported
// for clients outside materialize (e.g. the Cloud Drive).
func VivatStorageSettings(cfg *config.Config) (baseURL, apiKey string, err error) {
	return vivatSettings(cfg)
}

func newVivatUploader(cfg *config.Config) (*Uploader, error) {
	base, key, err := vivatSettings(cfg)
	if err != nil {
		return nil, err
	}
	return newVivatUploaderFor(base, key)
}

// NewVivatFor builds a Files API uploader for a specific official gateway
// provider (its base URL and API key). It is independent of storage.backend.
func NewVivatFor(baseURL, apiKey string) (*Uploader, error) {
	return newVivatUploaderFor(baseURL, apiKey)
}

func newVivatUploaderFor(base, key string) (*Uploader, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultVivatAPIBase
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("official vivat-api provider needs an API key to upload references to the Files API")
	}
	u := &Uploader{
		Setting: storage.Settings{
			Enabled:  true,
			Provider: "vivat",
			Endpoint: base,
			Runtime:  storage.RuntimePolicy{ProviderAccessURLTTL: 4 * time.Hour},
		},
		mode:       "vivat",
		vivatBase:  base,
		vivatKey:   key,
		profile:    "vivat|" + base + "|" + credentialTag(key),
		indexPath:  filepath.Join(config.Home(), "storage", "materialized.json"),
		objectTTL:  0, // server-managed expiry (entry.ServerExpiresAt)
		httpClient: &http.Client{Timeout: 5 * time.Minute},
		index:      map[string]IndexEntry{},
	}
	u.loadIndex()
	return u, nil
}

// purposeForMime maps a mime type to the Files API purpose (image | video |
// audio | file).
func purposeForMime(mimeType string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	switch {
	case strings.HasPrefix(base, "image/"):
		return "image"
	case strings.HasPrefix(base, "video/"):
		return "video"
	case strings.HasPrefix(base, "audio/"):
		return "audio"
	}
	return "file"
}

func (u *Uploader) vivatRequest(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u.vivatBase+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("authorization", "Bearer "+u.vivatKey)
	if contentType != "" {
		req.Header.Set("content-type", contentType)
	}
	client := u.httpClient
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

type vivatFileResponse struct {
	ID        string `json:"id"`
	ExpiresAt string `json:"expires_at"`
	URL       string `json:"url"`
	Error     struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
}

func parseVivatResponse(resp *http.Response) (*vivatFileResponse, error) {
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out vivatFileResponse
	_ = json.Unmarshal(data, &out)
	return &out, nil
}

func (u *Uploader) vivatUpload(ctx context.Context, sha string, data []byte, mimeType string) (string, *time.Time, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("purpose", purposeForMime(mimeType))
	name := "vivat-" + sha
	if len(sha) > 12 {
		name = "vivat-" + sha[:12]
	}
	name += extForMime(mimeType)
	part, err := mw.CreateFormFile("file", name)
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(data); err != nil {
		return "", nil, err
	}
	if err := mw.Close(); err != nil {
		return "", nil, err
	}
	resp, err := u.vivatRequest(ctx, http.MethodPost, "/v1/files", &buf, mw.FormDataContentType())
	if err != nil {
		return "", nil, fmt.Errorf("upload media to vivat files: %w", err)
	}
	out, _ := parseVivatResponse(resp)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(out.Error.Message)
		if msg == "" {
			msg = resp.Status
		}
		return "", nil, fmt.Errorf("upload media to vivat files: %s", msg)
	}
	if out.ID == "" {
		return "", nil, errors.New("upload media to vivat files: response missing file id")
	}
	var expires *time.Time
	if t, perr := time.Parse(time.RFC3339, strings.TrimSpace(out.ExpiresAt)); perr == nil {
		expires = &t
	}
	return out.ID, expires, nil
}

// vivatEnsure returns the file id for data, reusing a fresh index entry or
// uploading (the server dedupes by sha256 and refreshes an expired file with
// the same content in place).
func (u *Uploader) vivatEnsure(ctx context.Context, data []byte, mimeType string, force bool, source string) (fileID string, uploaded bool, err error) {
	sha := shaHex(data)
	if !force {
		if entry, ok := u.lookup(sha); ok && u.fresh(entry, time.Now()) {
			id := entry.FileID
			if id == "" {
				id = entry.Key
			}
			if id != "" {
				u.touch(sha)
				return id, false, nil
			}
		}
	}
	id, expires, err := u.vivatUpload(ctx, sha, data, mimeType)
	if err != nil {
		return "", false, err
	}
	u.rememberVivat(sha, id, expires, int64(len(data)), source)
	return id, true, nil
}

func (u *Uploader) vivatFetchURL(ctx context.Context, fileID string) (string, error) {
	resp, err := u.vivatRequest(ctx, http.MethodGet, "/v1/files/"+url.PathEscape(fileID)+"/url", nil, "")
	if err != nil {
		return "", fmt.Errorf("resolve vivat file url: %w", err)
	}
	out, _ := parseVivatResponse(resp)
	if resp.StatusCode == http.StatusGone || (resp.StatusCode == http.StatusBadRequest && strings.Contains(out.Error.Code, "file_expired")) {
		return "", errVivatFileExpired
	}
	if resp.StatusCode != http.StatusOK || out.URL == "" {
		msg := strings.TrimSpace(out.Error.Message)
		if msg == "" {
			msg = resp.Status
		}
		return "", fmt.Errorf("resolve vivat file url: %s", msg)
	}
	return out.URL, nil
}

func (u *Uploader) vivatDelete(ctx context.Context, fileID string) error {
	resp, err := u.vivatRequest(ctx, http.MethodDelete, "/v1/files/"+url.PathEscape(fileID), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return fmt.Errorf("delete vivat file: %s", resp.Status)
}

func (u *Uploader) rememberVivat(sha, fileID string, expiresAt *time.Time, size int64, source string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ck := u.cacheKey(sha)
	entry := IndexEntry{
		CacheKey: ck, Key: fileID, FileID: fileID, UploadedAt: time.Now().UTC(), ServerExpiresAt: expiresAt,
		SHA: sha, Backend: "vivat", Size: size, Source: strings.TrimSpace(source),
	}
	u.index[ck] = entry
	u.saveIndexLocked()
}

// NewVivat builds the vivat-maas Files API uploader regardless of storage.backend.
func NewVivat(cfg *config.Config) (*Uploader, error) {
	return newVivatUploader(cfg)
}

func (u *Uploader) forget(sha string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ck := u.cacheKey(sha)
	if _, ok := u.index[ck]; ok {
		delete(u.index, ck)
		u.saveIndexLocked()
	}
}

// VivatFileInfo is the Files API metadata fetched for an existing
// vivat_file://<id> reference (width/height/duration for pre-run estimates).
type VivatFileInfo struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	MimeType   string  `json:"mime_type"`
	Filename   string  `json:"filename"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	DurationMs int64   `json:"duration_ms"`
	FPS        float64 `json:"fps,omitempty"`
	ExpiresAt  string  `json:"expires_at"`
	Error      struct {
		Message string `json:"message"`
	} `json:"error"`
}

// FetchVivatFileInfo reads GET /v1/files/{id} metadata from the official
// gateway (no download). It is best-effort: callers ignore errors and simply
// leave the reference without metadata.
func FetchVivatFileInfo(ctx context.Context, baseURL, apiKey, fileID string) (*VivatFileInfo, error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return nil, fmt.Errorf("missing file id")
	}
	u, err := NewVivatFor(baseURL, apiKey)
	if err != nil {
		return nil, err
	}
	resp, err := u.vivatRequest(ctx, http.MethodGet, "/v1/files/"+url.PathEscape(fileID), nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("files metadata HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var out VivatFileInfo
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out.ID == "" {
		return nil, fmt.Errorf("files metadata missing id")
	}
	return &out, nil
}
