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
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/recording"
)

func preparedDir() string { return llmthread.PreparedDir() }

type preparedFrame struct {
	AtMs    int64  `json:"atMs"`
	AssetID string `json:"assetId,omitempty"` // legacy / asset-backed source image
	// File names a cached evidence file under llmthread.PreparedArtifactDir(key)
	// (understand evidence lives in the prepared cache, never in the library).
	File string `json:"file,omitempty"`
	Mime string `json:"mime,omitempty"`
}

// prepared is the cached evidence for one media + window + sampling + route
// decision: frame references (cache files or asset ids), optional transcript,
// optional extracted audio file. Evidence media lives in the prepared cache
// directory (threads/prepared/<key>.d), not in the asset library.
type prepared struct {
	Version          int                        `json:"version"`
	Key              string                     `json:"key"`
	Ref              string                     `json:"ref"`
	Refs             []string                   `json:"refs,omitempty"`
	AssetID          string                     `json:"assetId,omitempty"`
	MediaType        string                     `json:"mediaType"`
	Timeline         bool                       `json:"timeline,omitempty"`
	HasPicture       bool                       `json:"hasPicture"`
	HasAudio         bool                       `json:"hasAudio"`
	DurationMs       int64                      `json:"durationMs"`
	WindowFromMs     int64                      `json:"windowFromMs"`
	WindowToMs       int64                      `json:"windowToMs"`
	Route            string                     `json:"route"`
	Frames           []preparedFrame            `json:"frames,omitempty"`
	FramesDropped    int                        `json:"framesDropped,omitempty"`
	Transcript       string                     `json:"transcript,omitempty"`
	TranscriptAsset  []string                   `json:"transcriptAssets,omitempty"`
	TranscriptJobID  string                     `json:"transcriptJobId,omitempty"`
	AudioAssetID     string                     `json:"audioAssetId,omitempty"` // legacy
	AudioFile        string                     `json:"audioFile,omitempty"`
	AudioMime        string                     `json:"audioMime,omitempty"`
	AudioFromMs      int64                      `json:"audioFromMs,omitempty"`
	AudioToMs        int64                      `json:"audioToMs,omitempty"`
	AudioDurationMs  int64                      `json:"audioDurationMs,omitempty"`
	VideoRef         string                     `json:"videoRef,omitempty"`
	VideoFile        string                     `json:"videoFile,omitempty"`
	VideoMuted       bool                       `json:"videoMuted,omitempty"`
	VideoFPS         float64                    `json:"videoFps,omitempty"`
	Instruction      string                     `json:"instruction"`
	MotionFact       string                     `json:"motionFact,omitempty"`
	SamplingNote     string                     `json:"samplingNote,omitempty"`
	MotionCandidates []recording.MotionEvent    `json:"motionCandidates,omitempty"`
	MotionFollowUps  []recording.MotionFollowUp `json:"motionFollowUps,omitempty"`
	NeedsFollowUp    bool                       `json:"needsFollowUp,omitempty"`
	CreatedAt        int64                      `json:"createdAt"`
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
	store := assets.NewStore(config.Home())
	for _, f := range p.Frames {
		if f.File != "" {
			if _, err := os.Stat(llmthread.PreparedArtifactPath(key, f.File)); err != nil {
				return nil
			}
			continue
		}
		if _, err := store.Get(f.AssetID); err != nil {
			return nil
		}
	}
	if p.AudioFile != "" {
		if _, err := os.Stat(llmthread.PreparedArtifactPath(key, p.AudioFile)); err != nil {
			return nil
		}
	} else if p.AudioAssetID != "" {
		if _, err := store.Get(p.AudioAssetID); err != nil {
			return nil
		}
	}
	if p.VideoFile != "" {
		if _, err := os.Stat(llmthread.PreparedArtifactPath(key, p.VideoFile)); err != nil {
			return nil
		}
	} else if p.VideoRef != "" {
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
	p.Version = 1
	if p.CreatedAt == 0 {
		p.CreatedAt = time.Now().Unix()
	}
	return llmthread.WriteJSONAtomic(filepath.Join(preparedDir(), p.Key+".json"), p)
}

const understandTurnFileName = "turn.json"

// understandTurnFile freezes the exact user message one answered turn sent: its prompt text plus
// the resolved media. Replaying a turn reads this file, so the request prefix stays byte-identical
// without depending on the prepared evidence cache or re-resolving the source; older threads with
// no turn file fall back to the flattened text history.
type understandTurnFile struct {
	Prompt   string                    `json:"prompt"`
	Images   []protocol.MediaReference `json:"images,omitempty"`
	Videos   []protocol.MediaReference `json:"videos,omitempty"`
	Audios   []protocol.MediaReference `json:"audios,omitempty"`
	VideoFPS float64                   `json:"videoFps,omitempty"`
}

// understandThreadData is the understand-specific payload stored in a generic
// llmthread node's Data field.
type understandThreadData struct {
	Ref         string   `json:"ref"`
	Refs        []string `json:"refs,omitempty"`
	PreparedKey string   `json:"preparedKey"`
	Route       string   `json:"route"`
	// Source keeps the refs this thread last read (a recording, timeline or image list), so a
	// follow-up with media options can re-read the same source without naming media again.
	Source []string `json:"source,omitempty"`
}

func writeUnderstandTurn(nodeID string, turn understandTurnFile) error {
	return llmthread.WriteJSONAtomic(filepath.Join(llmthread.Dir(nodeID), understandTurnFileName), turn)
}

func readUnderstandTurn(nodeID string) (*understandTurnFile, error) {
	data, err := os.ReadFile(filepath.Join(llmthread.Dir(nodeID), understandTurnFileName))
	if err != nil {
		return nil, err
	}
	var turn understandTurnFile
	if err := json.Unmarshal(data, &turn); err != nil {
		return nil, err
	}
	return &turn, nil
}
