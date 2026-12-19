package assets

import (
	"net/http"
	"path/filepath"
	"strings"
)

var extMime = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
	".svg":  "image/svg+xml",
	".avif": "image/avif",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
	".flac": "audio/flac",
	".aac":  "audio/aac",
	".txt":  "text/plain",
	".md":   "text/markdown",
	".json": "application/json",
	".html": "text/html",
	".pdf":  "application/pdf",
}

func isGenericMime(m string) bool {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", "application/octet-stream", "binary/octet-stream", "application/unknown":
		return true
	}
	return false
}

// GuessMime picks a MIME type for an imported file: a specific declared type
// wins, then content sniffing of the leading bytes, then the file extension.
// It never returns an empty string (falls back to application/octet-stream).
func GuessMime(declared string, head []byte, name string) string {
	if i := strings.Index(declared, ";"); i >= 0 {
		declared = declared[:i]
	}
	declared = strings.TrimSpace(declared)
	if !isGenericMime(declared) {
		return declared
	}
	if len(head) > 0 {
		sniffed := http.DetectContentType(head)
		if i := strings.Index(sniffed, ";"); i >= 0 {
			sniffed = sniffed[:i]
		}
		if !isGenericMime(sniffed) {
			return sniffed
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	if m, ok := extMime[ext]; ok {
		return m
	}
	return "application/octet-stream"
}
