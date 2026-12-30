// Package update implements the vivat CLI self-update path.
//
// Distribution is served from vivat's own domain: the release binaries and
// update manifests live in the R2 bucket behind https://dl.vivat-ai.com
// (custom domain on vivat-ai.com). A channel manifest is a small JSON file:
//
//	{
//	  "channel": "next",
//	  "version": "0.1.0-dev.1",
//	  "released_at": "2026-12-21T05:30:00Z",
//	  "notes": "…",
//	  "assets": {
//	    "windows/amd64": {"url": "https://dl.vivat-ai.com/v/0.1.0-dev.1/vivat_….exe", "sha256": "…", "size": 26123456},
//	    "darwin/arm64":  {…}
//	  }
//	}
//
// `vivat update --check` compares the running version with the channel
// manifest; `vivat update` downloads the asset for the current platform,
// verifies its SHA-256 and replaces the running executable in place (on
// Windows the running exe is renamed aside first, which Windows allows).
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// EnvBaseURL overrides the distribution base (mirrors, tests).
	EnvBaseURL = "VIVAT_UPDATE_BASE_URL"
	// EnvChannel overrides the default channel.
	EnvChannel = "VIVAT_UPDATE_CHANNEL"

	ChannelStable = "stable"
	ChannelNext   = "next"
)

// DefaultBaseURL is the distribution origin for vivat CLI releases. It is a
// variable so regional builds can preset their own distribution origin
// (-ldflags -X .../update.DefaultBaseURL=https://dl.vivat-ai.cn).
var DefaultBaseURL = "https://dl.vivat-ai.com"

// DefaultChannelName, when non-empty, pins the default update channel for
// regional builds (e.g. "cn") instead of stable/next derived from the version.
var DefaultChannelName = ""

// Asset is one platform build listed in a manifest.
type Asset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
}

// Manifest is a channel manifest published at <base>/update/<channel>.json.
type Manifest struct {
	Channel    string           `json:"channel"`
	Version    string           `json:"version"`
	Commit     string           `json:"commit,omitempty"`
	ReleasedAt string           `json:"released_at,omitempty"`
	Notes      string           `json:"notes,omitempty"`
	MinVersion string           `json:"min_version,omitempty"`
	Assets     map[string]Asset `json:"assets"`
}

// Result is the outcome of Check: the running version against a channel.
type Result struct {
	Current     string `json:"current"`
	Channel     string `json:"channel"`
	Latest      string `json:"latest"`
	Available   bool   `json:"available"`
	Platform    string `json:"platform"`
	ManifestURL string `json:"manifestUrl"`
	Notes       string `json:"notes,omitempty"`
	Asset       *Asset `json:"asset,omitempty"`
}

// BaseURL resolves the distribution base: explicit override, then the
// environment, then DefaultBaseURL.
func BaseURL(override string) string {
	if v := strings.TrimSpace(override); v != "" {
		return strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv(EnvBaseURL)); v != "" {
		return strings.TrimRight(v, "/")
	}
	return DefaultBaseURL
}

// DefaultChannel picks the channel for a running version: prerelease builds
// (semver with a "-" suffix, e.g. 0.1.0-dev) track next, releases track stable.
func DefaultChannel(current string) string {
	if ch := strings.TrimSpace(DefaultChannelName); ch != "" {
		return ch
	}
	if strings.Contains(current, "-") {
		return ChannelNext
	}
	return ChannelStable
}

// ManifestURL builds <base>/update/<channel>.json.
func ManifestURL(baseURL, channel string) (string, error) {
	if channel == "" {
		return "", errors.New("update: channel is required")
	}
	for _, r := range channel {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return "", fmt.Errorf("update: invalid channel %q", channel)
		}
	}
	return strings.TrimRight(baseURL, "/") + "/update/" + channel + ".json", nil
}

// PlatformKey is the manifest asset key for a GOOS/GOARCH pair.
func PlatformKey(goos, goarch string) string { return goos + "/" + goarch }

// CurrentPlatformKey is the manifest asset key for the running binary.
func CurrentPlatformKey() string { return PlatformKey(runtime.GOOS, runtime.GOARCH) }

// ResolveURL resolves an asset URL against the distribution base. Absolute
// URLs in a manifest are used as-is; relative ones join onto baseURL.
func ResolveURL(baseURL, ref string) string {
	ref = strings.TrimSpace(ref)
	if u, err := url.Parse(ref); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return ref
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(ref, "/")
}

// Compare compares two semantic versions and returns -1, 0 or 1. It accepts
// v-prefixed versions, missing minor/patch numbers and semver prerelease tags
// (0.1.0-dev < 0.1.0-dev.1 < 0.1.0).
func Compare(a, b string) int {
	amaj, amin, apat, apre := parseVersion(a)
	bmaj, bmin, bpat, bpre := parseVersion(b)
	for _, pair := range [][2]int{{amaj, bmaj}, {amin, bmin}, {apat, bpat}} {
		if pair[0] != pair[1] {
			if pair[0] < pair[1] {
				return -1
			}
			return 1
		}
	}
	return comparePrerelease(apre, bpre)
}

