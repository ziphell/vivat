package mcp

import (
	"context"
	"net/url"
	"os"
	"path"
	"runtime"
	"strings"
)

// Remote MCP (Streamable HTTP) requests come from agents that cannot read the
// daemon's filesystem. Tool arguments stay JSON text only: when such a caller
// passes a local file path that does not exist on the server, the tool answers
// upload_required with a one-time upload URL + shell hint (curl), and the agent
// uploads the file itself before calling again with asset:<id>. No base64 or
// binary payload ever travels through MCP.

type remoteCtxKey struct{}
type uploadHintCtxKey struct{}
type baseURLCtxKey struct{}

// UploadHintOptions describes one requested upload target.
type UploadHintOptions struct {
	Kind      string // asset | project | attachment
	ProjectID string // project name or id (kind=project)
	Filename  string // suggested filename (for the curl hint)
}

// UploadHintFunc mints a one-time upload hint (implemented by the HTTP server
// that owns the upload endpoint; nil outside the remote MCP endpoint).
type UploadHintFunc func(ctx context.Context, opts UploadHintOptions) (map[string]any, error)

// WithRemote marks the request as a remote MCP request (no local filesystem).
func WithRemote(ctx context.Context) context.Context {
	return context.WithValue(ctx, remoteCtxKey{}, true)
}

// IsRemote reports whether the tool call arrived over the remote transport.
func IsRemote(ctx context.Context) bool {
	v, _ := ctx.Value(remoteCtxKey{}).(bool)
	return v
}

// WithUploadHint binds the upload-hint minter for this request.
func WithUploadHint(ctx context.Context, fn UploadHintFunc) context.Context {
	return context.WithValue(ctx, uploadHintCtxKey{}, fn)
}

// WithBaseURL records the HTTP base URL the remote request arrived on.
func WithBaseURL(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, baseURLCtxKey{}, base)
}

// BaseURL returns the recorded HTTP base URL ("" for stdio).
func BaseURL(ctx context.Context) string {
	v, _ := ctx.Value(baseURLCtxKey{}).(string)
	return v
}

func requestUploadHint(ctx context.Context, kind, projectID, filename string) (map[string]any, bool) {
	fn, _ := ctx.Value(uploadHintCtxKey{}).(UploadHintFunc)
	if fn == nil {
		return nil, false
	}
	if strings.TrimSpace(kind) == "" {
		kind = "asset"
	}
	hint, err := fn(ctx, UploadHintOptions{Kind: kind, ProjectID: projectID, Filename: filename})
	if err != nil || hint == nil {
		return nil, false
	}
	return hint, true
}

// UploadRequiredFields builds the upload_required fields map (without the
// format wrapper) so handlers that build their own payload envelopes can merge
// it. ok=false when not remote / no minter available.
func UploadRequiredFields(ctx context.Context, kind, projectID, filename, message string) (map[string]any, bool) {
	if !IsRemote(ctx) {
		return nil, false
	}
	hint, ok := requestUploadHint(ctx, kind, projectID, filename)
	if !ok {
		return nil, false
	}
	if strings.TrimSpace(message) == "" {
		message = "local file paths cannot be read by the remote server: upload the file first, then call again with asset:<id>"
	}
	next := "run the hint command with your own local file (the URL is one-time), then call this tool again with the returned asset:<id>"
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "asset":
		next = "run the hint command with your own local file (the URL is one-time); the upload is already a library asset — use the returned asset:<id> with any tool that takes media references (no need to repeat this call with a path)"
	case "project":
		next = "run the hint command with your own local file (the URL is one-time); the upload is already imported into the project as media — use the returned asset:<id> directly (no need to repeat this call)"
	}
	return map[string]any{
		"ok":      false,
		"error":   "upload_required",
		"message": message,
		"upload":  hint,
		"next":    next,
	}, true
}

// uploadRequiredPayload builds the structured upload_required answer carrying
// the one-time upload hint. ok=false when not remote / no minter available.
func uploadRequiredPayload(ctx context.Context, kind, projectID, filename, message string) (string, bool) {
	fields, ok := UploadRequiredFields(ctx, kind, projectID, filename, message)
	if !ok {
		return "", false
	}
	return jsonPayload("vivat.mcp-upload-required@1", fields), true
}

// RemotePathMissing reports whether path is a local-looking path passed by a
// remote caller that does not exist on the server. Handles (asset:/timeline:/
// URL/data:) and server-local NAS paths are never flagged.
func RemotePathMissing(ctx context.Context, path string) bool {
	if !IsRemote(ctx) {
		return false
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	lower := strings.ToLower(path)
	if strings.HasPrefix(lower, "asset:") || strings.HasPrefix(lower, "data:") || strings.Contains(lower, "://") {
		return false
	}
	// Handles / virtual refs contain a colon (asset:, timeline:, session:, …)
	// except Windows drive paths (C:\...).
	if strings.Contains(path, ":") && !(len(path) >= 2 && path[1] == ':') {
		return false
	}
	_, err := os.Stat(path)
	return err != nil
}

// remotePathProblem returns an upload_required payload when ctx is a remote
// request and path is a local-looking path that does not exist on the server.
func remotePathProblem(ctx context.Context, kind, projectID, p string) (string, bool) {
	if !RemotePathMissing(ctx, p) {
		return "", false
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "asset"
	}
	return uploadRequiredPayload(ctx, kind, projectID, remoteBaseName(p), "")
}

// remoteBaseName is path.Base for both slash styles, so a client path like
// C:\Users\me\clip.mp4 yields "clip.mp4" on any server OS.
func remoteBaseName(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	if base := path.Base(p); base != "." && base != "/" {
		return base
	}
	return ""
}

// RemoteForeignPath reports whether p looks like a client-local Windows/UNC
// path (drive letter or backslash) rather than a path on the server. On a
// Windows server such paths are ordinary server paths, so nothing is foreign.
func RemoteForeignPath(p string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.Contains(p, `\`)
}

// RewriteRemoteURL rewrites a loopback URL (e.g. a timeline preview link) to
// the base URL the remote request arrived on, keeping path and query. Outside
// the HTTP endpoint (BaseURL empty) raw is returned unchanged.
func RewriteRemoteURL(ctx context.Context, raw string) string {
	base := strings.TrimRight(strings.TrimSpace(BaseURL(ctx)), "/")
	if base == "" || strings.TrimSpace(raw) == "" {
		return raw
	}
	b, berr := url.Parse(base)
	if berr != nil || b.Host == "" {
		return raw
	}
	u, uerr := url.Parse(raw)
	if uerr != nil {
		return raw
	}
	u.Scheme = b.Scheme
	u.Host = b.Host
	return u.String()
}

// FirstRemotePathIn returns the first path in list that triggers
// upload_required, if any.
func FirstRemotePathIn(ctx context.Context, kind, projectID string, paths []string) (string, bool) {
	for _, p := range paths {
		if payload, ok := remotePathProblem(ctx, kind, projectID, p); ok {
			return payload, true
		}
	}
	return "", false
}
