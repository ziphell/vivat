package gen

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/protocol"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
)

// muteVideoRefs handles the host-level "muteVideoRefs" request flag (CLI
// --mute-video-ref, MCP mute_video_refs / extra.muteVideoRefs): every inline
// video reference is losslessly stripped of its audio tracks (MediaBunny
// remux) before the request is built. SeedAudio 1.5 TV2A/TAV2A otherwise
// reproduces the speech of the reference video and a prompt cannot suppress it.
//
// The flag is removed from Extra so manifests/providers never see it.
func muteVideoRefs(ctx context.Context, req *Request) error {
	enabled := false
	if req.Extra != nil {
		if v, ok := req.Extra["muteVideoRefs"].(bool); ok {
			enabled = v
		}
		delete(req.Extra, "muteVideoRefs")
	}
	if !enabled || len(req.Videos) == 0 || req.DryRun {
		return nil
	}
	var host *render.Host
	for i := range req.Videos {
		ref := &req.Videos[i]
		if strings.TrimSpace(ref.DataURL) == "" {
			if ref.URL != "" {
				return fmt.Errorf("muteVideoRefs cannot process a URL video reference (%s); mute it locally first with `vivat recording mute` and pass the file or asset", ref.URL)
			}
			continue
		}
		data, err := decodeDataURLBytes(ref.DataURL)
		if err != nil {
			return fmt.Errorf("mute reference video: %w", err)
		}
		mimeType := strings.TrimSpace(ref.MIMEType)
		if mimeType == "" {
			mimeType = dataURLMime(ref.DataURL)
		}
		ext := assets.ExtForMime(mimeType)
		if ext == "" {
			ext = ".mp4"
		}
		tmp, err := os.CreateTemp("", "vivat-ref-video-*"+ext)
		if err != nil {
			if host != nil {
				host.Close()
			}
			return err
		}
		tmpName := tmp.Name()
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(tmpName)
			if werr == nil {
				werr = cerr
			}
			if host != nil {
				host.Close()
			}
			return fmt.Errorf("write reference video: %w", werr)
		}
		probe, perr := recording.ProbeMedia(tmpName)
		if perr != nil || !probe.HasAudio {
			_ = os.Remove(tmpName)
			continue // already silent (or unreadable; leave it to upstream validation)
		}
		muteOpts := recording.MuteOptions{Timeout: 5 * time.Minute}
		var res *recording.MuteResult
		var merr error
		if DaemonMute != nil {
			if r, handled, derr := DaemonMute(ctx, tmpName, muteOpts); handled {
				res, merr = r, derr
			}
		}
		if res == nil && merr == nil {
			if host == nil {
				h, herr := render.New()
				if herr != nil {
					_ = os.Remove(tmpName)
					return fmt.Errorf("muteVideoRefs needs the system Chromium render host: %w", herr)
				}
				host = h
			}
			res, merr = recording.Mute(ctx, host, tmpName, muteOpts)
		}
		_ = os.Remove(tmpName)
		if merr != nil {
			if host != nil {
				host.Close()
			}
			return fmt.Errorf("mute reference video: %w", merr)
		}
		muted, rerr := os.ReadFile(res.Path)
		if rerr != nil {
			host.Close()
			return fmt.Errorf("read muted reference video: %w", rerr)
		}
		newExt := assets.ExtForMime(res.Mime)
		if newExt == "" {
			newExt = ".mp4"
		}
		name := strings.TrimSpace(ref.Name)
		if name == "" {
			name = "reference"
		}
		ref.Name = strings.TrimSuffix(name, filepath.Ext(name)) + newExt
		ref.MIMEType = res.Mime
		ref.DataURL = EncodeDataURL(res.Mime, muted)
		if ref.Metadata == nil {
			ref.Metadata = map[string]any{}
		}
		sum := sha256.Sum256(muted)
		ref.Metadata[protocol.MediaContentSHA256Key] = hex.EncodeToString(sum[:])
	}
	if host != nil {
		host.Close()
	}
	return nil
}
