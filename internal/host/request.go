package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/vivat-ai/vivat/internal/protocol"
)

// apiVersionPrefixes lists API root/version prefixes a request path may start
// with or an upstream base URL may end with. More specific prefixes must come
// before their shorter suffixes so the longest match wins.
var apiVersionPrefixes = []string{
	"/api/plan/v3", "/api/v3", "/api/v2", "/api/v1", "/api/tools",
	"/v1beta", "/v1", "/v2", "/v3", "/v4",
}

// unversionedOpenAPIRoots are OpenAI-style resource paths that live under
// /v1 when neither the base URL nor the request path specifies a version.
var unversionedOpenAPIRoots = []string{
	"/chat/completions", "/completions", "/responses",
	"/images/generations", "/images/edits", "/images/variations",
	"/audio/speech", "/audio/transcriptions", "/audio/translations",
	"/embeddings", "/models", "/moderations",
	"/files", "/batches", "/fine_tuning", "/realtime",
	"/assistants", "/threads", "/vector_stores",
}

// apiURL joins a base URL and a request path. Rules:
//
//   - a root-relative path is resolved against the base origin; the base URL
//     may be a bare host or carry a path prefix (/api, /api/paas, /api/v1,
//     /gateway);
//   - a base path already present at the start of the path is not duplicated,
//     and a trailing base segment matching the path's first segment is merged
//     (https://host/api/v1 + /v1/chat/completions -> https://host/api/v1/chat/completions);
//   - when both carry an API root/version prefix, matching roots merge; a
//     conflicting request root replaces the base's trailing version prefix
//     while keeping any custom prefix before it;
//   - a base path that is only an API version root is replaced by the path's
//     own root;
//   - otherwise the base path is treated as a prefix and the path is appended.
//     For unversioned OpenAI-style paths (e.g. /chat/completions) an implicit
//     /v1 is inserted when no version is present anywhere.
func apiURL(baseURL, path string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	requestPath := strings.TrimSpace(path)
	if requestPath == "" {
		return base
	}
	if strings.HasPrefix(requestPath, "http://") || strings.HasPrefix(requestPath, "https://") {
		return requestPath
	}
	if !strings.HasPrefix(requestPath, "/") {
		requestPath = "/" + requestPath
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return base + requestPath
	}
	origin := parsed.Scheme + "://" + parsed.Host
	basePath := strings.TrimRight(parsed.Path, "/")
	requestFilePath, requestSuffix := splitPathSuffix(requestPath)
	requestPrefix := requestAPIVersionPrefix(requestFilePath)
	if basePath == "" {
		if requestPrefix != "" || !needsImplicitV1(requestFilePath) {
			return origin + requestPath
		}
		return origin + "/v1" + requestPath
	}
	if requestFilePath == basePath || strings.HasPrefix(requestFilePath, basePath+"/") {
		return origin + requestPath
	}
	if lastSeg := basePath[strings.LastIndex(basePath, "/")+1:]; lastSeg != "" {
		if requestFilePath == "/"+lastSeg || strings.HasPrefix(requestFilePath, "/"+lastSeg+"/") {
			parent := strings.TrimSuffix(basePath, "/"+lastSeg)
			return origin + parent + requestPath
		}
	}
	basePrefix := baseAPIVersionPrefix(basePath)
	switch {
	case basePrefix != "" && requestPrefix != "":
		if basePrefix == requestPrefix {
			return origin + basePath + requestFilePath[len(requestPrefix):] + requestSuffix
		}
		return origin + basePath[:len(basePath)-len(basePrefix)] + requestPath
	case basePrefix != "" && basePrefix == basePath && requestPrefix != "":
		return origin + requestPath
	case requestPrefix == "" && basePrefix == "" && needsImplicitV1(requestFilePath):
		return origin + basePath + "/v1" + requestPath
	default:
		return origin + basePath + requestPath
	}
}

func requestAPIVersionPrefix(value string) string {
	lower := strings.ToLower(value)
	for _, prefix := range apiVersionPrefixes {
		if lower == prefix || strings.HasPrefix(lower, prefix+"/") || strings.HasPrefix(lower, prefix+"?") || strings.HasPrefix(lower, prefix+"#") {
			return prefix
		}
	}
	if lower == "/api" || strings.HasPrefix(lower, "/api/") || strings.HasPrefix(lower, "/api?") || strings.HasPrefix(lower, "/api#") {
		return "/api"
	}
	return ""
}

func baseAPIVersionPrefix(value string) string {
	lower := strings.ToLower(strings.TrimRight(value, "/"))
	for _, prefix := range apiVersionPrefixes {
		if lower == prefix || strings.HasSuffix(lower, prefix) {
			return prefix
		}
	}
	return ""
}

