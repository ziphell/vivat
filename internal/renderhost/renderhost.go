// Package renderhost keeps one headless-browser render host warm for the CLI.
//
// A short-lived CLI command cannot reuse the browser it started: the process
// exits and the next `vivat timeline export` cold-starts Edge again (browser
// launch, page load, video-encoder init). This package runs that render work
// in a small per-user daemon instead (client /
// daemon split:
//
//   - a sidecar file in $VIVAT_HOME names the daemon (port, token, pid and the
//     identity of the executable that started it);
//   - the CLI ensures the daemon (spawn when missing, restart when the binary
//     changed, clean stale files), sends the render request, and on any
//     transport problem silently falls back to in-process rendering — the
//     result is the same either way;
//   - the daemon serves snapshot / export / storyboard over loopback HTTP with
//     a bearer token, and exits after an idle period
//     ($VIVAT_RENDER_DAEMON_IDLE, default 10m).
//
// Set VIVAT_RENDER_DAEMON=0 (or off) to disable the daemon entirely.
package renderhost

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/pathx"
	"github.com/vivat-ai/vivat/internal/recording"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/timeline"
	"github.com/vivat-ai/vivat/internal/version"
)

// Protocol is bumped whenever the request/response shapes or sidecar change.
const Protocol = 1

const (
	envDisable  = "VIVAT_RENDER_DAEMON"
	envIdle     = "VIVAT_RENDER_DAEMON_IDLE"
	defaultIdle = 10 * time.Minute
)

