package server

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/timeline"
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
	// PasswordHash enables single-user password login for the WebUI (pbkdf2 hash
	// from HashPassword). The bearer token keeps working for API/automation.
	PasswordHash string
	// OnShutdown, when set, is invoked by POST /api/shutdown (after the response)
	// for a graceful stop requested by `vivat serve --stop`. The route is
	// authenticated like every other /api route.
	OnShutdown func()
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

// PasswordFileName is the login-password hash file inside VIVAT_HOME.
const PasswordFileName = "serve-password"

// SessionCookie is the WebUI login session cookie (password login mode).
const SessionCookie = "vivat_session"

// PreviewCookie carries a signed timeline preview token for the preview
// bundle's subresource requests (scoped to the preview folder path).
const PreviewCookie = "vivat_preview"

// SessionTTL is how long a password login lasts.
const SessionTTL = 30 * 24 * time.Hour

// PasswordPath returns the password hash file path for a VIVAT_HOME.
func PasswordPath(home string) string { return filepath.Join(home, PasswordFileName) }

// ReadPasswordHash reads the stored password hash, or "" when absent.
func ReadPasswordHash(home string) string {
	data, err := os.ReadFile(PasswordPath(home))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// WritePasswordHash stores a password hash (0600) for `vivat serve`.
func WritePasswordHash(home, encoded string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(PasswordPath(home), []byte(strings.TrimSpace(encoded)+"\n"), 0o600)
}

const passwordIterations = 310000

// HashPassword derives a pbkdf2-sha256 hash: "pbkdf2-sha256$<iter>$<salt>$<key>".
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("empty password")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", err
	}
	return "pbkdf2-sha256$" + strconv.Itoa(passwordIterations) + "$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(key), nil
}

