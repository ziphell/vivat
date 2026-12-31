package timeline

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/proc"
)

// EncodePreviewFolder makes an opaque, URL-safe folder segment for a timeline
// directory (the same encoding the serve preview routes mount bundles under).
func EncodePreviewFolder(dir string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(dir))
}

// DecodePreviewFolder reverses EncodePreviewFolder.
func DecodePreviewFolder(folder string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(folder)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ── signed preview tokens (HMAC-SHA256, like Craft's timeline preview token) ──
//
// A preview page can be opened in a browser that has no session cookie (an
// external agent hands the link to a person, or a sandboxed frame). The link
// carries `?preview=<token>`: signed with the daemon's token, scoped to one
// bundle folder, short-lived, and accepted only by the preview bundle routes
// and /api/media (never by any other /api route).

const previewTokenPurpose = "timeline-preview"

// DefaultPreviewTokenTTL is how long a minted preview link stays valid.
const DefaultPreviewTokenTTL = time.Hour

func previewSignature(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(previewTokenPurpose + "\x00" + payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

type previewTokenPayload struct {
	Folder  string `json:"f"`
	Expires int64  `json:"e"`
}

// MintPreviewToken returns an HMAC-signed token scoped to one folder segment.
func MintPreviewToken(secret, folder string, ttl time.Duration, now time.Time) string {
	if ttl <= 0 {
		ttl = DefaultPreviewTokenTTL
	}
	raw, _ := json.Marshal(previewTokenPayload{Folder: folder, Expires: now.Add(ttl).Unix()})
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + previewSignature(secret, payload)
}

// VerifyPreviewToken checks signature, expiry and folder scope. expectedFolder
// may be empty to accept any folder the token was minted for (e.g. /api/media).
func VerifyPreviewToken(secret, token, expectedFolder string, now time.Time) (folder string, expires time.Time, ok bool) {
	if secret == "" || token == "" {
		return "", time.Time{}, false
	}
	dot := strings.LastIndex(token, ".")
	if dot <= 0 || dot == len(token)-1 {
		return "", time.Time{}, false
	}
	payload, given := token[:dot], token[dot+1:]
	expected := previewSignature(secret, payload)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(given)) != 1 {
		return "", time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", time.Time{}, false
	}
	var p previewTokenPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.Folder == "" || p.Expires <= 0 {
		return "", time.Time{}, false
	}
	exp := time.Unix(p.Expires, 0)
	if !now.Before(exp) {
		return "", time.Time{}, false
	}
	if expectedFolder != "" && p.Folder != expectedFolder {
		return "", time.Time{}, false
	}
	return p.Folder, exp, true
}

// ── daemon discovery (vivat serve writes $VIVAT_HOME/serve.json) ─────────────

// ServeInfoFileName is the daemon discovery file inside VIVAT_HOME.
const ServeInfoFileName = "serve.json"

// ServeTokenFile mirrors server.TokenFileName (kept here to avoid a cycle).
const ServeTokenFile = "serve-token"

// EnvServeToken overrides the token read from disk (matches `vivat serve`).
const EnvServeToken = "VIVAT_SERVE_TOKEN"

// ServeInfo describes a running `vivat serve` daemon for discovery.
type ServeInfo struct {
	Addr      string `json:"addr"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	PID       int    `json:"pid"`
	StartedAt string `json:"startedAt"`
}

// ServeInfoPath returns the discovery file path inside VIVAT_HOME.
func ServeInfoPath(home string) string { return filepath.Join(home, ServeInfoFileName) }

// WriteServeInfo records the running daemon (0600).
func WriteServeInfo(home string, info ServeInfo) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp := ServeInfoPath(home) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ServeInfoPath(home))
}

// ReadServeInfo reads the discovery file; ok is false when missing/invalid.
func ReadServeInfo(home string) (ServeInfo, bool) {
	data, err := os.ReadFile(ServeInfoPath(home))
	if err != nil {
		return ServeInfo{}, false
	}
	var info ServeInfo
	if err := json.Unmarshal(data, &info); err != nil || info.Port <= 0 || info.Addr == "" {
		return ServeInfo{}, false
	}
	return info, true
}

// RemoveServeInfo deletes the discovery file when it still belongs to pid.
func RemoveServeInfo(home string, pid int) {
	info, ok := ReadServeInfo(home)
	if !ok || (pid != 0 && info.PID != pid) {
		return
	}
	_ = os.Remove(ServeInfoPath(home))
}

// LocalBaseURL returns http://127.0.0.1:<port> (wildcard binds map to loopback
// so a local client can reach the daemon).
func (s ServeInfo) LocalBaseURL() string {
	host := strings.TrimSpace(s.Host)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("http://%s:%d", host, s.Port)
}

// ReadServeToken reads the daemon token (env first, then $VIVAT_HOME/serve-token).
func ReadServeToken(home string) string {
	if v := strings.TrimSpace(os.Getenv(EnvServeToken)); v != "" {
		return v
	}
	data, err := os.ReadFile(filepath.Join(home, ServeTokenFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ErrDaemonNotRunning reports that no reachable `vivat serve` was found.
var ErrDaemonNotRunning = errors.New("vivat serve is not running")

// PreviewLink is a preview URL served by the daemon.
type PreviewLink struct {
	URL       string `json:"url"`
	Source    string `json:"source"`
	Dir       string `json:"dir"`
	Port      int    `json:"port"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

func defaultServeInfo() ServeInfo {
	return ServeInfo{Addr: "127.0.0.1:11616", Host: "127.0.0.1", Port: 11616}
}

func daemonHealthy(base string) bool {
	cl := &http.Client{Timeout: 900 * time.Millisecond}
	resp, err := cl.Get(base + "/api/health")
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// DaemonPreviewURL builds a signed preview link on the running daemon, or
// returns ErrDaemonNotRunning when none is reachable.
func DaemonPreviewURL(home, arg string, ttl time.Duration) (PreviewLink, error) {
	file, dir, err := ResolvePreviewSource(arg)
	if err != nil {
		return PreviewLink{}, err
	}
	if _, _, err := Load(file); err != nil {
		return PreviewLink{}, err
	}
	info, ok := ReadServeInfo(home)
	if !ok {
		info = defaultServeInfo()
	}
	base := info.LocalBaseURL()
	if !daemonHealthy(base) {
		return PreviewLink{}, ErrDaemonNotRunning
	}
	secret := ReadServeToken(home)
	if secret == "" {
		return PreviewLink{}, errors.New("daemon token not found ($VIVAT_HOME/serve-token / VIVAT_SERVE_TOKEN); set the same token as `vivat serve`")
	}
	absDir, aerr := pathx.Abs(dir)
	if aerr != nil || absDir == "" {
		absDir = dir
	}
	if ttl <= 0 {
		ttl = DefaultPreviewTokenTTL
	}
	now := time.Now()
	folder := EncodePreviewFolder(absDir)
	tok := MintPreviewToken(secret, folder, ttl, now)
	link := fmt.Sprintf("%s/api/timeline/preview/%s/bundle/%s?preview=%s",
		base, folder, url.PathEscape(filepath.Base(file)), url.QueryEscape(tok))
	return PreviewLink{URL: link, Source: file, Dir: absDir, Port: info.Port, ExpiresAt: now.Add(ttl).Format(time.RFC3339)}, nil
}

// StartDaemon spawns `vivat serve` in the background (detached) and waits for
// its health endpoint. Used when a preview link is requested and no daemon is
// running yet.
func StartDaemon(home string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Never auto-spawn when running under `go test` (the test binary is not vivat).
	if strings.HasSuffix(strings.ToLower(exe), ".test") || strings.HasSuffix(strings.ToLower(exe), ".test.exe") || os.Getenv("VIVAT_TEST_HELPER") == "1" {
		return ErrDaemonNotRunning
	}
	tmpDir := filepath.Join(home, "tmp")
	_ = os.MkdirAll(tmpDir, 0o700)
	logPath := filepath.Join(tmpDir, "serve.log")
	logFile, lerr := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	// Pick a free loopback port (0) rather than the default 11616: Windows may
	// have that port inside an excluded range, and serve.json records the actual port.
	cmd := exec.Command(exe, "serve", "--addr", "127.0.0.1:0")
	cmd.Env = append(os.Environ(), "VIVAT_HOME="+home)
	if lerr == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return fmt.Errorf("start vivat serve: %w", err)
	}
	_ = cmd.Process.Release()
	if logFile != nil {
		_ = logFile.Close()
	}
	base := defaultServeInfo().LocalBaseURL()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := ReadServeInfo(home); ok {
			base = cur.LocalBaseURL()
		}
		if daemonHealthy(base) {
			return nil
		}
		time.Sleep(120 * time.Millisecond)
	}
	return fmt.Errorf("vivat serve did not become ready (see %s)", logPath)
}

// EnsureDaemonPreview returns a preview link, starting `vivat serve` when no
// daemon is reachable.
func EnsureDaemonPreview(home, arg string, ttl time.Duration) (PreviewLink, error) {
	if link, err := DaemonPreviewURL(home, arg, ttl); err == nil {
		return link, nil
	} else if !errors.Is(err, ErrDaemonNotRunning) {
		return PreviewLink{}, err
	}
	if err := StartDaemon(home); err != nil {
		return PreviewLink{}, err
	}
	return DaemonPreviewURL(home, arg, ttl)
}