func needsImplicitV1(path string) bool {
	lower := strings.ToLower(path)
	for _, root := range unversionedOpenAPIRoots {
		if lower == root || strings.HasPrefix(lower, root+"/") || strings.HasPrefix(lower, root+"?") || strings.HasPrefix(lower, root+"#") {
			return true
		}
	}
	return false
}

func splitPathSuffix(raw string) (string, string) {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		return raw[:i], raw[i:]
	}
	return raw, ""
}

func appendProtocolQuery(rawURL string, values map[string][]string) (string, error) {
	if len(values) == 0 {
		return rawURL, nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	for key, items := range values {
		for _, item := range items {
			query.Add(key, item)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// ResolveRequestURL builds the full request URL for a spec (used by dry-run plans).
func ResolveRequestURL(baseURL string, spec protocol.RequestSpec) (string, error) {
	return requestURL(baseURL, spec)
}

func requestURL(baseURL string, spec protocol.RequestSpec) (string, error) {
	if !spec.OriginPath {
		return appendProtocolQuery(apiURL(baseURL, spec.Path), spec.Query)
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", errors.New("protocol root-path request has an invalid base URL")
	}
	requestPath, err := url.Parse(spec.Path)
	if err != nil || !strings.HasPrefix(requestPath.Path, "/") {
		return "", errors.New("protocol root-path request must use an absolute path")
	}
	base.Path = requestPath.Path
	base.RawPath = requestPath.RawPath
	base.RawQuery = requestPath.RawQuery
	base.Fragment = ""
	return appendProtocolQuery(base.String(), spec.Query)
}

func credential(p Provider, field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "secretkey", "secret_key", "secret":
		return strings.TrimSpace(p.SecretKey)
	default:
		return strings.TrimSpace(p.APIKey)
	}
}

// applyAuth applies the manifest-declared auth scheme. Signing schemes that
// require vendor SDKs (volcengine-v4, aws-sigv4, tc3) are not supported yet.
func applyAuth(req *http.Request, p Provider, auth protocol.ManifestAuth) error {
	typeName := strings.ToLower(strings.TrimSpace(auth.Type))
	if typeName == "" || typeName == "none" {
		if typeName == "" && p.APIKey != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+p.APIKey)
		}
		return nil
	}
	cred := credential(p, auth.Field)
	switch typeName {
	case "bearer":
		header := strings.TrimSpace(auth.Header)
		if header == "" {
			header = "Authorization"
		}
		prefix := auth.Prefix
		if prefix == "" {
			prefix = "Bearer "
		}
		req.Header.Set(header, prefix+cred)
	case "header", "api-key", "apikey":
		header := strings.TrimSpace(auth.Header)
		if header == "" {
			return errors.New("header auth requires a header name")
		}
		req.Header.Set(header, auth.Prefix+cred)
	case "query":
		name := strings.TrimSpace(auth.Query)
		if name == "" {
			name = strings.TrimSpace(auth.Field)
		}
		if name == "" {
			return errors.New("query auth requires a parameter name")
		}
		q := req.URL.Query()
		q.Set(name, auth.Prefix+cred)
		req.URL.RawQuery = q.Encode()
	case "basic":
		username := auth.Username
		if username == "" {
			username = cred
		}
		req.SetBasicAuth(username, credential(p, auth.SecretField))
	case "anthropic":
		header := strings.TrimSpace(auth.Header)
		if header == "" {
			header = "x-api-key"
		}
		req.Header.Set(header, cred)
		if req.Header.Get("anthropic-version") == "" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
	case "google-api-key", "gemini":
		header := strings.TrimSpace(auth.Header)
		if header == "" {
			header = "x-goog-api-key"
		}
		req.Header.Set(header, cred)
	default:
		return fmt.Errorf("auth type %q is not supported yet", auth.Type)
	}
	return nil
}

func buildBody(ctx context.Context, h *Host, p Provider, spec protocol.RequestSpec) (io.Reader, string, error) {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(spec.ContentType, ";")[0]))
	if spec.Body == nil && len(spec.Files) == 0 {
		return nil, "", nil
	}
	switch contentType {
	case "", "application/json":
		data, err := json.Marshal(spec.Body)
		if err != nil {
			return nil, "", err
		}
		return bytes.NewReader(data), "application/json", nil
	case "application/x-www-form-urlencoded":
		values := url.Values{}
		for key, value := range bodyObject(spec.Body) {
			for _, item := range formValues(value) {
				values.Add(key, item)
			}
		}
		return strings.NewReader(values.Encode()), contentType, nil
	case "multipart/form-data":
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		obj := bodyObject(spec.Body)
		keys := make([]string, 0, len(obj))
		for key := range obj {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			for _, item := range formValues(obj[key]) {
				if err := writer.WriteField(key, item); err != nil {
					return nil, "", err
				}
			}
		}
		for _, file := range spec.Files {
			data, detectedMIME, err := mediaBytes(ctx, h, file.Reference)
			if err != nil {
				return nil, "", fmt.Errorf("read multipart file %s: %w", file.Name, err)
			}
			filename := safeProtocolFilename(file.Filename)
			mimeType := strings.TrimSpace(file.MIMEType)
			if mimeType == "" {
				mimeType = detectedMIME
			}
			if mimeType == "" {
				mimeType = "application/octet-stream"
			}
			header := make(textproto.MIMEHeader)
			header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, file.Name, filename))
			header.Set("Content-Type", mimeType)
			part, err := writer.CreatePart(header)
			if err != nil {
				return nil, "", err
			}
			if _, err := part.Write(data); err != nil {
				return nil, "", err
			}
		}
		if err := writer.Close(); err != nil {
			return nil, "", err
		}
		return bytes.NewReader(body.Bytes()), writer.FormDataContentType(), nil
	case "application/octet-stream":
		switch value := spec.Body.(type) {
		case []byte:
			return bytes.NewReader(value), contentType, nil
		case string:
			if strings.HasPrefix(value, "data:") {
				mimeType, data, err := decodeDataURL(value)
				if err != nil {
					return nil, "", err
				}
				if mimeType == "" {
					mimeType = contentType
				}
				return bytes.NewReader(data), mimeType, nil
			}
			return strings.NewReader(value), contentType, nil
		default:
			return nil, "", errors.New("binary protocol body must be bytes or string")
		}
	default:
		return nil, "", fmt.Errorf("protocol content type %q is not supported", spec.ContentType)
	}
}

