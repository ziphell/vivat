package assets

import (
	"net/http"
	"path/filepath"
	"strings"
)

// MimeSRT is the MIME type vivat uses for SubRip subtitle assets.
const MimeSRT = "application/x-subrip"

var extMime = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
	".svg":  "image/svg+xml",
	".avif": "image/avif",
	".heic": "image/heic",
	".heif": "image/heic",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".weba": "audio/webm",
	".flac": "audio/flac",
	".aac":  "audio/aac",
	".txt":  "text/plain",
	".md":   "text/markdown",
	".json": "application/json",
	".srt":  "application/x-subrip",
	".html": "text/html",
	".pdf":  "application/pdf",
}

// isTextLikeMime reports MIME types that describe textual content but are
// more specific than the text/plain that content sniffing reports for them.
func isTextLikeMime(m string) bool {
	m = strings.ToLower(strings.TrimSpace(m))
	return strings.HasPrefix(m, "text/") || m == "application/json" || m == MimeSRT || m == "application/srt"
}

func isGenericMime(m string) bool {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "", "application/octet-stream", "binary/octet-stream", "application/unknown":
		return true
	}
	return false
}

// normalizeAudioMime maps the RIFF/WAVE MIME aliases onto audio/wav. Go's
// http.DetectContentType reports audio/wave for RIFF/WAVE files, and some
// clients send audio/vnd.wave; the rest of the pipeline only knows audio/wav.
func normalizeAudioMime(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "audio/wave", "audio/vnd.wave", "audio/x-wave", "audio/x-pn-wav":
		return "audio/wav"
	}
	return m
}

// GuessMime picks a MIME type for an imported file: a specific declared type
// wins, then content sniffing of the leading bytes, then the file extension.
// It never returns an empty string (falls back to application/octet-stream).
func GuessMime(declared string, head []byte, name string) string {
	if i := strings.Index(declared, ";"); i >= 0 {
		declared = declared[:i]
	}
	declared = normalizeAudioMime(declared)
	if !isGenericMime(declared) {
		return declared
	}
	if len(head) > 0 {
		sniffed := http.DetectContentType(head)
		if i := strings.Index(sniffed, ";"); i >= 0 {
			sniffed = sniffed[:i]
		}
		sniffed = normalizeAudioMime(sniffed)
		if !isGenericMime(sniffed) {
			// http.DetectContentType reports every textual format as text/plain;
			// a known text extension (.srt, .json, .md …) is more specific.
			if sniffed == "text/plain" {
				if m, ok := extMime[strings.ToLower(filepath.Ext(name))]; ok && isTextLikeMime(m) && m != "text/plain" {
					return m
				}
			}
			return sniffed
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	if m, ok := extMime[ext]; ok {
		return m
	}
	return "application/octet-stream"
}

// ExtForMime returns a file extension (with the dot) for a MIME type, or "".
// Upload steps that validate the filename extension use it to name assets.
func ExtForMime(mimeType string) string {
	switch normalizeAudioMime(strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/heic", "image/heif":
		return ".heic"
	case "video/mp4":
		return ".mp4"
	case "video/quicktime":
		return ".mov"
	case "video/webm":
		return ".webm"
	case "audio/mpeg", "audio/mp3", "audio/x-mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave", "audio/vnd.wave":
		return ".wav"
	case "audio/mp4", "audio/m4a", "audio/x-m4a":
		return ".m4a"
	case "audio/ogg", "audio/opus", "audio/x-ogg", "audio/x-opus", "application/ogg":
		return ".ogg"
	case "audio/flac", "audio/x-flac":
		return ".flac"
	case "audio/aac", "audio/x-aac":
		return ".aac"
	case "text/plain":
		return ".txt"
	case "application/x-subrip", "text/srt", "application/srt":
		return ".srt"
	default:
		return ""
	}
}
