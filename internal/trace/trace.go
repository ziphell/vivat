// Package trace writes opt-in JSONL traces of upstream HTTP exchanges for
// debugging provider protocols. Traces redact credential headers/fields and
// truncate long non-media text; media payloads (data URLs and raw base64 such as
// sampled frames) are kept verbatim by default (VIVAT_TRACE_MEDIA=full) so the
// sent pictures stay inspectable, which means a trace contains media content and
// is not safe to share blindly. Set VIVAT_TRACE_MEDIA=summary or omit to keep
// traces small (media is replaced by a short digest placeholder).
package trace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Enabled reports whether upstream tracing is turned on (VIVAT_TRACE=1).
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VIVAT_TRACE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Path returns the trace file path for a job under $VIVAT_HOME.
func Path(home, jobID string) string {
	return filepath.Join(home, "traces", jobID+".jsonl")
}

// Logger appends trace events to one JSONL file. Safe for concurrent use.
type Logger struct {
	mu   sync.Mutex
	file *os.File
	seq  int
}

// New creates (truncating) a trace file at path.
func New(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{file: f}, nil
}

// Close closes the underlying file.
func (l *Logger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.file.Close()
	l.file = nil
	return err
}

// Event appends one JSON line with ts/seq/kind plus fields.
func (l *Logger) Event(kind string, fields map[string]any) {
	if l == nil || l.file == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	entry := make(map[string]any, len(fields)+3)
	for k, v := range fields {
		entry[k] = v
	}
	entry["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	entry["seq"] = l.seq
	entry["kind"] = kind
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(entry); err != nil {
		return
	}
	_, _ = l.file.Write(buf.Bytes())
}

// IsSensitiveHeader reports whether a header name carries credentials.
func IsSensitiveHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "authorization" || lower == "proxy-authorization" || lower == "cookie" || lower == "set-cookie" {
		return true
	}
	for _, marker := range []string{"api-key", "apikey", "api_key", "secret", "token", "password", "credential", "session"} {
		if strings.Contains(lower, marker) {
			// Token usage fields are not headers; any header containing token is auth-ish.
			return true
		}
	}
	return false
}

// RedactHeaders copies headers with credential values replaced by "<redacted>".
func RedactHeaders(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for name, values := range h {
		joined := strings.Join(values, ", ")
		if IsSensitiveHeader(name) {
			joined = "<redacted>"
		}
		out[name] = joined
	}
	return out
}

// IsSensitiveKey reports whether a JSON body field carries credentials.
// Plural token counters such as prompt_tokens/total_tokens are kept.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	switch {
	case lower == "token" || strings.HasSuffix(lower, "_token") || strings.HasSuffix(lower, "-token"):
		return true
	case strings.HasSuffix(lower, "_tokens") || strings.HasSuffix(lower, "-tokens") || lower == "tokens":
		return false
	}
	for _, marker := range []string{"authorization", "password", "passwd", "secret", "api_key", "apikey", "api-key", "cookie", "credential"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

const maxStringRunes = 600

func truncateText(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit]) + fmt.Sprintf("…(%d chars)", len(runes))
}

// SummarizeValue returns a JSON-safe, redacted, size-bounded copy of value.
func SummarizeValue(value any, depth int) any {
	if depth > 8 {
		return "…"
	}
	switch typed := value.(type) {
	case nil, bool, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return typed
	case string:
		if strings.HasPrefix(typed, "data:") || looksLikeBase64(typed) {
			switch strings.ToLower(strings.TrimSpace(os.Getenv("VIVAT_TRACE_MEDIA"))) {
			case "summary", "redact", "truncate":
				return summarizeMediaString(typed)
			case "omit", "off", "none":
				return "<media omitted>"
			default:
				// Keep media payloads intact by default: a trace reader needs the actual
				// frame that was sent. Credential keys are still redacted before this point.
				return typed
			}
		}
		return truncateText(typed, maxStringRunes)
	case []any:
		out := make([]any, 0, len(typed))
		for i, item := range typed {
			if i >= 100 {
				out = append(out, fmt.Sprintf("…(%d more items)", len(typed)-i))
				break
			}
			out = append(out, SummarizeValue(item, depth+1))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, v := range typed {
			if IsSensitiveKey(k) {
				out[k] = "<redacted>"
				continue
			}
			out[k] = SummarizeValue(v, depth+1)
		}
		return out
	default:
		// Normalize structs/typed maps through JSON and summarize the result.
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprintf("<%T>", typed)
		}
		var normalized any
		if err := json.Unmarshal(encoded, &normalized); err != nil {
			return fmt.Sprintf("<%T>", typed)
		}
		return SummarizeValue(normalized, depth+1)
	}
}

