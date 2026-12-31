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

type Tombstone struct {
	Kind       string `json:"kind"`
	ObjectID   string `json:"objectId"`
	Path       string `json:"path,omitempty"`
	BaseSHA    string `json:"baseSha"`
	DeletedAt  string `json:"deletedAt"`
	PurgeAfter string `json:"purgeAfter"`
}

type TrashItem struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	ObjectID   string `json:"objectId"`
	Path       string `json:"path,omitempty"`
	BaseSHA    string `json:"baseSha"`
	DeletedAt  string `json:"deletedAt"`
	PurgeAfter string `json:"purgeAfter"`
	DeviceID   string `json:"deviceId"`
	Reason     string `json:"reason"`
}

// ListTombstones lists active cloud tombstones (deleted assets/projects/sessions).
func (c *Client) ListTombstones(ctx context.Context) ([]Tombstone, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/tombstones", nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiErr(resp, data)
	}
	var env struct {
		Data []Tombstone `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

func (c *Client) ListTrash(ctx context.Context) ([]TrashItem, error) {
	resp, data, err := c.doJSON(ctx, http.MethodGet, "/v1/cloud/trash", nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiErr(resp, data)
	}
	var env struct {
		Data []TrashItem `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

func (c *Client) RestoreTrash(ctx context.Context, trashID string) error {
	resp, data, err := c.doJSON(ctx, http.MethodPost, "/v1/cloud/trash/"+url.PathEscape(trashID)+"/restore", nil, "application/json")
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apiErr(resp, data)
	}
	return nil
}

func (c *Client) PurgeTrash(ctx context.Context, trashID string) error {
	resp, data, err := c.doJSON(ctx, http.MethodDelete, "/v1/cloud/trash/"+url.PathEscape(trashID), nil, "")
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apiErr(resp, data)
	}
	return nil
}

type deleteOutcome struct {
	TrashID    string
	PurgeAfter string
	Conflict   bool
}

func (c *Client) conditionalDelete(ctx context.Context, path, expectedSha, deviceID, reason string) (deleteOutcome, error) {
	if strings.TrimSpace(deviceID) == "" {
		deviceID = c.DeviceID
	}
	body, _ := json.Marshal(map[string]any{"deviceId": deviceID, "reason": reason})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return deleteOutcome{}, err
	}
	req.Header.Set("authorization", "Bearer "+c.APIKey)
	req.Header.Set("content-type", "application/json")
	req.Header.Set("If-Match", expectedSha)
	if deviceID != "" {
		req.Header.Set("X-Cloud-Device", deviceID)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return deleteOutcome{}, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusConflict {
		if strings.Contains(string(data), "cloud_conflict") {
			return deleteOutcome{Conflict: true}, nil
		}
		return deleteOutcome{}, apiErr(resp, data)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return deleteOutcome{}, apiErr(resp, data)
	}
	var out struct {
		TrashID    string `json:"trashId"`
		PurgeAfter string `json:"purgeAfter"`
	}
	_ = json.Unmarshal(data, &out)
	return deleteOutcome{TrashID: out.TrashID, PurgeAfter: out.PurgeAfter}, nil
}

// RemoveProject soft-deletes a project bundle (CAS on its current sha).
func (c *Client) RemoveProject(ctx context.Context, projectID, deviceID, reason string) (trashID, purgeAfter string, conflict bool, err error) {
	obj, found, gerr := c.GetObject(ctx, "project", projectID)
	if gerr != nil {
		return "", "", false, gerr
	}
	if !found || obj == nil {
		return "", "", false, fmt.Errorf("project %q is not on the cloud", projectID)
	}
	out, derr := c.conditionalDelete(ctx, "/v1/cloud/objects/project/"+url.PathEscape(projectID), obj.SHA, deviceID, reason)
	return out.TrashID, out.PurgeAfter, out.Conflict, derr
}

// RemoveProjectFile soft-deletes one file entry from a project bundle (CAS on
// the project manifest sha). Returns the trash id and purge time.
func (c *Client) RemoveProjectFile(ctx context.Context, projectID, filePath, deviceID, reason string) (trashID, purgeAfter string, conflict bool, err error) {
	obj, found, gerr := c.GetObject(ctx, "project", projectID)
	if gerr != nil {
		return "", "", false, gerr
	}
	if !found || obj == nil {
		return "", "", false, fmt.Errorf("project %q is not on the cloud", projectID)
	}
	path := "/v1/cloud/projects/" + url.PathEscape(projectID) + "/files?path=" + url.QueryEscape(filePath)
	out, derr := c.conditionalDelete(ctx, path, obj.SHA, deviceID, reason)
	return out.TrashID, out.PurgeAfter, out.Conflict, derr
}

// GetProject fetches a remote project bundle and its manifest sha.
func (c *Client) GetProject(ctx context.Context, projectID string) (*ProjectBundle, string, bool, error) {
	obj, found, err := c.GetObject(ctx, "project", projectID)
	if err != nil || !found || obj == nil {
		return nil, "", found, err
	}
	var b ProjectBundle
	if jerr := json.Unmarshal(obj.Payload, &b); jerr != nil {
		return nil, "", false, fmt.Errorf("invalid project manifest: %w", jerr)
	}
	return &b, obj.SHA, true, nil
}

// RemoveAsset soft-deletes one asset entry from the assets manifest (CAS on the
// manifest sha).
func (c *Client) RemoveAsset(ctx context.Context, assetID, deviceID, reason string) (trashID, purgeAfter string, conflict bool, err error) {
	m, sha, found, gerr := c.GetManifestWithSha(ctx)
	if gerr != nil {
		return "", "", false, gerr
	}
	if !found || m == nil {
		return "", "", false, fmt.Errorf("assets manifest not found on the cloud")
	}
	exists := false
	for _, a := range m.Assets {
		if a.ID == assetID {
			exists = true
			break
		}
	}
	if !exists {
		return "", "", false, fmt.Errorf("asset %q is not in the cloud manifest", assetID)
	}
	out, derr := c.conditionalDelete(ctx, "/v1/cloud/assets/"+url.PathEscape(assetID), sha, deviceID, reason)
	return out.TrashID, out.PurgeAfter, out.Conflict, derr
}

// RemoveSession soft-deletes one session from the cloud session index (CAS on
// the index object sha).
func (c *Client) RemoveSession(ctx context.Context, sessionID, deviceID, reason string) (trashID, purgeAfter string, conflict bool, err error) {
	obj, found, gerr := c.GetObject(ctx, "session", sessionIndexObjectID)
	if gerr != nil {
		return "", "", false, gerr
	}
	if !found || obj == nil {
		return "", "", false, fmt.Errorf("session index not found on the cloud")
	}
	var idx SessionIndex
	if jerr := json.Unmarshal(obj.Payload, &idx); jerr != nil {
		return "", "", false, fmt.Errorf("invalid session index: %w", jerr)
	}
	exists := false
	for _, e := range idx.Sessions {
		if e.ID == sessionID {
			exists = true
			break
		}
	}
	if !exists {
		return "", "", false, fmt.Errorf("session %q is not in the cloud index", sessionID)
	}
	out, derr := c.conditionalDelete(ctx, "/v1/cloud/sessions/"+url.PathEscape(sessionID), obj.SHA, deviceID, reason)
	return out.TrashID, out.PurgeAfter, out.Conflict, derr
}
