package server

import (
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/vivat-ai/vivat/internal/proc"
)

// handleMCPInfo answers GET /api/mcp/info with what a client needs to configure
// the Streamable HTTP MCP endpoint: the URL reachable for this request, the
// daemon bearer token (when token auth is on), a ready Authorization header
// value and a URL carrying ?token= for clients that cannot set headers.
//
// The route is authenticated like every /api route; a password session sees the
// same daemon token that a bearer-token caller would use (single-user daemon).
func (s *Server) handleMCPInfo(w http.ResponseWriter, r *http.Request) {
	base := mcpInfoBaseURL(r)
	endpoint := base + "/mcp"
	token := s.token
	authHeader := ""
	urlWithToken := endpoint
	if token != "" {
		authHeader = "Bearer " + token
		urlWithToken = endpoint + "?token=" + url.QueryEscape(token)
	}
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		exe = "vivat"
	}
	stdioArgs := []string{"mcp"}
	if strings.TrimSpace(s.surface) != "" {
		stdioArgs = append(stdioArgs, "--surface", s.surface)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"url":              endpoint,
		"urlWithToken":     urlWithToken,
		"token":            token,
		"tokenAuth":        token != "",
		"authHeader":       authHeader,
		"passwordRequired": s.passwordHash != "",
		"surface":          s.surface,
		"assetDownload": map[string]any{
			"urlTemplate": base + "/api/assets/{asset_id}/blob",
			"auth":        "Authorization: Bearer <token>",
			"note":        "GET an asset's bytes (HTTP Range supported) with the daemon token; tools that output scratch files need save=true to become assets",
		},
		"stdio": map[string]any{
			"command":     exe,
			"args":        stdioArgs,
			"inContainer": proc.InContainer(),
		},
	})
}

// mcpInfoBaseURL is the externally reachable base URL of the daemon for this
// request (honours a reverse proxy's X-Forwarded-Proto).
func mcpInfoBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
