package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ScratchRoot is vivat's scratch (草稿 / 临时) root: $VIVAT_TMP when set, else
// $VIVAT_HOME/tmp. Files under it are expendable, are never part of the asset
// library, and `vivat storage gc` removes entries older than its TTL.
func ScratchRoot() string {
	if v := strings.TrimSpace(os.Getenv("VIVAT_TMP")); v != "" {
		return v
	}
	return filepath.Join(Home(), "tmp")
}

// NewScratchDir creates a fresh run directory under ScratchRoot named
// <prefix>-<unix-ms>-<rand> and returns its absolute path.
func NewScratchDir(prefix string) (string, error) {
	root := ScratchRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	if prefix == "" {
		prefix = "run"
	}
	var b [3]byte
	_, _ = rand.Read(b[:])
	dir := filepath.Join(root, fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixMilli(), hex.EncodeToString(b[:])))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// ScratchDir returns dir (created and made absolute) when given, otherwise a
// fresh scratch run directory for prefix.
func ScratchDir(dir, prefix string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return NewScratchDir(prefix)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs, nil
	}
	return dir, nil
}