// Sidecar is the daemon's public descriptor, written to
// $VIVAT_HOME/render-host.json once the listener is up.
type Sidecar struct {
	Protocol  int    `json:"protocol"`
	Port      int    `json:"port"`
	Token     string `json:"token"`
	PID       int    `json:"pid"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Exe       string `json:"exe"`
	ExeSize   int64  `json:"exeSize"`
	ExeMod    int64  `json:"exeMod"` // executable mtime (unix nanos)
	StartedAt string `json:"startedAt"`
}

// SnapshotMeta is the metadata half of a snapshot response.
type SnapshotMeta struct {
	Mime     string   `json:"mime,omitempty"`
	Width    int      `json:"width,omitempty"`
	Height   int      `json:"height,omitempty"`
	At       float64  `json:"at,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// ExportMeta is the metadata half of an export response.
type ExportMeta struct {
	Mime      string   `json:"mime,omitempty"`
	Container string   `json:"container,omitempty"`
	Bytes     int      `json:"bytes,omitempty"`
	Chunks    int      `json:"chunks,omitempty"`
	Duration  float64  `json:"duration,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	Width     int      `json:"width,omitempty"`
	Height    int      `json:"height,omitempty"`
	FPS       float64  `json:"fps,omitempty"`
	Bitrate   int      `json:"bitrate,omitempty"`
	Quality   string   `json:"quality,omitempty"`
	// Loudness is what the rendered sound came out as when a LUFS target was asked for.
	Loudness *timeline.ExportLoudness `json:"loudness,omitempty"`
}

// StoryboardMeta is the metadata half of a storyboard response.
type StoryboardMeta struct {
	Mime     string    `json:"mime,omitempty"`
	Width    int       `json:"width,omitempty"`
	Height   int       `json:"height,omitempty"`
	Columns  int       `json:"columns,omitempty"`
	Times    []float64 `json:"times,omitempty"`
	Warnings []string  `json:"warnings,omitempty"`
}

// ShotMeta is the metadata half of a shot response.
type ShotMeta struct {
	Mime string `json:"mime,omitempty"`
}

// response is the JSON metadata frame of every daemon answer. The binary
// payload (image or media bytes) follows the frame. JSON-only ops carry their
// result in Result; sheet ops carry the metadata in Sheet and the PNG bytes in
// the payload.
type response struct {
	OK         bool                   `json:"ok"`
	Error      string                 `json:"error,omitempty"`
	Snapshot   *SnapshotMeta          `json:"snapshot,omitempty"`
	Export     *ExportMeta            `json:"export,omitempty"`
	Storyboard *StoryboardMeta        `json:"storyboard,omitempty"`
	Sheet      *recording.SheetResult `json:"sheet,omitempty"`
	Shot       *ShotMeta              `json:"shot,omitempty"`
	Result     json.RawMessage        `json:"result,omitempty"`
}

// transportError marks failures to reach/read the daemon (as opposed to an
// error the daemon reported): only transport errors trigger a respawn retry.
type transportError struct{ err error }

func (e *transportError) Error() string { return e.err.Error() }
func (e *transportError) Unwrap() error { return e.err }

// sidecarPath is $VIVAT_HOME/render-host.json.
func sidecarPath() string {
	return filepath.Join(config.Home(), "render-host.json")
}

// spawnLockPath is the cross-process mutex that serializes daemon spawning:
// several CLI commands starting at the same time must not each spawn a daemon
// only for all but the last to exit on the sidecar-ownership check.
func spawnLockPath() string {
	return filepath.Join(config.Home(), "render-host.lock")
}

// acquireSpawnLock takes the spawn mutex, waiting (polling) until another
// spawner releases it or ctx ends.
func acquireSpawnLock(ctx context.Context) (release func(), err error) {
	if merr := os.MkdirAll(config.Home(), 0o755); merr != nil {
		return nil, merr
	}
	fl := flock.New(spawnLockPath())
	ok, lerr := fl.TryLockContext(ctx, daemonPollPeriod)
	if lerr != nil {
		_ = fl.Close()
		return nil, lerr
	}
	if !ok {
		_ = fl.Close()
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, errors.New("render host spawn lock busy")
	}
	return func() {
		_ = fl.Unlock()
		_ = fl.Close()
	}, nil
}

// Disabled reports whether the render daemon is turned off by environment.
func Disabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envDisable))) {
	case "0", "off", "false", "no":
		return true
	}
	return false
}

func idleTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(envIdle))
	if raw == "" {
		return defaultIdle
	}
	if raw == "0" || strings.EqualFold(raw, "off") {
		return 0
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	return defaultIdle
}

func absPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	if abs, err := pathx.Abs(p); err == nil {
		return abs
	}
	return p
}

func currentIdentity() (Sidecar, error) {
	exe, err := os.Executable()
	if err != nil {
		return Sidecar{}, err
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	info, err := os.Stat(exe)
	if err != nil {
		return Sidecar{}, err
	}
	return Sidecar{
		Protocol: Protocol,
		Version:  version.Version,
		Commit:   version.Commit,
		Exe:      exe,
		ExeSize:  info.Size(),
		ExeMod:   info.ModTime().UnixNano(),
	}, nil
}

// matches reports whether the daemon described by s is the one this binary wants.
func (s Sidecar) matches(want Sidecar) bool {
	return s.Protocol == want.Protocol && s.Version == want.Version && s.Commit == want.Commit &&
		s.Exe == want.Exe && s.ExeSize == want.ExeSize && s.ExeMod == want.ExeMod &&
		s.Port > 0 && s.Token != ""
}

func readSidecar() (Sidecar, bool) {
	raw, err := os.ReadFile(sidecarPath())
	if err != nil {
		return Sidecar{}, false
	}
	var sc Sidecar
	if json.Unmarshal(raw, &sc) != nil {
		return Sidecar{}, false
	}
	return sc, true
}

func writeSidecar(sc Sidecar) error {
	raw, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	path := sidecarPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + fmt.Sprintf(".%d.tmp", os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// removeSidecarIfOwner deletes the sidecar only when it still names token, so
// a stale cleanup never removes a newer daemon's file.
func removeSidecarIfOwner(token string) {
	if token == "" {
		return
	}
	if sc, ok := readSidecar(); ok && sc.Token == token {
		_ = os.Remove(sidecarPath())
	}
}

func sidecarOwnedBy(token string) bool {
	sc, ok := readSidecar()
	return ok && sc.Token == token
}

func isTestBinary(exe string) bool {
	lower := strings.ToLower(exe)
	return strings.HasSuffix(lower, ".test") || strings.HasSuffix(lower, ".test.exe")
}

// Overridable in tests.
var (
	spawnProcess     = spawnDetached
	daemonStartWait  = 8 * time.Second
	daemonPollPeriod = 25 * time.Millisecond
)

var renderHTTPClient = &http.Client{
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 500 * time.Millisecond}).DialContext,
		Proxy:       nil,
	},
}

func ensureDaemon(ctx context.Context) (*Sidecar, error) {
	want, err := currentIdentity()
	if err != nil {
		return nil, err
	}
	if sc, ok := readSidecar(); ok {
		if sc.matches(want) {
			return &sc, nil
		}
		// Built from another binary (upgrade/rebuild): ask it to stop, then respawn.
		stopDaemon(sc)
	}
	if isTestBinary(want.Exe) {
		// Never exec a `go test` binary as the daemon.
		return nil, errors.New("render host is not spawned from test binaries")
	}
	// One spawner at a time: a concurrent CLI waits on the spawn lock and then
	// picks up the sidecar the winner wrote, instead of spawning its own daemon
	// (which would only exit on the sidecar-ownership check).
	release, lerr := acquireSpawnLock(ctx)
	if lerr != nil {
		return nil, lerr
	}
	defer release()
	// Another process may have started the daemon while we waited for the lock.
	if sc, ok := readSidecar(); ok && sc.matches(want) {
		return &sc, nil
	}
	_ = os.Remove(sidecarPath())
	if err := spawnProcess(want.Exe, []string{"__render-host"}); err != nil {
		return nil, fmt.Errorf("start render host: %w", err)
	}
	deadline := time.Now().Add(daemonStartWait)
	for time.Now().Before(deadline) {
		if sc, ok := readSidecar(); ok && sc.matches(want) {
			return &sc, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(daemonPollPeriod):
		}
	}
	return nil, errors.New("render host did not become ready")
}

// stopDaemon asks a running daemon to exit (used when the binary changed).
func stopDaemon(sc Sidecar) {
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/shutdown", sc.Port), nil)
	if err == nil {
		req.Header.Set("Authorization", "Bearer "+sc.Token)
		client := &http.Client{Timeout: 800 * time.Millisecond}
		if resp, derr := client.Do(req); derr == nil {
			_ = resp.Body.Close()
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, derr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sc.Port), 100*time.Millisecond)
		if derr != nil {
			return
		}
		_ = conn.Close()
		time.Sleep(50 * time.Millisecond)
	}
}

func postRender(ctx context.Context, sc *Sidecar, op string, options any) (*response, []byte, error) {
	body, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/render/%s", sc.Port, op)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+sc.Token)
	resp, err := renderHTTPClient.Do(req)
	if err != nil {
		return nil, nil, &transportError{err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, nil, fmt.Errorf("render host HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	raw, payload, err := readFrame(resp.Body)
	if err != nil {
		return nil, nil, &transportError{err}
	}
	var out response
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, nil, &transportError{err}
	}
	return &out, payload, nil
}

// renderCall runs one render op on the daemon. A transport failure means the
// daemon went away (idle exit, crash, rebuild): the sidecar is dropped and the
// call is retried once on a fresh daemon.
func renderCall(ctx context.Context, op string, options any) (*response, []byte, error) {
	sc, err := ensureDaemon(ctx)
	if err != nil {
		return nil, nil, err
	}
	resp, payload, err := postRender(ctx, sc, op, options)
	if err == nil {
		return resp, payload, nil
	}
	var te *transportError
	if !errors.As(err, &te) || ctx.Err() != nil {
		return nil, nil, err
	}
	removeSidecarIfOwner(sc.Token)
	sc2, serr := ensureDaemon(ctx)
	if serr != nil {
		return nil, nil, serr
	}
	resp, payload, err2 := postRender(ctx, sc2, op, options)
	if err2 != nil {
		return nil, nil, err2
	}
	return resp, payload, nil
}

// TrySnapshot renders a frame through the warm render host.
// handled=false means the daemon could not be used — run in-process instead.
func TrySnapshot(ctx context.Context, opts timeline.SnapshotOptions) (*timeline.SnapshotResult, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	opts.DocumentPath = absPath(opts.DocumentPath)
	base := opts.Timeout
	if base <= 0 {
		base = 60 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, base+30*time.Second)
	defer cancel()
	resp, payload, err := renderCall(callCtx, "snapshot", opts)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, true, cerr
		}
		return nil, false, nil
	}
	var partial *timeline.SnapshotResult
	if m := resp.Snapshot; m != nil {
		partial = &timeline.SnapshotResult{Mime: m.Mime, Width: m.Width, Height: m.Height, Warnings: m.Warnings, At: m.At}
	}
	if !resp.OK {
		return partial, true, errors.New(resp.Error)
	}
	if resp.Snapshot == nil {
		return nil, false, nil
	}
	partial.Image = payload
	return partial, true, nil
}

// TryExport renders the timeline through the warm render host.
func TryExport(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	opts.DocumentPath = absPath(opts.DocumentPath)
	opts.Doc = nil // the daemon loads the document from the (absolute) path
	return tryExportCall(ctx, normalizeExportPaths(opts))
}

// TryExportDoc renders an in-memory document (timeline.ExportOptions.Doc)
// through the warm render host — used by timeline-free atomic operations.
func TryExportDoc(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	if opts.Doc == nil {
		return TryExport(ctx, opts)
	}
	opts.DocumentPath = absPath(opts.DocumentPath)
	return tryExportCall(ctx, normalizeExportPaths(opts))
}

// normalizeExportPaths makes the file paths carried in export options absolute
// so the daemon (which may run in another working directory) writes them where
// the caller expects.
func normalizeExportPaths(opts timeline.ExportOptions) timeline.ExportOptions {
	if strings.TrimSpace(opts.OutFile) != "" {
		opts.OutFile = absPath(opts.OutFile)
	}
	if strings.TrimSpace(opts.ProgressFile) != "" {
		opts.ProgressFile = absPath(opts.ProgressFile)
	}
	return opts
}

func tryExportCall(ctx context.Context, opts timeline.ExportOptions) (*timeline.ExportResult, bool, error) {
	base := opts.Timeout
	if base <= 0 {
		base = 30 * time.Minute
	}
	callCtx, cancel := context.WithTimeout(ctx, base+60*time.Second)
	defer cancel()
	resp, payload, err := renderCall(callCtx, "export", opts)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, true, cerr
		}
		return nil, false, nil
	}
	if !resp.OK {
		return nil, true, errors.New(resp.Error)
	}
	m := resp.Export
	if m == nil {
		return nil, false, nil
	}
	path := ""
	if strings.TrimSpace(opts.OutFile) != "" {
		path = opts.OutFile
	}
	return &timeline.ExportResult{
		Data: payload, Path: path, Mime: m.Mime, Container: m.Container, Bytes: m.Bytes, Chunks: m.Chunks,
		Duration: m.Duration, Warnings: m.Warnings, Width: m.Width, Height: m.Height, FPS: m.FPS,
		Bitrate: m.Bitrate, Quality: m.Quality, Loudness: m.Loudness,
	}, true, nil
}

// TryShot renders a local HTML page to PNG/JPEG bytes through the warm render
// host (browser shot). handled=false means the daemon could not be used —
// render in-process instead.
func TryShot(ctx context.Context, opts render.ShotOptions) ([]byte, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	opts.HTMLPath = absPath(opts.HTMLPath)
	base := opts.Timeout
	if base <= 0 {
		base = 45 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, base+30*time.Second)
	defer cancel()
	resp, payload, err := renderCall(callCtx, "shot", shotReq{
		HTMLPath: opts.HTMLPath, HTML: opts.HTML, Width: opts.Width, Height: opts.Height,
		Format: opts.Format, WaitJS: opts.WaitJS, Timeout: opts.Timeout,
	})
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, true, cerr
		}
		return nil, false, nil
	}
	if !resp.OK {
		return nil, true, errors.New(resp.Error)
	}
	if resp.Shot == nil {
		return nil, false, nil
	}
	return payload, true, nil
}

// TryStoryboard renders a contact sheet through the warm render host.
func TryStoryboard(ctx context.Context, opts timeline.StoryboardOptions) (*timeline.StoryboardResult, bool, error) {
	if Disabled() {
		return nil, false, nil
	}
	opts.DocumentPath = absPath(opts.DocumentPath)
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Minute+60*time.Second)
	defer cancel()
	resp, payload, err := renderCall(callCtx, "storyboard", opts)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, true, cerr
		}
		return nil, false, nil
	}
	if !resp.OK {
		return nil, true, errors.New(resp.Error)
	}
	m := resp.Storyboard
	if m == nil {
		return nil, false, nil
	}
	return &timeline.StoryboardResult{
		Image: payload, Mime: m.Mime, Width: m.Width, Height: m.Height, Columns: m.Columns,
		Times: m.Times, Warnings: m.Warnings,
	}, true, nil
}

func randomToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// writeFrame writes an 8-byte big-endian metadata length, the JSON metadata
// and the raw payload bytes.
func writeFrame(w io.Writer, meta any, payload []byte) error {
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	var hdr [8]byte
	binary.BigEndian.PutUint64(hdr[:], uint64(len(raw)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func readFrame(r io.Reader) ([]byte, []byte, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, nil, err
	}
	n := binary.BigEndian.Uint64(hdr[:])
	if n > 8<<20 {
		return nil, nil, errors.New("render host: oversized metadata frame")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(r, raw); err != nil {
		return nil, nil, err
	}
	payload, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	return raw, payload, nil
}
