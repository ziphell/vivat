package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/protocol"
)

// dashscopeTempUpload implements Alibaba Model Studio's free temporary storage
// ("上传本地文件获取临时URL"):
//
//  1. GET {base}/api/v1/uploads?action=getPolicy&model=<model> with the
//     provider's Bearer key → an OSS upload policy;
//  2. multipart POST to upload_host (policy fields + file) → oss://<key>.
//
// The returned oss:// URL is what the inference request carries (with the
// header X-DashScope-OssResourceResolve: enable, declared by the manifests).
// Files are bound to the account and to the model (hence perModel + the model
// in the cache key) and expire after 48 hours (the manifest declares ttl 48h).
func (h *Host) dashscopeTempUpload(ctx context.Context, p Provider, request protocol.GenerationRequest, item protocol.MediaReference) (string, error) {
	model := strings.TrimSpace(request.Model)
	if model == "" {
		return "", errors.New("dashscope temporary upload needs the model name (request.model is empty)")
	}
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if base == "" {
		return "", errors.New("dashscope temporary upload needs a base URL")
	}
	policyURL := base + "/api/v1/uploads?action=getPolicy&model=" + url.QueryEscape(model)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, policyURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(p.APIKey))
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("dashscope upload policy: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("dashscope upload policy: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var policy struct {
		Data struct {
			UploadDir       string `json:"upload_dir"`
			UploadHost      string `json:"upload_host"`
			OSSAccessKeyID  string `json:"oss_access_key_id"`
			Signature       string `json:"signature"`
			Policy          string `json:"policy"`
			ObjectACL       string `json:"x_oss_object_acl"`
			ForbidOverwrite string `json:"x_oss_forbid_overwrite"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &policy); err != nil {
		return "", fmt.Errorf("dashscope upload policy: %w", err)
	}
	d := policy.Data
	if strings.TrimSpace(d.UploadHost) == "" || strings.TrimSpace(d.UploadDir) == "" {
		return "", errors.New("dashscope upload policy: missing upload_host/upload_dir")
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
	key := strings.TrimRight(strings.TrimSpace(d.UploadDir), "/") + "/" + fileName

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range [][2]string{
		{"OSSAccessKeyId", d.OSSAccessKeyID},
		{"Signature", d.Signature},
		{"policy", d.Policy},
		{"x-oss-object-acl", d.ObjectACL},
		{"x-oss-forbid-overwrite", d.ForbidOverwrite},
		{"key", key},
		{"success_action_status", "200"},
	} {
		if err := w.WriteField(f[0], f[1]); err != nil {
			return "", err
		}
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, fileName))
	header.Set("Content-Type", mimeType)
	part, err := w.CreatePart(header)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}

	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(d.UploadHost), &buf)
	if err != nil {
		return "", err
	}
	upReq.Header.Set("Content-Type", w.FormDataContentType())
	upResp, err := h.Client.Do(upReq)
	if err != nil {
		return "", fmt.Errorf("dashscope oss upload: %w", err)
	}
	defer upResp.Body.Close()
	upBody, _ := io.ReadAll(io.LimitReader(upResp.Body, 1<<20))
	if upResp.StatusCode < 200 || upResp.StatusCode >= 300 {
		return "", fmt.Errorf("dashscope oss upload: HTTP %d: %s", upResp.StatusCode, strings.TrimSpace(string(upBody)))
	}
	return "oss://" + key, nil
}
