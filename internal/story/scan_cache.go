package story

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"os"
	"path/filepath"
	"strconv"
)

// ScanCacheDirName is the directory under $VIVAT_HOME/cache that holds cached
// LLM scan reports (leakscan / personascan). Callers resolve the full path and
// pass it as LeakScanOptions.CacheDir / PersonaScanOptions.CacheDir.
const ScanCacheDirName = "story-scan"

// scanKeyHasher fingerprints a scan deterministically: the scan kind, its
// system prompt, every unit prompt (which captures the document content —
// including inherited kernel facts and series carry — the prompt templates and
// the scene filter) and the model call parameters. Any change that could
// change the answer changes the key, so a stale report is never served.
type scanKeyHasher struct{ h hash.Hash }

func newScanKey(kind, systemPrompt string, params ...string) *scanKeyHasher {
	k := &scanKeyHasher{h: sha256.New()}
	k.add(kind)
	k.add(systemPrompt)
	for _, p := range params {
		k.add(p)
	}
	return k
}

// add appends one part, NUL-terminated so part boundaries are unambiguous.
func (k *scanKeyHasher) add(part string) {
	_, _ = k.h.Write([]byte(part))
	_, _ = k.h.Write([]byte{0})
}

func (k *scanKeyHasher) sum() string { return hex.EncodeToString(k.h.Sum(nil)) }

// scanKeyParams are the call parameters that change a scan's answer.
func scanKeyParams(provider, model string, temperature, minConfidence float64, scene string) []string {
	return []string{
		"provider=" + provider,
		"model=" + model,
		"temperature=" + strconv.FormatFloat(temperature, 'g', -1, 64),
		"minConfidence=" + strconv.FormatFloat(minConfidence, 'g', -1, 64),
		"scene=" + scene,
	}
}

// scanCachePath is the cache file for one scan key.
func scanCachePath(dir, kind, key string) string {
	return filepath.Join(dir, kind+"-"+key+".json")
}

// scanCacheLoad decodes a cached report; false when it is missing or unreadable
// (a corrupt entry is simply recomputed).
func scanCacheLoad(path string, v any) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, v) == nil
}

// scanCacheSave writes a report to the cache (atomic temp + rename). Callers
// treat cache writes as best effort and ignore the error.
func scanCacheSave(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".incoming-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, werr := tmp.Write(raw); werr != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return werr
	}
	if cerr := tmp.Close(); cerr != nil {
		_ = os.Remove(tmpName)
		return cerr
	}
	if rerr := os.Rename(tmpName, path); rerr != nil {
		// Windows cannot always replace an existing file; drop it and retry.
		_ = os.Remove(path)
		if rerr2 := os.Rename(tmpName, path); rerr2 != nil {
			_ = os.Remove(tmpName)
			return rerr2
		}
	}
	return nil
}
