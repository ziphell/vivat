package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// geminiFilesUpload uploads one media file through the Gemini Files API
// (https://ai.google.dev/gemini-api/docs/files) using the official resumable
// protocol, which is two requests:
//
//  1. POST {base}/upload/v1beta/files with X-Goog-Upload-Protocol: resumable,
//     X-Goog-Upload-Command: start and the size/type headers → the response
//     header X-Goog-Upload-URL is the session URL;
//  2. PUT that URL with X-Goog-Upload-Command: upload, finalize and
//     X-Goog-Upload-Offset: 0 plus the bytes → the JSON body carries
//     file.uri (https://generativelanguage.googleapis.com/v1beta/files/<id>).
//
// The returned file.uri is what a generateContent part references as
// fileData.fileUri. Files live 48 hours (manifest ttl 48h) and are cached per
// tenant by internal/uploadcache. Auth is the Google API key header
// (x-goog-api-key) — the Gemini Developer API, not Vertex.
func (h *Host) geminiFilesUpload(ctx context.Context, p Provider, request protocol.GenerationRequest, item protocol.MediaReference) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		return "", errors.New("gemini files upload needs an API key")
	}
	data, mimeType, err := mediaBytes(ctx, h, item)
	if err != nil {
		return "", err
	}
	if mimeType == "" {
		mimeType = item.MIMEType
	}
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	fileName := path.Base(strings.ReplaceAll(strings.TrimSpace(item.Name), "\\", "/"))
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "media"
	}
	if path.Ext(fileName) == "" {
		if ext := assets.ExtForMime(mimeType); ext != "" {
			fileName += ext
		}
	}

	// Step 1: start the resumable session.
	meta, _ := json.Marshal(map[string]any{"file": map[string]any{"display_name": fileName}})
	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/upload/v1beta/files", bytes.NewReader(meta))
	if err != nil {
		return "", err
	}
	startReq.Header.Set("x-goog-api-key", apiKey)
	startReq.Header.Set("X-Goog-Upload-Protocol", "resumable")
	startReq.Header.Set("X-Goog-Upload-Command", "start")
	startReq.Header.Set("X-Goog-Upload-Header-Content-Length", strconv.Itoa(len(data)))
	startReq.Header.Set("X-Goog-Upload-Header-Content-Type", mimeType)
	startReq.Header.Set("Content-Type", "application/json")
	startResp, err := h.Client.Do(startReq)
	if err != nil {
		return "", fmt.Errorf("gemini files start: %w", err)
	}
	startBody, _ := io.ReadAll(io.LimitReader(startResp.Body, 1<<20))
	_ = startResp.Body.Close()
	if startResp.StatusCode < 200 || startResp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini files start: HTTP %d: %s", startResp.StatusCode, strings.TrimSpace(string(startBody)))
	}
	uploadURL := strings.TrimSpace(startResp.Header.Get("X-Goog-Upload-URL"))
	if uploadURL == "" {
		return "", errors.New("gemini files start: response has no X-Goog-Upload-URL header")
	}

	// Step 2: upload the bytes and finalize (one shot; small enough for a single chunk).
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	upReq.ContentLength = int64(len(data))
	upReq.Header.Set("Content-Length", strconv.Itoa(len(data)))
	upReq.Header.Set("X-Goog-Upload-Offset", "0")
	upReq.Header.Set("X-Goog-Upload-Command", "upload, finalize")
	upReq.Header.Set("Content-Type", mimeType)
	upResp, err := h.Client.Do(upReq)
	if err != nil {
		return "", fmt.Errorf("gemini files upload: %w", err)
	}
	upBody, _ := io.ReadAll(io.LimitReader(upResp.Body, 4<<20))
	_ = upResp.Body.Close()
	if upResp.StatusCode < 200 || upResp.StatusCode >= 300 {
		return "", fmt.Errorf("gemini files upload: HTTP %d: %s", upResp.StatusCode, strings.TrimSpace(string(upBody)))
	}
	var file struct {
		File struct {
			Name  string `json:"name"`
			URI   string `json:"uri"`
			Mime  string `json:"mimeType"`
			State string `json:"state"`
		} `json:"file"`
	}
	if err := json.Unmarshal(upBody, &file); err != nil {
		return "", fmt.Errorf("gemini files upload: %w", err)
	}
	uri := strings.TrimSpace(file.File.URI)
	if uri == "" && strings.TrimSpace(file.File.Name) != "" {
		// Fall back to the documented URI shape when only the name is returned.
		uri = base + "/v1beta/" + strings.TrimPrefix(strings.TrimSpace(file.File.Name), "/")
	}
	if uri == "" {
		return "", errors.New("gemini files upload: response has neither file.uri nor file.name")
	}
	return uri, nil
}
