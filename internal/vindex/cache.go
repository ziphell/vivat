package vindex

import (
	"os"
	"sync"

	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/vector"
)

// indexCache keeps the last loaded vector index in memory for the process
// (server searches / status calls) keyed by the file's size + mtime. The index
// file is replaced atomically on save, so a changed stat means a fresh load;
// callers must treat the returned Index as read-only (writers load under the
// index lock and never touch the cache).
var indexCache struct {
	mu   sync.Mutex
	path string
	size int64
	mod  int64
	ix   *vector.Index
}

func loadIndexCached(path string) (*vector.Index, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	mod := fi.ModTime().UnixNano()
	indexCache.mu.Lock()
	if indexCache.ix != nil && indexCache.path == path && indexCache.size == fi.Size() && indexCache.mod == mod {
		ix := indexCache.ix
		indexCache.mu.Unlock()
		return ix, nil
	}
	indexCache.mu.Unlock()
	ix, err := vector.Load(path, embed.DefaultModel, 256)
	if err != nil {
		return nil, err
	}
	indexCache.mu.Lock()
	indexCache.path, indexCache.size, indexCache.mod, indexCache.ix = path, fi.Size(), mod, ix
	indexCache.mu.Unlock()
	return ix, nil
}

func clearIndexCache() {
	indexCache.mu.Lock()
	indexCache.ix = nil
	indexCache.path = ""
	indexCache.mu.Unlock()
}