// VerifyPassword checks a password against a HashPassword-encoded hash.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(strings.TrimSpace(encoded), "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 || iter > 10_000_000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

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
		// Signed timeline preview tokens (from `vivat timeline preview` links)
		// authorize read-only access to one bundle folder's preview routes and the
		// media it references — without a session or bearer token.
		if _, _, _, ok := s.previewAuthorized(r); ok {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			switch r.Method {
			case http.MethodOptions:
				w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Range")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			case http.MethodGet, http.MethodHead:
				next.ServeHTTP(w, r)
				return
			default:
				writeError(w, http.StatusMethodNotAllowed, "preview links are read-only")
				return
			}
		}
		// One-time upload tickets (from remote MCP upload_required hints)
		// authenticate themselves via the unguessable ticket in the path; the
		// handler enforces one-time use and expiry.
		if strings.HasPrefix(r.URL.Path, "/api/uploads/") {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" || r.URL.Path == "/mcp" {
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
			if r.URL.Path != "/api/health" && !isPublicAuthPath(r.URL.Path) && !s.authorized(r) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="vivat"`)
				writeError(w, http.StatusUnauthorized, "missing or invalid token: open the WebUI URL printed by `vivat serve` (it carries ?token=…), or send Authorization: Bearer <token>; the token is in "+TokenFileName+" under VIVAT_HOME")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// previewSecret is the HMAC key for signed preview tokens (same token the
// daemon hands to CLI/API clients; password hash as a fallback).
func (s *Server) previewSecret() string {
	if s.token != "" {
		return s.token
	}
	return s.passwordHash
}

// previewAuthorized recognizes a signed preview token on the timeline preview
// bundle routes (/api/timeline/preview/<folder>/...) and on /api/media requests
// made by a preview page. The token comes from `?preview=` or the folder-scoped
// preview cookie set when the preview document was opened from a signed link.
func (s *Server) previewAuthorized(r *http.Request) (folder, token string, expires time.Time, ok bool) {
	secret := s.previewSecret()
	if secret == "" {
		return "", "", time.Time{}, false
	}
	const prefix = "/api/timeline/preview/"
	expected := ""
	switch {
	case strings.HasPrefix(r.URL.Path, prefix):
		rest := strings.TrimPrefix(r.URL.Path, prefix)
		seg, _, _ := strings.Cut(rest, "/")
		if seg == "" {
			return "", "", time.Time{}, false
		}
		expected = seg
	case r.URL.Path == "/api/media":
		// media requests from a preview page carry the token in the query
		// (the runtime appends ?preview= to same-origin URLs)
	default:
		return "", "", time.Time{}, false
	}
	token = strings.TrimSpace(r.URL.Query().Get("preview"))
	if token == "" {
		if c, err := r.Cookie(PreviewCookie); err == nil {
			token = c.Value
		}
	}
	if token == "" {
		return "", "", time.Time{}, false
	}
	f, exp, valid := timeline.VerifyPreviewToken(secret, token, expected, time.Now())
	if !valid {
		return "", "", time.Time{}, false
	}
	return f, token, exp, true
}

func isPublicAuthPath(path string) bool {
	switch path {
	case "/api/auth/login", "/api/auth/logout", "/api/auth/status":
		return true
	}
	return false
}

func (s *Server) authorized(r *http.Request) bool {
	if s.token == "" && s.passwordHash == "" {
		return true
	}
	if s.token != "" {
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
	}
	if s.passwordHash != "" {
		if c, err := r.Cookie(SessionCookie); err == nil && s.validSession(c.Value) {
			return true
		}
	}
	return false
}

// ── single-user password login (WebUI) ───────────────────────────────────────

type loginThrottle struct {
	fails int
	reset time.Time
}

const (
	loginMaxFails   = 8
	loginFailWindow = 5 * time.Minute
)

func (s *Server) createSession() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)
	now := time.Now()
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	if s.sessions == nil {
		s.sessions = map[string]time.Time{}
	}
	for k, exp := range s.sessions {
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[id] = now.Add(SessionTTL)
	return id, nil
}

func (s *Server) validSession(id string) bool {
	if id == "" {
		return false
	}
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	exp, ok := s.sessions[id]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.sessions, id)
		return false
	}
	return true
}

func (s *Server) dropSession(id string) {
	if id == "" {
		return
	}
	s.sessionsMu.Lock()
	delete(s.sessions, id)
	s.sessionsMu.Unlock()
}

func (s *Server) loginThrottled(ip string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	st, ok := s.loginFails[ip]
	if !ok {
		return false
	}
	if time.Now().After(st.reset) {
		delete(s.loginFails, ip)
		return false
	}
	return st.fails >= loginMaxFails
}

func (s *Server) recordLoginFail(ip string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginFails == nil {
		s.loginFails = map[string]*loginThrottle{}
	}
	st, ok := s.loginFails[ip]
	if !ok || time.Now().After(st.reset) {
		s.loginFails[ip] = &loginThrottle{fails: 1, reset: time.Now().Add(loginFailWindow)}
		return
	}
	st.fails++
}

func (s *Server) clearLoginFails(ip string) {
	s.loginMu.Lock()
	delete(s.loginFails, ip)
	s.loginMu.Unlock()
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, id string) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		MaxAge: int(SessionTTL / time.Second), Secure: isSecureRequest(r),
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"passwordRequired": s.passwordHash != "",
		"tokenAuth":        s.token != "",
		"authenticated":    s.authorized(r),
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.passwordHash == "" {
		writeError(w, http.StatusBadRequest, "password login is not configured (run `vivat serve --set-password`)")
		return
	}
	ip := remoteIP(r)
	if s.loginThrottled(ip) {
		writeError(w, http.StatusTooManyRequests, "too many failed attempts; try again later")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !VerifyPassword(body.Password, s.passwordHash) {
		s.recordLoginFail(ip)
		writeError(w, http.StatusUnauthorized, "incorrect password")
		return
	}
	s.clearLoginFails(ip)
	id, err := s.createSession()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	s.setSessionCookie(w, r, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if c, err := r.Cookie(SessionCookie); err == nil {
		s.dropSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		MaxAge: -1, Secure: isSecureRequest(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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
