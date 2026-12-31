// Package clouddrive implements the private cloud Cloud Drive for vivat's local
// content-addressed asset library.
//
// The cloud side is a single account-wide manifest (list of asset records) plus
// the blobs stored in the cli Files API namespace. Assets are immutable and
// content-addressed (sha256), so push/pull are additive merges: no path
// mirroring, no rename detection, no last-write-wins conflict resolution and
// no cross-OS filename issues (blob keys are hashes). Deletions are not synced
// in this first version (cloud is a superset backup; use `vivat storage rm`
// with the API key for explicit cloud cleanup).
package clouddrive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/materialize"
)

type ManifestAsset struct {
	assets.Asset
	FileID string `json:"fileId,omitempty"`
}

type Manifest struct {
	Version   int             `json:"version"`
	UpdatedAt string          `json:"updatedAt,omitempty"`
	Assets    []ManifestAsset `json:"assets"`
}

type InventoryItem struct {
	ID        string `json:"fileId"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
	MimeType  string `json:"mimeType"`
}

type Client struct {
	BaseURL  string
	APIKey   string
	DeviceID string
	HTTP     *http.Client
}

// loadOrCreateDeviceID returns the stable per-install sync device id stored in
// $VIVAT_HOME/storage/sync-state.json (never synced; sent as X-Cloud-Device).
func loadOrCreateDeviceID(home string) string {
	path := filepath.Join(home, "storage", "sync-state.json")
	var st struct {
		DeviceID string `json:"deviceId"`
	}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &st) == nil && strings.TrimSpace(st.DeviceID) != "" {
			return strings.TrimSpace(st.DeviceID)
		}
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "dev_" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	id := "dev_" + hex.EncodeToString(buf)
	st.DeviceID = id
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		if b, jerr := json.MarshalIndent(st, "", "  "); jerr == nil {
			tmp := path + ".tmp"
			if werr := os.WriteFile(tmp, append(b, 10), 0o600); werr == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
	return id
}

func NewClient(cfg *config.Config) (*Client, error) {
	base, key, err := materialize.VivatStorageSettings(cfg)
	if err != nil {
		return nil, err
	}
	return &Client{
		BaseURL:  strings.TrimRight(base, "/"),
		APIKey:   key,
		DeviceID: loadOrCreateDeviceID(config.Home()),
		HTTP:     &http.Client{Timeout: 0},
	}, nil
}

func (c *Client) client() *http.Client {
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 0}
	}
	return c.HTTP
}

func (c *Client) doJSON(ctx context.Context, method, path string, body []byte, contentType string) (*http.Response, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	if contentType != "" {
		req.Header.Set("content-type", contentType)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if rerr != nil {
		return resp, nil, rerr
	}
	return resp, data, nil
}

func apiErr(resp *http.Response, data []byte) error {
	msg := strings.TrimSpace(string(data))
	var env struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &env) == nil && env.Error.Message != "" {
		if env.Error.Code != "" {
			msg = env.Error.Code + ": " + env.Error.Message
		} else {
			msg = env.Error.Message
		}
	}
	return fmt.Errorf("sync api HTTP %d: %s", resp.StatusCode, msg)
}

// GetManifest returns the account's remote manifest; found=false on 404.
func (c *Client) GetManifest(ctx context.Context) (*Manifest, bool, error) {
	m, _, found, err := c.GetManifestWithSha(ctx)
	return m, found, err
}

// GetManifestWithSha also returns the server's x-cloud-sha for optimistic
// concurrency (pass it to PutManifestCAS as expectedSha).
func (c *Client) GetManifestWithSha(ctx context.Context) (*Manifest, string, bool, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/manifest", nil, "")
	if err != nil {
		return nil, "", false, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, "", false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", false, apiErr(resp, data)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, "", false, fmt.Errorf("decode sync manifest: %w", err)
	}
	if m.Version == 0 {
		m.Version = 1
	}
	return &m, strings.TrimSpace(resp.Header.Get("x-cloud-sha")), true, nil
}

func isSyncConflict(resp *http.Response, data []byte) bool {
	if resp == nil || resp.StatusCode != http.StatusConflict {
		return false
	}
	return strings.Contains(string(data), "cloud_conflict")
}

// PutManifestCAS replaces the remote manifest with optimistic concurrency.
// When expectedSha is empty the request requires the manifest to not exist yet
// (If-None-Match: *); otherwise If-Match: expectedSha. On conflict it returns
// conflict=true (no error) so the caller can re-fetch, merge and retry.
func (c *Client) PutManifestCAS(ctx context.Context, m *Manifest, expectedSha string) (conflict bool, err error) {
	if m.Version == 0 {
		m.Version = 1
	}
	body, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.BaseURL+"/v1/cloud/manifest", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	req.Header.Set("content-type", "application/json")
	if strings.TrimSpace(expectedSha) == "" {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", strings.TrimSpace(expectedSha))
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if isSyncConflict(resp, data) {
		return true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, apiErr(resp, data)
	}
	return false, nil
}

// PutManifest replaces the account's remote manifest (unconditional wrapper).
func (c *Client) PutManifest(ctx context.Context, m *Manifest) error {
	_, err := c.PutManifestCAS(ctx, m, "")
	return err
}

// Inventory lists the live remote blobs by sha256 → file id.
func (c *Client) Inventory(ctx context.Context) (map[string]InventoryItem, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/inventory", nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiErr(resp, data)
	}
	var env struct {
		Data []InventoryItem `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("decode sync inventory: %w", err)
	}
	out := make(map[string]InventoryItem, len(env.Data))
	for _, it := range env.Data {
		sha := strings.ToLower(strings.TrimSpace(it.SHA256))
		if sha == "" || strings.TrimSpace(it.ID) == "" {
			continue
		}
		if _, exists := out[sha]; !exists {
			out[sha] = it
		}
	}
	return out, nil
}

