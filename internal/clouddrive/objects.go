package clouddrive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ObjectSummary is one per-object manifest listing entry.
type ObjectSummary struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
	UpdatedAt string `json:"updatedAt"`
}

// RemoteObject is a fetched object manifest payload + its CAS sha.
type RemoteObject struct {
	Payload []byte
	SHA     string
}

// ListObjects returns the account's stored object manifests for a kind
// (project | session).
func (c *Client) ListObjects(ctx context.Context, kind string) ([]ObjectSummary, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/objects?kind="+url.QueryEscape(kind), nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiErr(resp, data)
	}
	var env struct {
		Data []ObjectSummary `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("decode sync objects: %w", err)
	}
	return env.Data, nil
}

// GetObject fetches one object manifest; found=false on 404.
func (c *Client) GetObject(ctx context.Context, kind, id string) (*RemoteObject, bool, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/objects/"+url.PathEscape(kind)+"/"+url.PathEscape(id), nil, "")
	if err != nil {
		return nil, false, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false, apiErr(resp, data)
	}
	return &RemoteObject{Payload: data, SHA: strings.TrimSpace(resp.Header.Get("x-cloud-sha"))}, true, nil
}

// PutObjectCAS writes one object manifest with optimistic concurrency:
// createOnly → If-None-Match: *; expectedSha non-empty → If-Match: expectedSha.
// Returns conflict=true (no error) on 409 so the caller can re-fetch, merge and retry.
func (c *Client) PutObjectCAS(ctx context.Context, kind, id string, payload []byte, expectedSha string, createOnly bool) (newSha string, conflict bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut,
		c.BaseURL+"/v1/cloud/objects/"+url.PathEscape(kind)+"/"+url.PathEscape(id), bytes.NewReader(payload))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	req.Header.Set("content-type", "application/json")
	if createOnly {
		req.Header.Set("If-None-Match", "*")
	} else if strings.TrimSpace(expectedSha) != "" {
		req.Header.Set("If-Match", expectedSha)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if isSyncConflict(resp, data) {
		return "", true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, apiErr(resp, data)
	}
	var out struct {
		SHA256 string `json:"sha256"`
	}
	_ = json.Unmarshal(data, &out)
	return out.SHA256, false, nil
}