func summarizeMediaString(value string) string {
	kind := "base64"
	payload := value
	if strings.HasPrefix(value, "data:") {
		if comma := strings.IndexByte(value, ','); comma >= 0 {
			meta := value[5:comma]
			kind = "data"
			if semi := strings.IndexByte(meta, ';'); semi >= 0 {
				kind = meta[:semi]
			} else if meta != "" {
				kind = meta
			}
			payload = value[comma+1:]
		}
	}
	sum := sha256.Sum256([]byte(payload))
	return fmt.Sprintf("<media %s %d chars sha256:%s>", kind, len(payload), hex.EncodeToString(sum[:8]))
}

// looksLikeBase64 reports whether a long string looks like raw base64 media (e.g. Claude's
// source.data or b64_json) so the trace can keep it verbatim instead of truncating it.
func looksLikeBase64(s string) bool {
	if len(s) < 256 || len(s)%4 != 0 {
		return false
	}
	padding := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '/':
			if padding > 0 {
				return false
			}
		case c == '=':
			padding++
			if padding > 2 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// SummarizeBody turns raw response/request bytes into a compact trace value:
// JSON is parsed and redacted; long non-media text is truncated; media base64/data URLs are
// kept verbatim; non-JSON binary bodies are summarized.
func SummarizeBody(raw []byte, contentType string) any {
	if len(raw) == 0 {
		return ""
	}
	ctype := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	trimmed := strings.TrimSpace(string(raw))
	looksJSON := strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")
	if ctype == "application/json" || strings.HasSuffix(ctype, "+json") || (ctype == "" && looksJSON) {
		var parsed any
		if err := json.Unmarshal(raw, &parsed); err == nil {
			return SummarizeValue(parsed, 0)
		}
		// JSON streams (NDJSON / concatenated objects) fall through to text.
	}
	if strings.HasPrefix(ctype, "image/") || strings.HasPrefix(ctype, "audio/") || strings.HasPrefix(ctype, "video/") || ctype == "application/octet-stream" || bytesLookBinary(raw) {
		return fmt.Sprintf("<binary %d bytes>", len(raw))
	}
	return truncateText(string(raw), 4000)
}

func bytesLookBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	limit := len(data)
	if limit > 512 {
		limit = 512
	}
	nonPrintable := 0
	for _, b := range data[:limit] {
		if b == 0 {
			return true
		}
		if b < 9 || (b > 13 && b < 32) {
			nonPrintable++
		}
	}
	return nonPrintable*10 > limit
}

// MaskURL masks credentials in userinfo and sensitive query values.
func MaskURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return raw
	}
	if parsed.User != nil {
		username := parsed.User.Username()
		if _, hasPassword := parsed.User.Password(); hasPassword {
			parsed.User = url.UserPassword(username, "***")
		}
	}
	query := parsed.Query()
	changed := false
	for key := range query {
		if IsSensitiveKey(key) || strings.Contains(strings.ToLower(key), "signature") || strings.HasPrefix(strings.ToLower(key), "x-amz-") || strings.HasPrefix(strings.ToLower(key), "x-goog-") {
			query[key] = []string{"***"}
			changed = true
		}
	}
	if changed {
		parsed.RawQuery = query.Encode()
	}
	return parsed.String()
}

// Append opens an existing trace file (or creates it) without truncating,
// used when resuming a job so the earlier create trace is preserved.
func Append(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{file: f}, nil
}
