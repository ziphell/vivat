package llmthread

import (
	"os"
	"path/filepath"
	"time"
)

// PreparedArtifactDir returns the cache directory holding the media evidence
// (sampled frames, extracted audio, remuxed video) of one prepared entry. It
// lives beside the prepared JSON under $VIVAT_HOME/threads/prepared/<key>.d
// and is a cache artifact, never part of the asset library.
func PreparedArtifactDir(key string) string {
	return filepath.Join(PreparedDir(), key+".d")
}

// PreparedArtifactPath returns the path of one artifact of a prepared entry.
func PreparedArtifactPath(key, name string) string {
	return filepath.Join(PreparedArtifactDir(key), filepath.Base(name))
}

// WritePreparedArtifact writes one evidence file into the prepared entry's
// cache directory (0600) and returns its file name.
func WritePreparedArtifact(key, name string, data []byte) (string, error) {
	name = filepath.Base(name)
	if err := os.MkdirAll(PreparedArtifactDir(key), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(PreparedArtifactPath(key, name), data, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

// FramePreviewCacheTTL is how long a cached video-frame preview stays fresh.
// Entries older than this are ignored (and removed) on read and swept by
// `vivat storage gc` from $VIVAT_HOME/threads/prepared.
const FramePreviewCacheTTL = 7 * 24 * time.Hour

// FramePreviewCachePrefix names the preview cache directories under
// $VIVAT_HOME/threads/prepared so storage gc can find them.
const FramePreviewCachePrefix = "frame-preview-"

// FramePreviewCacheDir returns the cache directory for one preview key
// (<assetId>-<atMs>-<maxEdge>).
func FramePreviewCacheDir(key string) string {
	return PreparedArtifactDir(FramePreviewCachePrefix + key + ".d")
}

// ResetPreparedArtifacts clears the evidence cache directory for key (a new
// prepared entry is being built) and returns its path.
func ResetPreparedArtifacts(key string) (string, error) {
	dir := PreparedArtifactDir(key)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