func bodyObject(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func formValues(value any) []string {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, formValues(item)...)
		}
		return out
	case string:
		return []string{typed}
	case bool:
		return []string{strconv.FormatBool(typed)}
	case float64:
		return []string{strconv.FormatFloat(typed, 'f', -1, 64)}
	case int:
		return []string{strconv.Itoa(typed)}
	case int64:
		return []string{strconv.FormatInt(typed, 10)}
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return nil
		}
		return []string{string(data)}
	}
}

func safeProtocolFilename(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.LastIndexAny(value, `/\`); index >= 0 {
		value = value[index+1:]
	}
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '"' {
			return -1
		}
		return r
	}, value)
	if value == "" {
		return "upload.bin"
	}
	return value
}

// mediaBytes resolves a media reference to raw bytes: data URLs are decoded
// inline, http(s) URLs are fetched, and file paths are read from disk.
func mediaBytes(ctx context.Context, h *Host, ref protocol.MediaReference) ([]byte, string, error) {
	value := strings.TrimSpace(ref.DataURL)
	if value == "" {
		value = strings.TrimSpace(ref.URL)
	}
	if value == "" {
		return nil, "", errors.New("media reference has neither url nor dataUrl")
	}
	if strings.HasPrefix(value, "data:") {
		mimeType, data, err := decodeDataURL(value)
		if err != nil {
			return nil, "", err
		}
		if mimeType == "" {
			mimeType = ref.MIMEType
		}
		if mimeType == "" {
			mimeType = http.DetectContentType(data)
		}
		return data, mimeType, nil
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, value, nil)
		if err != nil {
			return nil, "", err
		}
		resp, err := h.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, "", fmt.Errorf("fetch media %s: HTTP %d", maskURL(value), resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
		if err != nil {
			return nil, "", err
		}
		mimeType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		if mimeType == "" || mimeType == "application/octet-stream" {
			if detected := http.DetectContentType(data); detected != "" {
				mimeType = detected
			}
		}
		return data, mimeType, nil
	}
	return nil, "", fmt.Errorf("unsupported media reference %q", maskURL(value))
}

func decodeDataURL(value string) (string, []byte, error) {
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(strings.ToLower(header), ";base64") {
		return "", nil, errors.New("invalid data URL")
	}
	mimeType := strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
	data, err := base64.StdEncoding.DecodeString(encoded)
	return mimeType, data, err
}

func dataURL(mimeType string, data []byte) string {
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// maskURL strips query strings (which carry signatures) from a URL for logs/errors.
func maskURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if parsed.RawQuery != "" {
		parsed.RawQuery = "…"
	}
	return parsed.String()
}

// dataURLMime returns the mime type embedded in a data URL, if any.
func dataURLMime(value string) string {
	header, _, ok := strings.Cut(value, ",")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64")
}

var _ = mime.TypeByExtension