func parseVersion(v string) (major, minor, patch int, pre string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	nums := make([]int, 3)
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], pre
}

func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1 // a release ranks above any prerelease
	}
	if b == "" {
		return -1
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if an < bn {
				return -1
			}
			return 1
		case aerr == nil:
			return -1 // numeric identifiers rank below alphanumeric ones
		case berr == nil:
			return 1
		default:
			if as[i] < bs[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	}
	return 0
}

// Fetch downloads and validates a channel manifest.
func Fetch(ctx context.Context, client *http.Client, manifestURL string) (*Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: fetch manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: fetch manifest: %s returned HTTP %d", manifestURL, resp.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil {
		return nil, fmt.Errorf("update: decode manifest: %w", err)
	}
	if strings.TrimSpace(m.Version) == "" {
		return nil, errors.New("update: manifest has no version")
	}
	if len(m.Assets) == 0 {
		return nil, errors.New("update: manifest lists no assets")
	}
	return &m, nil
}

// Check fetches the channel manifest and compares it with current.
func Check(ctx context.Context, client *http.Client, baseURL, channel, current string) (Result, error) {
	murl, err := ManifestURL(baseURL, channel)
	if err != nil {
		return Result{}, err
	}
	m, err := Fetch(ctx, client, murl)
	if err != nil {
		return Result{}, err
	}
	res := Result{
		Current:     current,
		Channel:     channel,
		Latest:      m.Version,
		Platform:    CurrentPlatformKey(),
		ManifestURL: murl,
		Notes:       m.Notes,
		Available:   Compare(current, m.Version) < 0,
	}
	if res.Available {
		asset, ok := m.Assets[res.Platform]
		if !ok || strings.TrimSpace(asset.URL) == "" {
			return res, fmt.Errorf("update: no build for %s in the %s manifest (v%s)", res.Platform, channel, m.Version)
		}
		res.Asset = &asset
	}
	return res, nil
}

// Download fetches asset into a temporary file beside target, verifying its
// size and SHA-256. It returns the temp file path; the caller owns it.
func Download(ctx context.Context, client *http.Client, baseURL string, asset Asset, target string) (string, error) {
	if strings.TrimSpace(asset.URL) == "" {
		return "", errors.New("update: asset has no url")
	}
	want := strings.ToLower(strings.TrimSpace(asset.SHA256))
	if want == "" {
		return "", errors.New("update: asset has no sha256")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ResolveURL(baseURL, asset.URL), nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("update: download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("update: download: %s returned HTTP %d", req.URL, resp.StatusCode)
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".vivat-update-*")
	if err != nil {
		return "", fmt.Errorf("update: create temp file beside %s: %w", target, err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), resp.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		cleanup()
		return "", fmt.Errorf("update: download: %w", err)
	}
	if asset.Size > 0 && n != asset.Size {
		cleanup()
		return "", fmt.Errorf("update: download size mismatch (expected %d bytes, got %d)", asset.Size, n)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		cleanup()
		return "", fmt.Errorf("update: sha256 mismatch (expected %s, got %s)", want, got)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0o755); err != nil {
			cleanup()
			return "", fmt.Errorf("update: chmod: %w", err)
		}
	}
	return tmpPath, nil
}

// Swap replaces target with tmpPath. On Unix the rename is atomic. On Windows
// a running executable cannot be overwritten but can be renamed aside, so the
// old binary moves to <target>.old and the new one takes its place; the stale
// .old file is removed on the next update (or fails silently while running).
func Swap(target, tmpPath string) error {
	if runtime.GOOS == "windows" {
		old := target + ".old"
		_ = os.Remove(old)
		if err := os.Rename(target, old); err != nil {
			return fmt.Errorf("update: move current binary aside: %w", err)
		}
		if err := os.Rename(tmpPath, target); err != nil {
			_ = os.Rename(old, target)
			return fmt.Errorf("update: install new binary: %w", err)
		}
		_ = os.Remove(old)
		return nil
	}
	return os.Rename(tmpPath, target)
}

// InstallTo downloads asset, verifies it and atomically replaces exePath.
func InstallTo(ctx context.Context, client *http.Client, baseURL string, asset Asset, exePath string) (string, error) {
	tmp, err := Download(ctx, client, baseURL, asset, exePath)
	if err != nil {
		return "", err
	}
	if err := Swap(exePath, tmp); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return exePath, nil
}

// ExecutablePath returns the resolved path of the running binary.
func ExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("update: locate current executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

// Install downloads asset and replaces the running executable with it.
func Install(ctx context.Context, client *http.Client, baseURL string, asset Asset) (string, error) {
	exe, err := ExecutablePath()
	if err != nil {
		return "", err
	}
	return InstallTo(ctx, client, baseURL, asset, exe)
}

// DefaultClient is the HTTP client used by the CLI: environment proxy aware
// with a bounded overall timeout.
func DefaultClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Minute}
}
