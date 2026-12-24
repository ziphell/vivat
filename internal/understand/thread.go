package understand

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/llmthread"
	"github.com/vivat-ai/vivat/internal/recording"
)

func preparedDir() string { return llmthread.PreparedDir() }

type preparedFrame struct {
	AtMs    int64  `json:"atMs"`
	AssetID string `json:"assetId"`
}

// prepared is the cached evidence for one media + window + sampling + route
// decision: frame asset ids, optional transcript, optional audio asset id.
// Only references are stored, never media bytes.
type prepared struct {
	Version         int                       `json:"version"`
	Key             string                    `json:"key"`
	Ref             string                    `json:"ref"`
	Refs            []string                  `json:"refs,omitempty"`
	AssetID         string                    `json:"assetId,omitempty"`
	MediaType       string                    `json:"mediaType"`
	HasPicture      bool                      `json:"hasPicture"`
	HasAudio        bool                      `json:"hasAudio"`
	DurationMs      int64                     `json:"durationMs"`
	WindowFromMs    int64                     `json:"windowFromMs"`
	WindowToMs      int64                     `json:"windowToMs"`
	Route           string                    `json:"route"`
	Frames          []preparedFrame           `json:"frames,omitempty"`
	FramesDropped   int                       `json:"framesDropped,omitempty"`
	Transcript      string                    `json:"transcript,omitempty"`
	TranscriptAsset []string                  `json:"transcriptAssets,omitempty"`
	TranscriptJobID string                    `json:"transcriptJobId,omitempty"`
	AudioAssetID    string                    `json:"audioAssetId,omitempty"`
	AudioFromMs     int64                     `json:"audioFromMs,omitempty"`
	AudioToMs       int64                     `json:"audioToMs,omitempty"`
	AudioDurationMs int64                     `json:"audioDurationMs,omitempty"`
	VideoRef        string                    `json:"videoRef,omitempty"`
	VideoMuted      bool                      `json:"videoMuted,omitempty"`
	Motion          *recording.MotionAnalysis `json:"motion,omitempty"`
	Instruction     string                    `json:"instruction"`
	CreatedAt       int64                     `json:"createdAt"`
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
	if json.Unmarshal(data, &p) != nil || p.Version != 2 || p.Key != key {
		return nil
	}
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
	if p.VideoRef != "" {
		if strings.HasPrefix(strings.ToLower(p.VideoRef), "asset:") {
			if _, err := store.Get(strings.TrimSpace(p.VideoRef[len("asset:"):])); err != nil {
				return nil
			}
		} else if _, err := os.Stat(p.VideoRef); err != nil {
			return nil
		}
	}
	return &p
}

func savePrepared(p *prepared) error {
	p.Version = 2
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().Unix()
	}
	return llmthread.WriteJSONAtomic(filepath.Join(preparedDir(), p.Key+".json"), p)
}

// understandThreadData is the understand-specific payload stored in a generic
// llmthread node's Data field.
type understandThreadData struct {
	Ref         string   `json:"ref"`
	Refs        []string `json:"refs,omitempty"`
	PreparedKey string   `json:"preparedKey"`
	Route       string   `json:"route"`
}
