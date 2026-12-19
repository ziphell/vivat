package browser

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
)

const defaultCFTIndexURL = "https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json"

// InstallOptions controls the optional Chrome for Testing download.
type InstallOptions struct {
	IndexURL string // override the CfT index URL (tests / mirrors)
	Channel  string // Stable (default) | Beta | Dev | Canary
	Force    bool
	Progress func(string)
}

// InstallResult describes an installed (or reused) browser.
type InstallResult struct {
	Version string `json:"version"`
	Path    string `json:"path"`
	Dir     string `json:"dir"`
	Reused  bool   `json:"reused"`
}

// PlatformKey maps the running platform to a Chrome for Testing download key.
func PlatformKey() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "386" {
			return "win32", nil
		}
		return "win64", nil
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "mac-arm64", nil
		}
		return "mac-x64", nil
	case "linux":
		return "linux64", nil
	default:
		return "", fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
}

type cftIndex struct {
	Channels map[string]struct {
		Version   string `json:"version"`
		Downloads map[string][]struct {
			Platform string `json:"platform"`
			URL      string `json:"url"`
		} `json:"downloads"`
	} `json:"channels"`
}

// Install downloads Chrome for Testing into $VIVAT_HOME/browsers/chrome-<version>.
// It is an opt-in fallback for machines without a system Chromium.
func Install(ctx context.Context, opts InstallOptions) (*InstallResult, error) {
	indexURL := strings.TrimSpace(opts.IndexURL)
	if indexURL == "" {
		indexURL = strings.TrimSpace(os.Getenv("VIVAT_CFT_INDEX_URL"))
	}
	if indexURL == "" {
		indexURL = defaultCFTIndexURL
	}
	channelName := strings.TrimSpace(opts.Channel)
	if channelName == "" {
		channelName = "Stable"
	}
	progress := opts.Progress
	if progress == nil {
		progress = func(string) {}
	}
	client := &http.Client{Timeout: 2 * time.Minute}

	progress("fetching index " + indexURL)
	indexData, err := fetchBytes(ctx, client, indexURL, 16<<20)
	if err != nil {
		return nil, fmt.Errorf("fetch Chrome for Testing index: %w", err)
	}
	var idx cftIndex
	if err := json.Unmarshal(indexData, &idx); err != nil {
		return nil, fmt.Errorf("parse Chrome for Testing index: %w", err)
	}
	var version string
	var chromeDownloads = map[string]string{}
	for name, ch := range idx.Channels {
		if strings.EqualFold(name, channelName) {
			version = ch.Version
			for _, dl := range ch.Downloads["chrome"] {
				chromeDownloads[dl.Platform] = dl.URL
			}
			break
		}
	}
	if version == "" {
		return nil, fmt.Errorf("channel %q not found in Chrome for Testing index", channelName)
	}
	key, err := PlatformKey()
	if err != nil {
		return nil, err
	}
	url := chromeDownloads[key]
	if url == "" {
		return nil, fmt.Errorf("no Chrome for Testing download for platform %q", key)
	}
	dir := filepath.Join(InstalledRoot(config.Home()), "chrome-"+version)
	if bin := InstalledBinary(dir); bin != "" && !opts.Force {
		return &InstallResult{Version: version, Path: bin, Dir: dir, Reused: true}, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	progress("downloading " + url)
	zipData, err := fetchBytes(ctx, client, url, 512<<20)
	if err != nil {
		return nil, fmt.Errorf("download Chrome for Testing: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".download-*.zip")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(zipData); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	_ = tmp.Close()
	progress("extracting to " + dir)
	if err := unzipFile(tmpPath, dir); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("extract Chrome for Testing: %w", err)
	}
	_ = os.Remove(tmpPath)
	bin := InstalledBinary(dir)
	if bin == "" {
		return nil, errors.New("downloaded Chrome for Testing archive contains no browser binary")
	}
	return &InstallResult{Version: version, Path: bin, Dir: dir, Reused: false}, nil
}

func fetchBytes(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func unzipFile(zipPath, dest string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		name := file.Name
		if strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return fmt.Errorf("unsafe path in archive: %q", name)
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		rel, err := filepath.Rel(dest, target)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("unsafe path in archive: %q", name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		_ = dst.Close()
		_ = src.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}