func tombstoneSets(ctx context.Context, client *Client) (assets, projects, sessions map[string]bool) {
	assets, projects, sessions = map[string]bool{}, map[string]bool{}, map[string]bool{}
	tombs, err := client.ListTombstones(ctx)
	if err != nil {
		return
	}
	for _, t := range tombs {
		switch t.Kind {
		case "asset":
			assets[t.ObjectID] = true
		case "project":
			projects[t.ObjectID] = true
		case "session":
			sessions[t.ObjectID] = true
		}
	}
	return
}

func projectFileTombstones(ctx context.Context, client *Client) map[string]map[string]string {
	out := map[string]map[string]string{}
	tombs, err := client.ListTombstones(ctx)
	if err != nil {
		return out
	}
	for _, t := range tombs {
		if t.Kind != "project_file" || t.ObjectID == "" || t.Path == "" {
			continue
		}
		m := out[t.ObjectID]
		if m == nil {
			m = map[string]string{}
			out[t.ObjectID] = m
		}
		m[t.Path] = t.BaseSHA
	}
	return out
}

func purposeForMime(mime string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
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

// UploadReader uploads one blob to POST /v1/files (multipart, cli namespace).
func (c *Client) UploadReader(ctx context.Context, r io.Reader, filename, purpose string) (string, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer pw.Close()
		_ = mw.WriteField("purpose", purpose)
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(fw, r); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.CloseWithError(mw.Close())
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/files", pr)
	if err != nil {
		return "", err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	req.Header.Set("content-type", mw.FormDataContentType())
	if c.DeviceID != "" {
		req.Header.Set("X-Cloud-Device", c.DeviceID)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", apiErr(resp, data)
	}
	var f struct {
		ID   string `json:"id"`
		SHA  string `json:"sha256"`
		Size int64  `json:"bytes"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return "", fmt.Errorf("decode upload response: %w", err)
	}
	if strings.TrimSpace(f.ID) == "" {
		return "", fmt.Errorf("upload response missing file id")
	}
	return f.ID, nil
}

// UploadSmart uploads a blob through the directed presigned flow
// (POST /v1/files/uploads → PUT to storage → POST /complete, sha256 dedupe).
// vivat-maas production always uses an object-storage backend, so sync
// uploads are direct-only (no gateway multipart fallback).
func (c *Client) UploadSmart(ctx context.Context, rs io.ReadSeeker, size int64, sha, filename, purpose string) (string, error) {
	if size <= 0 || strings.TrimSpace(sha) == "" {
		return "", fmt.Errorf("direct upload requires size_bytes and sha256")
	}
	id, fallback, err := c.tryDirectUpload(ctx, rs, size, sha, filename, purpose)
	if fallback {
		return "", fmt.Errorf("direct upload is unavailable on this gateway (object storage backend required for sync)")
	}
	return id, err
}

func (c *Client) tryDirectUpload(ctx context.Context, rs io.ReadSeeker, size int64, sha, filename, purpose string) (id string, fallback bool, err error) {
	body, _ := json.Marshal(map[string]any{
		"filename": filename, "purpose": purpose, "size_bytes": size, "sha256": sha,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/files/uploads", bytes.NewReader(body))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	req.Header.Set("content-type", "application/json")
	if c.DeviceID != "" {
		req.Header.Set("X-Cloud-Device", c.DeviceID)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return "", false, err
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest && strings.Contains(string(data), "direct_upload_unavailable") {
		return "", true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, apiErr(resp, data)
	}
	var session struct {
		ID     string `json:"id"`
		Upload struct {
			Method  string            `json:"method"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"upload"`
	}
	if err := json.Unmarshal(data, &session); err != nil {
		return "", false, fmt.Errorf("decode direct upload session: %w", err)
	}
	if session.ID == "" || session.Upload.URL == "" {
		return "", false, fmt.Errorf("direct upload session missing id/url")
	}
	method := session.Upload.Method
	if method == "" {
		method = http.MethodPut
	}
	// PUT with lightweight retries (whole-body retry, not resumable). Network
	// errors and 5xx/429 are retried with backoff; the presigned URL stays valid
	// for the upload session TTL.
	var putErr error
	putOK := false
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			if _, serr := rs.Seek(0, io.SeekStart); serr != nil {
				return "", false, serr
			}
			if werr := sleepCtx(ctx, time.Duration(attempt)*300*time.Millisecond); werr != nil {
				return "", false, werr
			}
		}
		putReq, perr := http.NewRequestWithContext(ctx, method, session.Upload.URL, rs)
		if perr != nil {
			return "", false, perr
		}
		for k, v := range session.Upload.Headers {
			putReq.Header.Set(k, v)
		}
		if putReq.Header.Get("content-type") == "" {
			putReq.Header.Set("content-type", "application/octet-stream")
		}
		putResp, derr := c.client().Do(putReq)
		if derr != nil {
			putErr = derr
			continue
		}
		putData, _ := io.ReadAll(io.LimitReader(putResp.Body, 64<<10))
		putResp.Body.Close()
		if putResp.StatusCode >= 200 && putResp.StatusCode < 300 {
			putOK = true
			break
		}
		putErr = fmt.Errorf("direct upload PUT failed: HTTP %d %s", putResp.StatusCode, strings.TrimSpace(string(putData)))
		if putResp.StatusCode < 500 && putResp.StatusCode != http.StatusTooManyRequests {
			return "", false, putErr
		}
	}
	if !putOK {
		return "", false, putErr
	}
	// Complete with retries (idempotent on the server).
	var compErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			if werr := sleepCtx(ctx, time.Duration(attempt)*300*time.Millisecond); werr != nil {
				return "", false, werr
			}
		}
		compReq, cerr := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/files/"+url.PathEscape(session.ID)+"/complete", nil)
		if cerr != nil {
			return "", false, cerr
		}
		compReq.Header.Set("authorization", "Bearer "+c.APIKey)
		if c.DeviceID != "" {
			compReq.Header.Set("X-Cloud-Device", c.DeviceID)
		}
		compResp, derr := c.client().Do(compReq)
		if derr != nil {
			compErr = derr
			continue
		}
		compData, _ := io.ReadAll(io.LimitReader(compResp.Body, 1<<20))
		compResp.Body.Close()
		if compResp.StatusCode >= 200 && compResp.StatusCode < 300 {
			var out struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(compData, &out)
			if out.ID == "" {
				out.ID = session.ID
			}
			return out.ID, false, nil
		}
		compErr = apiErr(compResp, compData)
		if compResp.StatusCode < 500 && compResp.StatusCode != http.StatusTooManyRequests {
			return "", false, compErr
		}
	}
	return "", false, compErr
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Download opens GET /v1/files/{id}/content (follows the S3 302 redirect).
func (c *Client) Download(ctx context.Context, fileID string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v1/files/"+url.PathEscape(fileID)+"/content", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, apiErr(resp, data)
	}
	return resp.Body, nil
}

func normSHA(a assets.Asset) string { return strings.ToLower(strings.TrimSpace(a.Sha256)) }

func manifestAsset(a assets.Asset, fileID string) ManifestAsset {
	return ManifestAsset{Asset: a, FileID: fileID}
}

func mergeEntries(existing, incoming []ManifestAsset) []ManifestAsset {
	byID := make(map[string]ManifestAsset, len(existing)+len(incoming))
	order := make([]string, 0, len(existing)+len(incoming))
	add := func(e ManifestAsset) {
		key := strings.TrimSpace(e.ID)
		if key == "" {
			key = normSHA(e.Asset)
		}
		if key == "" {
			return
		}
		if cur, ok := byID[key]; ok {
			byID[key] = mergeOne(cur, e)
			return
		}
		byID[key] = e
		order = append(order, key)
	}
	for _, e := range existing {
		add(e)
	}
	for _, e := range incoming {
		add(e)
	}
	out := make([]ManifestAsset, 0, len(order))
	for _, k := range order {
		out = append(out, byID[k])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func appendUnique(list []string, values ...string) ([]string, bool) {
	changed := false
	for _, v := range values {
		if v == "" {
			continue
		}
		found := false
		for _, x := range list {
			if x == v {
				found = true
				break
			}
		}
		if !found {
			list = append(list, v)
			changed = true
		}
	}
	return list, changed
}

func mergeOne(a, b ManifestAsset) ManifestAsset {
	out := a
	if out.FileID == "" {
		out.FileID = b.FileID
	}
	if out.Source.Prompt == "" {
		out.Source.Prompt = b.Source.Prompt
	}
	if out.Source.Name == "" {
		out.Source.Name = b.Source.Name
	}
	if out.Mime == "" {
		out.Mime = b.Mime
	}
	if out.MediaType == "" {
		out.MediaType = b.MediaType
	}
	if out.Media == nil && b.Media != nil {
		out.Media = b.Media
	}
	out.ProjectIDs, _ = appendUnique(out.ProjectIDs, b.ProjectIDs...)
	out.SessionIDs, _ = appendUnique(out.SessionIDs, b.SessionIDs...)
	if out.UsedAt == nil || (b.UsedAt != nil && b.UsedAt.Before(*out.UsedAt)) {
		if b.UsedAt != nil {
			out.UsedAt = b.UsedAt
		}
	}
	if b.UseCount > out.UseCount {
		out.UseCount = b.UseCount
	}
	if assets.IsLibraryAsset(b.Asset) && !assets.IsLibraryAsset(out.Asset) {
		out.Kind = assets.KindLibrary
	}
	return out
}

type PushResult struct {
	DryRun         bool     `json:"dryRun"`
	LocalAssets    int      `json:"localAssets"`
	Uploaded       int      `json:"uploaded"`
	UploadedBytes  int64    `json:"uploadedBytes"`
	AlreadyRemote  int      `json:"alreadyRemote"`
	RemoteAssets   int      `json:"remoteAssets"`
	ManifestAssets int      `json:"manifestAssets"`
	Failed         []string `json:"failed,omitempty"`

	Projects             int      `json:"projects,omitempty"`
	ProjectFilesUploaded int      `json:"projectFilesUploaded,omitempty"`
	ProjectBytesUploaded int64    `json:"projectBytesUploaded,omitempty"`
	Sessions             int      `json:"sessions,omitempty"`
	SessionBlobsUploaded int      `json:"sessionBlobsUploaded,omitempty"`
	SessionBytesUploaded int64    `json:"sessionBytesUploaded,omitempty"`
	BundleFailed         []string `json:"bundleFailed,omitempty"`
}

func pushAssetsManifest(ctx context.Context, store *assets.Store, client *Client, dryRun bool, skipAssets map[string]bool) (PushResult, map[string]InventoryItem, error) {
	local, err := store.ListAll()
	if err != nil {
		return PushResult{}, nil, err
	}
	var inv map[string]InventoryItem
	var res PushResult
	for attempt := 0; attempt < 5; attempt++ {
		remote, remoteSha, found, gerr := client.GetManifestWithSha(ctx)
		if gerr != nil {
			return res, inv, gerr
		}
		var remoteAssets []ManifestAsset
		if found && remote != nil {
			remoteAssets = remote.Assets
		}
		inv, err = client.Inventory(ctx)
		if err != nil {
			return res, inv, err
		}
		res = PushResult{DryRun: dryRun, LocalAssets: len(local), RemoteAssets: len(remoteAssets)}
		entries := make([]ManifestAsset, 0, len(local))
		for _, a := range local {
			if skipAssets[a.ID] {
				continue
			}
			sha := normSHA(a)
			if sha == "" {
				continue
			}
			fileID := ""
			if it, ok := inv[sha]; ok {
				fileID = it.ID
				res.AlreadyRemote++
			} else if dryRun {
				res.Uploaded++
				res.UploadedBytes += a.Size
			} else {
				f, oerr := store.OpenBlob(a)
				if oerr != nil {
					res.Failed = append(res.Failed, a.ID+": "+oerr.Error())
					continue
				}
				name := a.Source.Name
				if strings.TrimSpace(name) == "" {
					name = a.ID
				}
				id, uerr := client.UploadSmart(ctx, f, a.Size, sha, name, purposeForMime(a.Mime))
				_ = f.Close()
				if uerr != nil {
					res.Failed = append(res.Failed, a.ID+": "+uerr.Error())
					continue
				}
				inv[sha] = InventoryItem{ID: id, SHA256: sha, SizeBytes: a.Size, MimeType: a.Mime}
				res.Uploaded++
				res.UploadedBytes += a.Size
				fileID = id
			}
			entries = append(entries, manifestAsset(a, fileID))
		}
		merged := Manifest{Version: 1, UpdatedAt: time.Now().UTC().Format(time.RFC3339), Assets: mergeEntries(remoteAssets, entries)}
		res.ManifestAssets = len(merged.Assets)
		if dryRun {
			break
		}
		conflict, perr := client.PutManifestCAS(ctx, &merged, remoteSha)
		if perr != nil {
			return res, inv, perr
		}
		if !conflict {
			break
		}
		if attempt == 4 {
			return res, inv, fmt.Errorf("sync manifest conflict persisted after retries")
		}
	}
	return res, inv, nil
}

// Push uploads missing local blobs and merges local asset records into the
// remote manifest (additive: remote entries are kept), then syncs project
// bundles and the session index. Manifest writes use optimistic concurrency:
// on 409 the client re-fetches, merges again and retries.
func Push(ctx context.Context, store *assets.Store, client *Client, dryRun bool) (PushResult, error) {
	skipAssets, skipProjects, skipSessions := tombstoneSets(ctx, client)
	res, inv, err := pushAssetsManifest(ctx, store, client, dryRun, skipAssets)
	if err != nil {
		return res, err
	}
	projectTombs := projectFileTombstones(ctx, client)
	ps, perr := pushProjects(ctx, client, inv, dryRun, skipProjects, projectTombs)
	if perr != nil && len(ps.failed) == 0 {
		ps.failed = append(ps.failed, perr.Error())
	}
	res.Projects = ps.projects
	res.ProjectFilesUploaded = ps.filesUploaded
	res.ProjectBytesUploaded = ps.bytesUploaded
	res.BundleFailed = append(res.BundleFailed, ps.failed...)
	ss, serr := pushSessions(ctx, client, inv, dryRun, skipSessions)
	if serr != nil && len(ss.failed) == 0 {
		ss.failed = append(ss.failed, serr.Error())
	}
	res.Sessions = ss.sessions
	res.SessionBlobsUploaded = ss.filesUploaded
	res.SessionBytesUploaded = ss.bytesUploaded
	res.BundleFailed = append(res.BundleFailed, ss.failed...)
	return res, nil
}

type PullResult struct {
	DryRun          bool     `json:"dryRun"`
	NoManifest      bool     `json:"noManifest,omitempty"`
	RemoteAssets    int      `json:"remoteAssets"`
	Downloaded      int      `json:"downloaded"`
	DownloadedBytes int64    `json:"downloadedBytes"`
	SkippedExisting int      `json:"skippedExisting"`
	MissingBlob     []string `json:"missingBlob,omitempty"`
	Failed          []string `json:"failed,omitempty"`

	Projects               int      `json:"projects,omitempty"`
	ProjectFilesDownloaded int      `json:"projectFilesDownloaded,omitempty"`
	ProjectBytesDownloaded int64    `json:"projectBytesDownloaded,omitempty"`
	ProjectConflicts       []string `json:"projectConflicts,omitempty"`
	Sessions               int      `json:"sessions,omitempty"`
	SessionBlobsDownloaded int      `json:"sessionBlobsDownloaded,omitempty"`
	SessionBytesDownloaded int64    `json:"sessionBytesDownloaded,omitempty"`
	BundleFailed           []string `json:"bundleFailed,omitempty"`
}

// Pull imports remote manifest assets whose blobs are not present locally.
// Local assets are never deleted (cloud is a superset backup in v1).
func Pull(ctx context.Context, store *assets.Store, client *Client, dryRun bool) (PullResult, error) {
	remote, found, err := client.GetManifest(ctx)
	if err != nil {
		return PullResult{}, err
	}
	res := PullResult{DryRun: dryRun}
	skipAssets, skipProjects, skipSessions := tombstoneSets(ctx, client)
	inv, err := client.Inventory(ctx)
	if err != nil {
		return PullResult{}, err
	}
	local, err := store.ListAll()
	if err != nil {
		return PullResult{}, err
	}
	localIDs := map[string]bool{}
	localSHAs := map[string]bool{}
	for _, a := range local {
		localIDs[a.ID] = true
		if sha := normSHA(a); sha != "" {
			localSHAs[sha] = true
		}
	}
	var remoteAssets []ManifestAsset
	if !found || remote == nil {
		res.NoManifest = true
	} else {
		remoteAssets = remote.Assets
		res.RemoteAssets = len(remoteAssets)
	}
	for _, e := range remoteAssets {
		if skipAssets[e.ID] {
			continue
		}
		sha := normSHA(e.Asset)
		if e.ID != "" && localIDs[e.ID] || sha != "" && localSHAs[sha] {
			res.SkippedExisting++
			continue
		}
		fileID := ""
		if it, ok := inv[sha]; ok {
			fileID = it.ID
		}
		if fileID == "" {
			fileID = strings.TrimSpace(e.FileID)
		}
		if fileID == "" {
			res.MissingBlob = append(res.MissingBlob, e.ID)
			continue
		}
		if dryRun {
			res.Downloaded++
			res.DownloadedBytes += e.Size
			continue
		}
		rc, derr := client.Download(ctx, fileID)
		if derr != nil {
			res.Failed = append(res.Failed, e.ID+": "+derr.Error())
			continue
		}
		a := e.Asset
		if strings.TrimSpace(a.Sha256) == "" {
			a.Sha256 = sha
		}
		got, ierr := store.ImportFromCloud(a, rc)
		_ = rc.Close()
		if ierr != nil {
			res.Failed = append(res.Failed, e.ID+": "+ierr.Error())
			continue
		}
		localIDs[got.ID] = true
		if s := normSHA(got); s != "" {
			localSHAs[s] = true
		}
		res.Downloaded++
		res.DownloadedBytes += got.Size
	}
	projectTombs := projectFileTombstones(ctx, client)
	pp, perr := pullProjects(ctx, client, inv, dryRun, skipProjects, projectTombs)
	if perr != nil && len(pp.failed) == 0 {
		pp.failed = append(pp.failed, perr.Error())
	}
	res.Projects = pp.projects
	res.ProjectFilesDownloaded = pp.filesDownloaded
	res.ProjectBytesDownloaded = pp.bytesDownloaded
	res.ProjectConflicts = pp.conflicts
	res.BundleFailed = append(res.BundleFailed, pp.failed...)
	res.MissingBlob = append(res.MissingBlob, pp.missingBlob...)
	sp, serr := pullSessions(ctx, client, inv, dryRun, skipSessions)
	if serr != nil && len(sp.failed) == 0 {
		sp.failed = append(sp.failed, serr.Error())
	}
	res.Sessions = sp.sessions
	res.SessionBlobsDownloaded = sp.filesDownloaded
	res.SessionBytesDownloaded = sp.bytesDownloaded
	res.BundleFailed = append(res.BundleFailed, sp.failed...)
	res.MissingBlob = append(res.MissingBlob, sp.missingBlob...)
	return res, nil
}

type StorageStatus struct {
	UsedBytes      int64   `json:"usedBytes"`
	TotalBytes     int64   `json:"totalBytes"`
	BaseBytes      int64   `json:"baseBytes"`
	PurchasedBytes int64   `json:"purchasedBytes"`
	NextExpiresAt  *string `json:"nextExpiresAt,omitempty"`
}

type StatusResult struct {
	Storage             *StorageStatus `json:"storage,omitempty"`
	LocalProjects       int            `json:"localProjects,omitempty"`
	RemoteProjects      int            `json:"remoteProjects,omitempty"`
	LocalSessions       int            `json:"localSessions,omitempty"`
	RemoteSessions      int            `json:"remoteSessions,omitempty"`
	LocalAssets         int            `json:"localAssets"`
	LocalBytes          int64          `json:"localBytes"`
	RemoteManifest      bool           `json:"remoteManifest"`
	RemoteUpdatedAt     string         `json:"remoteUpdatedAt,omitempty"`
	RemoteAssets        int            `json:"remoteAssets"`
	RemoteBlobs         int            `json:"remoteBlobs"`
	MissingUpload       int            `json:"missingUpload"`
	MissingUploadBytes  int64          `json:"missingUploadBytes"`
	MissingDownload     int            `json:"missingDownload"`
	MissingDownloadSize int64          `json:"missingDownloadBytes"`
}

// StorageStatus reads the account's cloud storage quota/usage (optional; an
// older server without the endpoint leaves it nil).
func (c *Client) StorageStatus(ctx context.Context) (*StorageStatus, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/storage/status", nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiErr(resp, data)
	}
	var env struct {
		Storage *StorageStatus `json:"storage"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	return env.Storage, nil
}

func Status(ctx context.Context, store *assets.Store, client *Client) (StatusResult, error) {
	local, err := store.ListAll()
	if err != nil {
		return StatusResult{}, err
	}
	inv, err := client.Inventory(ctx)
	if err != nil {
		return StatusResult{}, err
	}
	remote, found, err := client.GetManifest(ctx)
	if err != nil {
		return StatusResult{}, err
	}
	res := StatusResult{LocalAssets: len(local), RemoteManifest: found, RemoteBlobs: len(inv)}
	if st, serr := client.StorageStatus(ctx); serr == nil {
		res.Storage = st
	}
	res.LocalProjects = countLocalProjects()
	res.LocalSessions = countLocalSessions()
	if objs, oerr := client.ListObjects(ctx, "project"); oerr == nil {
		res.RemoteProjects = len(objs)
	}
	if objs, oerr := client.ListObjects(ctx, "session"); oerr == nil {
		res.RemoteSessions = len(objs)
	}
	localSHAs := map[string]bool{}
	for _, a := range local {
		res.LocalBytes += a.Size
		sha := normSHA(a)
		if sha != "" {
			localSHAs[sha] = true
			if _, ok := inv[sha]; !ok {
				res.MissingUpload++
				res.MissingUploadBytes += a.Size
			}
		}
	}
	if found && remote != nil {
		res.RemoteUpdatedAt = remote.UpdatedAt
		res.RemoteAssets = len(remote.Assets)
		seen := map[string]bool{}
		for _, e := range remote.Assets {
			sha := normSHA(e.Asset)
			if sha == "" || seen[sha] {
				continue
			}
			seen[sha] = true
			if localSHAs[sha] {
				continue
			}
			res.MissingDownload++
			res.MissingDownloadSize += e.Size
		}
	}
	return res, nil
}

// Ensure os import is used on platforms where OpenBlob returns *os.File.
var _ = os.ErrNotExist
