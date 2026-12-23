package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/vivat-ai/vivat/internal/protocol"
)

// mediakitUpload uploads one media file to Volcengine AI MediaKit's local
// upload flow (https://docs.volcengine.com/docs/6448/2536891), which is two
// requests:
//
//  1. POST {base}/api/v1/tools-sync/request-media-upload-url (Bearer MediaKit
//     API key, empty JSON body) → result.file_id, result.upload_url,
//     result.method (PUT) and result.upload_headers ([{key,value}]).
//  2. PUT result.upload_url with the raw bytes (no multipart) and every
//     returned upload header.
//
// The returned file_id (mediakit://…) is what MediaKit tools accept as their
// input URL (image_url / video_url).
func (h *Host) mediakitUpload(ctx context.Context, p Provider, item protocol.MediaReference) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		base = "https://mediakit.cn-beijing.volces.com"
	}
	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		return "", errors.New("mediakit upload needs an API key")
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

	// Step 1: request a presigned upload ticket.
	ticketReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/tools-sync/request-media-upload-url", strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	ticketReq.Header.Set("Authorization", "Bearer "+apiKey)
	ticketReq.Header.Set("Content-Type", "application/json")
	ticketResp, err := h.Client.Do(ticketReq)
	if err != nil {
		return "", fmt.Errorf("mediakit upload ticket: %w", err)
	}
	ticketBody, _ := io.ReadAll(io.LimitReader(ticketResp.Body, 1<<20))
	_ = ticketResp.Body.Close()
	if ticketResp.StatusCode < 200 || ticketResp.StatusCode >= 300 {
		return "", fmt.Errorf("mediakit upload ticket: HTTP %d: %s", ticketResp.StatusCode, strings.TrimSpace(string(ticketBody)))
	}
	var ticket struct {
		Success bool `json:"success"`
		Result  struct {
			FileID        string `json:"file_id"`
			Method        string `json:"method"`
			UploadURL     string `json:"upload_url"`
			UploadHeaders []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"upload_headers"`
		} `json:"result"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(ticketBody, &ticket); err != nil {
		return "", fmt.Errorf("mediakit upload ticket: %w", err)
	}
	uploadURL := strings.TrimSpace(ticket.Result.UploadURL)
	if !ticket.Success || uploadURL == "" {
		reason := strings.TrimSpace(string(ticketBody))
		if ticket.Error != nil {
			reason = firstNonEmpty(strings.TrimSpace(ticket.Error.Message), strings.TrimSpace(ticket.Error.Code), reason)
		}
		return "", fmt.Errorf("mediakit upload ticket failed: %s", reason)
	}
	fileID := strings.TrimSpace(ticket.Result.FileID)
	if fileID == "" {
		return "", errors.New("mediakit upload ticket: response has no result.file_id")
	}

	// Step 2: PUT the raw bytes to the presigned URL with the returned headers.
	method := strings.ToUpper(strings.TrimSpace(ticket.Result.Method))
	if method == "" {
		method = http.MethodPut
	}
	upReq, err := http.NewRequestWithContext(ctx, method, uploadURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	upReq.ContentLength = int64(len(data))
	for _, header := range ticket.Result.UploadHeaders {
		name := strings.TrimSpace(header.Key)
		if name == "" {
			continue
		}
		upReq.Header.Set(name, header.Value)
	}
	if upReq.Header.Get("Content-Type") == "" {
		upReq.Header.Set("Content-Type", mimeType)
	}
	upResp, err := h.Client.Do(upReq)
	if err != nil {
		return "", fmt.Errorf("mediakit upload put: %w", err)
	}
	upBody, _ := io.ReadAll(io.LimitReader(upResp.Body, 1<<20))
	_ = upResp.Body.Close()
	if upResp.StatusCode < 200 || upResp.StatusCode >= 300 {
		return "", fmt.Errorf("mediakit upload put: HTTP %d: %s", upResp.StatusCode, strings.TrimSpace(string(upBody)))
	}

	if !strings.HasPrefix(fileID, "mediakit://") {
		fileID = "mediakit://" + fileID
	}
	return fileID, nil
}
