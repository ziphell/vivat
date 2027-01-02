package timeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/render"
)

// AudioLevelsResult is the RMS envelope of a decoded audio file, plus its
// BS.1770 loudness when the caller asked for it (AudioLoudness).
type AudioLevelsResult struct {
	OK            bool            `json:"ok"`
	Message       string          `json:"message,omitempty"`
	Duration      float64         `json:"duration"`
	BucketSeconds float64         `json:"bucketSeconds"`
	RMS           []float64       `json:"rms"`
	Loudness      *LoudnessReport `json:"loudness,omitempty"`
}

const audioLevelsPageHTML = `<!doctype html>
<html><head><meta charset="utf-8"></head><body>
<script src="/loudness.js"></script>
<script src="/levels.js"></script>
</body></html>`

const audioLevelsJS = `
window.__audioLevels = async function (path, bucketSeconds, withLoudness, fromSeconds, toSeconds) {
  try {
    const res = await fetch('/file?path=' + encodeURIComponent(path));
    if (!res.ok) return { ok: false, message: 'read file: HTTP ' + res.status };
    const buf = await res.arrayBuffer();
    const Ctx = window.AudioContext || window.webkitAudioContext;
    if (!Ctx) return { ok: false, message: 'this window has no WebAudio' };
    const ctx = new Ctx();
    let audio;
    try {
      audio = await ctx.decodeAudioData(buf.slice(0));
    } finally {
      try { ctx.close(); } catch (e) {}
    }
    const sr = audio.sampleRate;
    const len = audio.length;
    const channels = Math.min(2, audio.numberOfChannels);
    const step = Math.max(1, Math.round(sr * bucketSeconds));
    const count = Math.max(1, Math.ceil(len / step));
    const data = [];
    for (let c = 0; c < channels; c++) data.push(audio.getChannelData(c));
    const rms = new Array(count);
    for (let i = 0; i < count; i++) {
      const from = i * step;
      const to = Math.min(len, from + step);
      let sum = 0;
      let n = 0;
      for (let c = 0; c < channels; c++) {
        const d = data[c];
        for (let j = from; j < to; j++) { const v = d[j]; sum += v * v; n++; }
      }
      rms[i] = n > 0 ? Math.sqrt(sum / n) : 0;
    }
    var answer = { ok: true, duration: len / sr, bucketSeconds: step / sr, rms: rms };
    // Loudness reads samples (K-weighting, true peak), so it is measured here while they are held.
    if (withLoudness && typeof window.__measureLoudness === 'function') {
      answer.loudness = window.__measureLoudness(data, sr, fromSeconds || 0, toSeconds || 0);
    }
    return answer;
  } catch (e) {
    return { ok: false, message: String(e) };
  }
};
`

// AudioLevels decodes an audio file in the headless Chromium (WebAudio) and
// returns its RMS envelope at bucketSeconds resolution. The browser is started
// lazily by the render host on first use.
func AudioLevels(ctx context.Context, host *render.Host, path string, bucketSeconds float64) (*AudioLevelsResult, error) {
	return audioLevelsPage(ctx, host, path, bucketSeconds, false, 0, 0)
}

// LoudnessOptions selects the seconds measured; both 0 mean the whole source.
type LoudnessOptions struct {
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to,omitempty"`
}

// AudioLoudness decodes a source the same way and measures its BS.1770 loudness
// (integrated LUFS, true peak dBTP, max short-term, range) from the samples it
// already holds. The envelope comes back too, unread.
func AudioLoudness(ctx context.Context, host *render.Host, path string, opts LoudnessOptions) (*AudioLevelsResult, error) {
	from, to := opts.From, opts.To
	if from < 0 {
		from = 0
	}
	if to < 0 {
		to = 0
	}
	return audioLevelsPage(ctx, host, path, 0.01, true, from, to)
}

func audioLevelsPage(ctx context.Context, host *render.Host, path string, bucketSeconds float64, withLoudness bool, fromSeconds, toSeconds float64) (*AudioLevelsResult, error) {
	if host == nil {
		return nil, errors.New("audio levels need the render host (Chromium)")
	}
	if bucketSeconds <= 0 {
		bucketSeconds = 0.01
	}
	abs := path
	if a, aerr := pathx.Abs(path); aerr == nil {
		abs = a
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start audio page server: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(audioLevelsPageHTML))
	})
	mux.HandleFunc("/levels.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(audioLevelsJS))
	})
	mux.HandleFunc("/loudness.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write([]byte(audioLoudnessJS))
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if strings.TrimSpace(p) == "" {
			http.Error(w, "missing path", http.StatusBadRequest)
			return
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			http.Error(w, rerr.Error(), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(data)
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	timeout := 60 * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	sess, err := host.Session(ctx)
	if err != nil {
		return nil, err
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if err := page.Navigate(ctx, base+"/page.html"); err != nil {
		return nil, err
	}
	if err := page.WaitReady(ctx); err != nil {
		return nil, err
	}
	if err := page.WaitFor(ctx, "typeof window.__audioLevels === 'function'"); err != nil {
		return nil, err
	}
	pathJSON, _ := json.Marshal(abs)
	raw, err := page.Eval(ctx, fmt.Sprintf("window.__audioLevels(%s, %s, %t, %s, %s)", pathJSON, jsonFloat(bucketSeconds), withLoudness, jsonFloat(fromSeconds), jsonFloat(toSeconds)))
	if err != nil {
		return nil, err
	}
	var result AudioLevelsResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("decode audio levels: %w (%s)", err, truncate(raw, 300))
	}
	if !result.OK {
		return &result, fmt.Errorf("decode audio: %s", firstNonEmpty(result.Message, "unknown error"))
	}
	return &result, nil
}

func jsonFloat(v float64) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// HostAudioLevels adapts AudioLevels to the ApplyOptions callback shape.
func HostAudioLevels(host *render.Host) func(path string, bucketSeconds float64) (*AudioLevelsResult, error) {
	return func(path string, bucketSeconds float64) (*AudioLevelsResult, error) {
		return AudioLevels(context.Background(), host, path, bucketSeconds)
	}
}

// WarmAudioLevels, when set (by the CLI wiring in internal/cli), runs audio
// level decoding on the warm render daemon. handled=false means the daemon
// could not be used and ApplyServices falls back to an in-process host.
// It is a hook because renderhost imports timeline and not the other way round.
var WarmAudioLevels func(ctx context.Context, path string, bucketSeconds float64) (*AudioLevelsResult, bool, error)

// ApplyServices builds ApplyOptions for a host process: media probing is
// always available, audio levels come from the warm render daemon when wired
// (else a lazily created Chromium render host, only started when an op
// actually needs audio). Call the returned close function when the batch is
// done.
func ApplyServices(baseDir string) (ApplyOptions, func()) {
	opts := ApplyOptions{BaseDir: baseDir, Probe: ProbeFile}
	var host *render.Host
	var hostErr error
	tried := false
	opts.AudioLevels = func(path string, bucketSeconds float64) (*AudioLevelsResult, error) {
		if WarmAudioLevels != nil {
			if res, handled, err := WarmAudioLevels(context.Background(), path, bucketSeconds); handled {
				return res, err
			}
		}
		if !tried {
			tried = true
			host, hostErr = render.New()
		}
		if hostErr != nil {
			return nil, hostErr
		}
		return AudioLevels(context.Background(), host, path, bucketSeconds)
	}
	closer := func() {
		if host != nil {
			host.Close()
		}
	}
	return opts, closer
}
