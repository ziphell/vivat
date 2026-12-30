package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Options configures the local daemon. The zero value keeps the historical
// behaviour (no auth), which is what in-process tests and embedders use; the
// `vivat serve` CLI always passes a Token.
type Options struct {
	// Token, when non-empty, protects every /api/* route except /api/health:
	// requests must present it as `Authorization: Bearer <token>`,
	// `X-Vivat-Token: <token>`, `?token=<token>` or the `vivat_token` cookie
	// (set by the WebUI after it reads the token from its own URL).
	Token string
	// Surface names a surface bound to this daemon ("" = unbound): every
	// /api/* read sees only the surface's tools/models and config writes are
	// refused when its policy disallows them.
	Surface string
	// AllowHosts lists extra Host values (besides loopback) the daemon answers —
	// exact hostnames/IPs, "*.example.com" suffix wildcards, or "*" for any host.
	// Needed when the daemon runs in a container or behind a reverse proxy
	// (the token guard still applies to every /api/* route except /api/health).
	AllowHosts []string
}

// TokenHeader and TokenCookie are the alternate places the daemon token may
// travel (the cookie lets <img>/<video> src loads authenticate).
const (
	TokenHeader = "X-Vivat-Token"
	TokenCookie = "vivat_token"
)

// TokenFileName is the token file inside VIVAT_HOME.
const TokenFileName = "serve-token"

// TokenPath returns the token file path for a VIVAT_HOME.
func TokenPath(home string) string { return filepath.Join(home, TokenFileName) }

// LoadOrCreateToken reads the daemon token from home, generating a 32-byte
// random token (file mode 0600) the first time.
func LoadOrCreateToken(home string) (string, error) {
	path := TokenPath(home)
	if data, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(data)); len(tok) >= 16 {
			return tok, nil
		}
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

// ReadToken returns the stored token, or "" when none exists.
func ReadToken(home string) string {
	data, err := os.ReadFile(TokenPath(home))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// DNS-rebinding guard: a page on evil.example that resolves to
		// 127.0.0.1 arrives with Host: evil.example and is refused here.
		if !isLoopbackHost(r.Host) && !hostAllowed(r.Host, s.allowHosts) {
			writeError(w, http.StatusForbidden, "host not allowed: "+r.Host+" (vivat serve only answers loopback hosts by default; allow it with --allow-hosts / VIVAT_SERVE_ALLOW_HOSTS)")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			// CSRF guard for state-changing requests: browsers always send
			// Origin (and Sec-Fetch-Site) on cross-origin POSTs.
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && !sameOrigin(origin, r.Host) {
					writeError(w, http.StatusForbidden, "cross-origin request refused: "+origin)
					return
				}
				if site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); site != "" && site != "same-origin" && site != "none" {
					writeError(w, http.StatusForbidden, "cross-site request refused ("+site+")")
					return
				}
			}
			if r.URL.Path != "/api/health" && !s.authorized(r) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="vivat"`)
				writeError(w, http.StatusUnauthorized, "missing or invalid token: open the WebUI URL printed by `vivat serve` (it carries ?token=…), or send Authorization: Bearer <token>; the token is in "+TokenFileName+" under VIVAT_HOME")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	if s.token == "" {
		return true
	}
	var candidates []string
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		parts := strings.Fields(auth)
		if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
			candidates = append(candidates, parts[1])
		}
	}
	if v := strings.TrimSpace(r.Header.Get(TokenHeader)); v != "" {
		candidates = append(candidates, v)
	}
	if v := r.URL.Query().Get("token"); v != "" {
		candidates = append(candidates, v)
	}
	if c, err := r.Cookie(TokenCookie); err == nil && c.Value != "" {
		candidates = append(candidates, c.Value)
	}
	for _, c := range candidates {
		if subtle.ConstantTimeCompare([]byte(c), []byte(s.token)) == 1 {
			return true
		}
	}
	return false
}

// isLoopbackHost reports whether a Host header names the local machine.
func isLoopbackHost(host string) bool {
	if host == "" {
		return false
	}
	h := host
	if hostOnly, _, err := net.SplitHostPort(host); err == nil {
		h = hostOnly
	}
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func normalizeHostPatterns(patterns []string) []string {
	out := make([]string, 0, len(patterns))
	for _, raw := range patterns {
		for _, part := range strings.Split(raw, ",") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p == "" {
				continue
			}
			if h, _, err := net.SplitHostPort(p); err == nil {
				p = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
			}
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// hostAllowed reports whether host matches one of the allow patterns ("*" any
// host, "*.example.com" subdomains, otherwise exact match without port).
func hostAllowed(host string, patterns []string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if hostOnly, _, err := net.SplitHostPort(h); err == nil {
		h = hostOnly
	}
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	for _, p := range patterns {
		if p == "*" {
			return true
		}
		if strings.HasPrefix(p, "*.") {
			if strings.HasSuffix(h, p[1:]) && len(h) > len(p)-1 {
				return true
			}
			continue
		}
		if h == p {
			return true
		}
	}
	return false
}

// sameOrigin reports whether an Origin header value matches the request Host.
func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https") {
		return strings.EqualFold(u.Host, host)
	}
	return false
}

var errNoToken = errors.New("no token")

// ParseBearer extracts a bearer token from an Authorization header value.
func ParseBearer(auth string) (string, error) {
	parts := strings.Fields(strings.TrimSpace(auth))
	if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
		return parts[1], nil
	}
	return "", errNoToken
}
