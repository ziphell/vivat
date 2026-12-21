package understand

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

func threadsRoot() string { return filepath.Join(config.Home(), "threads") }

func preparedDir() string { return filepath.Join(threadsRoot(), "prepared") }

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type preparedFrame struct {
	AtMs    int64  `json:"atMs"`
	AssetID string `json:"assetId"`
}

// prepared is the cached evidence for one media + window + sampling + route
// decision: frame asset ids, optional transcript, optional audio asset id.
// Only references are stored, never media bytes.
type prepared struct {
	Version         int             `json:"version"`
	Key             string          `json:"key"`
	Ref             string          `json:"ref"`
	AssetID         string          `json:"assetId,omitempty"`
	MediaType       string          `json:"mediaType"`
	HasPicture      bool            `json:"hasPicture"`
	HasAudio        bool            `json:"hasAudio"`
	DurationMs      int64           `json:"durationMs"`
	WindowFromMs    int64           `json:"windowFromMs"`
	WindowToMs      int64           `json:"windowToMs"`
	Route           string          `json:"route"`
	Frames          []preparedFrame `json:"frames,omitempty"`
	FramesDropped   int             `json:"framesDropped,omitempty"`
	Transcript      string          `json:"transcript,omitempty"`
	TranscriptAsset []string        `json:"transcriptAssets,omitempty"`
	TranscriptJobID string          `json:"transcriptJobId,omitempty"`
	AudioAssetID    string          `json:"audioAssetId,omitempty"`
	AudioFromMs     int64           `json:"audioFromMs,omitempty"`
	AudioToMs       int64           `json:"audioToMs,omitempty"`
	AudioDurationMs int64           `json:"audioDurationMs,omitempty"`
	Instruction     string          `json:"instruction"`
	CreatedAt       int64           `json:"createdAt"`
}

func preparedKey(signature any) string {
	data, _ := json.Marshal(signature)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

func loadPrepared(key string) *prepared {
	data, err := os.ReadFile(filepath.Join(preparedDir(), key+".json"))
	if err != nil {
		return nil
	}
	var p prepared
	if json.Unmarshal(data, &p) != nil || p.Version != 1 || p.Key != key {
		return nil
	}
	// Validate referenced assets still exist.
	store := assets.NewStore(config.Home())
	for _, f := range p.Frames {
		if _, err := store.Get(f.AssetID); err != nil {
			return nil
		}
	}
	if p.AudioAssetID != "" {
		if _, err := store.Get(p.AudioAssetID); err != nil {
			return nil
		}
	}
	return &p
}

func savePrepared(p *prepared) error {
	p.Version = 1
	p.CreatedAt = time.Now().Unix()
	return writeJSONAtomic(filepath.Join(preparedDir(), p.Key+".json"), p)
}

// threadTurn is one exchange in a thread.
type threadTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// threadManifest is one immutable answer node. Continuing from a handle
// creates a new node whose ParentID points at the old one, so branching from
// an earlier answer leaves other branches untouched.
type threadManifest struct {
	Version      int          `json:"version"`
	ID           string       `json:"id"`
	ParentID     string       `json:"parentId,omitempty"`
	CreatedAt    int64        `json:"createdAt"`
	Ref          string       `json:"ref"`
	PreparedKey  string       `json:"preparedKey"`
	Route        string       `json:"route"`
	Provider     string       `json:"provider,omitempty"`
	Model        string       `json:"model,omitempty"`
	Instructions string       `json:"instructions,omitempty"`
	History      []threadTurn `json:"history"`
}

func newThreadID() string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("uth-%x", time.Now().UnixNano()&0xffffffff)
	}
	return "uth-" + hex.EncodeToString(buf)
}

func validThreadID(id string) bool {
	if len(id) < 3 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func threadPath(id string) string { return filepath.Join(threadsRoot(), id, "thread.json") }

func loadThread(id string) (*threadManifest, error) {
	if !validThreadID(id) {
		return nil, fmt.Errorf("thread %q is not a valid handle", id)
	}
	data, err := os.ReadFile(threadPath(id))
	if err != nil {
		return nil, fmt.Errorf("thread %q is no longer available (it was never saved, or was removed); start a new call with media", id)
	}
	var m threadManifest
	if err := json.Unmarshal(data, &m); err != nil || m.Version != 1 || m.ID != id {
		return nil, fmt.Errorf("thread %q can no longer be read (its saved conversation is damaged); start a new call with media", id)
	}
	return &m, nil
}

func saveThread(m *threadManifest) error {
	m.Version = 1
	m.CreatedAt = time.Now().Unix()
	return writeJSONAtomic(threadPath(m.ID), m)
}
