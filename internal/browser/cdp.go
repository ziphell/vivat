package browser

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"github.com/gorilla/websocket"
)

// Capabilities is the result of the Chromium feature probe.
type Capabilities struct {
	UA              string `json:"ua"`
	VideoEncoder    bool   `json:"videoEncoder"`
	AudioEncoder    bool   `json:"audioEncoder"`
	H264            bool   `json:"h264"`
	AAC             bool   `json:"aac"`
	OffscreenCanvas bool   `json:"offscreenCanvas"`
}

const probeScript = `(async () => {
  const out = {
    ua: navigator.userAgent,
    videoEncoder: typeof VideoEncoder === 'function',
    audioEncoder: typeof AudioEncoder === 'function',
    offscreenCanvas: typeof OffscreenCanvas === 'function',
    h264: false,
    aac: false,
  };
  try {
    if (out.videoEncoder) {
      const r = await VideoEncoder.isConfigSupported({ codec: 'avc1.42E01E', width: 640, height: 360, bitrate: 1000000, framerate: 30 });
      out.h264 = Boolean(r && r.supported);
    }
  } catch (e) {}
  try {
    if (out.audioEncoder) {
      const r = await AudioEncoder.isConfigSupported({ codec: 'mp4a.40.2', sampleRate: 48000, numberOfChannels: 2, bitrate: 128000 });
      out.aac = Boolean(r && r.supported);
    }
  } catch (e) {}
  return JSON.stringify(out);
})()`

// Session is a launched headless Chromium process with a private profile.
type Session struct {
	cmd         *exec.Cmd
	userDataDir string
	// keepProfile is set when userDataDir is the shared fixed profile
	// directory: Close leaves it in place (and releases profileLock) so the
	// next session reuses it instead of leaking a new copy per launch.
	keepProfile bool
	profileLock *flock.Flock
	browserWS   string
	httpBase    string
	stderrDone  chan struct{}
	done        chan struct{}
	jobHandle   uintptr // Windows kill-on-close job holding the browser tree
	closeOnce   sync.Once
}

// FixedProfileDir is the user-data dir reused by browser sessions. It is a
// single fixed path (not a fresh MkdirTemp per launch): a browser whose owner
// is killed can leave its profile behind without piling up copies in %TEMP%.
// Only one live session may own it; see acquireProfileDir.
func FixedProfileDir() string {
	return filepath.Join(os.TempDir(), "vivat-browser")
}

// acquireProfileDir returns the user-data dir for a new browser session and
// the lock that keeps other sessions out of it.
//
// The shared fixed directory is preferred. When another live session already
// holds it (parallel CLI runs while the daemon has a browser open), the
// caller gets a one-off temp directory instead — and the lock stays nil so
// Close removes it. Either way no random directory outlives its session.
func acquireProfileDir() (dir string, lock *flock.Flock, err error) {
	fixed := FixedProfileDir()
	fl := flock.New(fixed + ".lock")
	if ok, lerr := fl.TryLock(); lerr == nil && ok {
		if merr := os.MkdirAll(fixed, 0o700); merr == nil {
			return fixed, fl, nil
		}
		_ = fl.Unlock()
	}
	_ = fl.Close()
	dir, err = os.MkdirTemp("", "vivat-browser-*")
	return dir, nil, err
}

// Open launches headless Chromium at browserPath (typically Resolve().Path)
// with a user-data dir (the shared fixed one when free) and a random DevTools
// port.
func Open(ctx context.Context, browserPath string) (*Session, error) {
	dir, lock, err := acquireProfileDir()
	if err != nil {
		return nil, err
	}
	releaseDir := func() {
		if lock != nil {
			_ = lock.Unlock()
			_ = lock.Close()
			return
		}
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
	args := []string{
		"--headless=new",
		"--remote-debugging-port=0",
		"--user-data-dir=" + dir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-sync",
		"--mute-audio",
		"--window-size=1280,720",
		// Edge 154+ (Chromium issue 541310282) calls LogonUser with an
		// invalid password for the current user on every new browser root
		// process. Each call records a failed logon (event 4625) and, with
		// an account-lockout policy, repeated launches lock the local
		// Windows account (event 4740). Turning this feature off stops the
		// probe: verified on Edge 159 headless — one 4625 per launch without
		// the flag, none with it.
		"--disable-features=AutofillAiWalletPrivatePasses",
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	args = append(args, "about:blank")

	// The browser process outlives the call that launched it (callers create a
	// per-render timeout context), so it must not be bound to ctx. ctx only
	// bounds the startup wait below; Session.Close stops the process.
	cmd := exec.Command(browserPath, args...)
	cmd.SysProcAttr = browserSysProcAttr()
	stderr, err := cmd.StderrPipe()
	if err != nil {
		releaseDir()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		releaseDir()
		return nil, fmt.Errorf("launch %s: %w", browserPath, err)
	}
	s := &Session{cmd: cmd, userDataDir: dir, keepProfile: lock != nil, profileLock: lock, stderrDone: make(chan struct{}), done: make(chan struct{}), jobHandle: browserJobForProcess(cmd.Process.Pid)}
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()
	found := make(chan string, 1)
	go func() {
		defer close(s.stderrDone)
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if i := strings.Index(line, "DevTools listening on ws://"); i >= 0 {
				select {
				case found <- strings.TrimSpace(line[i+len("DevTools listening on "):]):
				default:
				}
			}
		}
	}()
	select {
	case wsURL := <-found:
		s.browserWS = wsURL
		parsed, perr := url.Parse(wsURL)
		if perr != nil || parsed.Host == "" {
			s.Close()
			return nil, fmt.Errorf("invalid DevTools endpoint %q", wsURL)
		}
		s.httpBase = "http://" + parsed.Host
		return s, nil
	case <-time.After(20 * time.Second):
		s.Close()
		return nil, fmt.Errorf("browser did not expose a DevTools endpoint in time: %s", browserPath)
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	}
}

// HTTPBase returns the DevTools HTTP endpoint, e.g. http://127.0.0.1:54321.
func (s *Session) HTTPBase() string { return s.httpBase }

// UserDataDir returns the session's temporary profile directory.
func (s *Session) UserDataDir() string { return s.userDataDir }

// BrowserWS returns the browser-level DevTools websocket URL.
func (s *Session) BrowserWS() string { return s.browserWS }

// Alive reports whether the browser process is still running.
func (s *Session) Alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Close kills the browser process and removes its temporary profile.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		if s.done != nil {
			select {
			case <-s.done:
			case <-time.After(3 * time.Second):
			}
		}
		if s.stderrDone != nil {
			select {
			case <-s.stderrDone:
			case <-time.After(2 * time.Second):
			}
		}
		// Closing the job terminates any browser helper process that is still
		// around and releases its locks on the profile directory.
		closeBrowserJob(s.jobHandle)
		s.jobHandle = 0
		if s.profileLock != nil {
			_ = s.profileLock.Unlock()
			_ = s.profileLock.Close()
			s.profileLock = nil
		}
		if s.userDataDir != "" && !s.keepProfile {
			_ = os.RemoveAll(s.userDataDir)
		}
	})
}

// Page is one DevTools page target driven over its own websocket.
type Page struct {
	conn     *cdpConn
	httpBase string
	targetID string
}

// NewPage opens a fresh about:blank page target and attaches to it.
func (s *Session) NewPage(ctx context.Context) (*Page, error) {
	wsURL, targetID, err := newPageTarget(ctx, s.httpBase)
	if err != nil {
		return nil, err
	}
	conn, err := dialCDP(wsURL)
	if err != nil {
		if targetID != "" {
			closePageTarget(s.httpBase, targetID, 2*time.Second)
		}
		return nil, err
	}
	return &Page{conn: conn, httpBase: s.httpBase, targetID: targetID}, nil
}

// Close disconnects from the page target and closes the target itself, so a
// long-lived browser (render.Shared / MCP / daemon) releases the page's
// renderer memory instead of leaving dead targets behind.
func (p *Page) Close() {
	if p.httpBase != "" && p.targetID != "" {
		closePageTarget(p.httpBase, p.targetID, 3*time.Second)
	}
	if p.conn != nil {
		p.conn.close()
	}
}

// closePageTarget asks the DevTools HTTP endpoint to close the target and
// waits (bounded by timeout) until it disappears from /json/list, which means
// its renderer process and memory are being released.
func closePageTarget(httpBase, targetID string, timeout time.Duration) {
	if httpBase == "" || targetID == "" {
		return
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	client := &http.Client{Timeout: 2 * time.Second}
	if req, err := http.NewRequest(http.MethodGet, httpBase+"/json/close/"+url.PathEscape(targetID), nil); err == nil {
		if resp, rerr := client.Do(req); rerr == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}
	deadline := time.Now().Add(timeout)
	for pageTargetExists(client, httpBase, targetID) {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func pageTargetExists(client *http.Client, httpBase, targetID string) bool {
	req, err := http.NewRequest(http.MethodGet, httpBase+"/json/list", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false
	}
	var targets []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return false
	}
	for _, t := range targets {
		if t.ID == targetID {
			return true
		}
	}
	return false
}

// Navigate sends Page.navigate to rawURL.
func (p *Page) Navigate(ctx context.Context, rawURL string) error {
	_, err := p.conn.call(ctx, "Page.navigate", map[string]any{"url": rawURL})
	return err
}

// Eval evaluates a JS expression (promises are awaited) and returns the string result.
func (p *Page) Eval(ctx context.Context, expr string) (string, error) {
	return p.conn.evalString(ctx, expr)
}

// SetViewport overrides the page's device metrics (width x height, scale 1).
func (p *Page) SetViewport(ctx context.Context, width, height int) error {
	if width <= 0 || height <= 0 {
		return nil
	}
	_, err := p.conn.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false,
	})
	return err
}

// WaitReady polls document.readyState until "complete".
func (p *Page) WaitReady(ctx context.Context) error {
	for i := 0; i < 200; i++ {
		if state, err := p.Eval(ctx, "document.readyState"); err == nil && state == "complete" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	return fmt.Errorf("page did not reach readyState=complete")
}

// WaitFor polls a JS boolean expression until it evaluates to true.
func (p *Page) WaitFor(ctx context.Context, expr string) error {
	for i := 0; i < 400; i++ {
		if v, err := p.Eval(ctx, "Boolean("+expr+")"); err == nil && v == "true" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
	return fmt.Errorf("condition never became true: %s", expr)
}

// WaitFrames waits for two animation frames so canvas drawing can settle.
func (p *Page) WaitFrames(ctx context.Context) error {
	_, err := p.Eval(ctx, "new Promise(r => requestAnimationFrame(() => requestAnimationFrame(() => r('ok'))))")
	return err
}

// Screenshot captures the viewport as png (default) or jpeg bytes.
func (p *Page) Screenshot(ctx context.Context, format string) ([]byte, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "png"
	}
	if format == "jpg" {
		format = "jpeg"
	}
	raw, err := p.conn.call(ctx, "Page.captureScreenshot", map[string]any{"format": format})
	if err != nil {
		return nil, err
	}
	var out struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Data == "" {
		return nil, fmt.Errorf("screenshot returned no data")
	}
	return base64.StdEncoding.DecodeString(out.Data)
}

// ScreenshotCapturesFullViewport is true: screenshots reflect the viewport set
// via SetViewport.
const ScreenshotCapturesFullViewport = true

// newPageTarget asks the DevTools HTTP endpoint for a fresh page target and
// returns its WebSocket debugger URL and target id.
func newPageTarget(ctx context.Context, httpBase string) (string, string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	try := func(method string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, httpBase+"/json/new?"+url.QueryEscape("about:blank"), nil)
		if err != nil {
			return nil, err
		}
		return client.Do(req)
	}
	resp, err := try(http.MethodPut)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode == http.StatusMethodNotAllowed {
		_ = resp.Body.Close()
		resp, err = try(http.MethodGet)
		if err != nil {
			return "", "", err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("DevTools /json/new returned HTTP %d", resp.StatusCode)
	}
	var target struct {
		ID                   string `json:"id"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&target); err != nil {
		return "", "", err
	}
	if target.WebSocketDebuggerURL == "" {
		return "", "", fmt.Errorf("DevTools target has no webSocketDebuggerUrl")
	}
	return target.WebSocketDebuggerURL, target.ID, nil
}

type cdpConn struct {
	ws     *websocket.Conn
	nextID int
	mu     sync.Mutex
}

func dialCDP(wsURL string) (*cdpConn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	ws, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	return &cdpConn{ws: ws}, nil
}

func (c *cdpConn) close() { _ = c.ws.Close() }

// call sends one CDP command and waits for the response with the same id.
func (c *cdpConn) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	id := c.nextID
	msg := map[string]any{"id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.ws.SetReadDeadline(deadline)
		_ = c.ws.SetWriteDeadline(deadline)
	}
	if err := c.ws.WriteJSON(msg); err != nil {
		return nil, err
	}
	for {
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			return nil, err
		}
		var resp struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &resp) != nil {
			continue
		}
		if resp.ID != id {
			continue // event or unrelated response
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("CDP %s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

// evalString evaluates an expression that resolves to a string value.
func (c *cdpConn) evalString(ctx context.Context, expr string) (string, error) {
	raw, err := c.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var result struct {
		Result struct {
			Type  string `json:"type"`
			Value any    `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", err
	}
	if result.ExceptionDetails != nil {
		return "", fmt.Errorf("page exception: %s", result.ExceptionDetails.Text)
	}
	switch v := result.Result.Value.(type) {
	case string:
		return v, nil
	case nil:
		return "", nil
	default:
		data, _ := json.Marshal(v)
		return string(data), nil
	}
}

// Smoke launches the browser headless and probes WebCodecs support.
func Smoke(ctx context.Context, browserPath string, timeout time.Duration) (*Capabilities, error) {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	sess, err := Open(ctx, browserPath)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	page, err := sess.NewPage(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	// WebCodecs requires a secure context; about:blank is not one. Loopback
	// HTTP (127.0.0.1) is a secure context in Chromium, so serve the probe page
	// from a short-lived local server instead of loading file://.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	probeMux := http.NewServeMux()
	probeMux.HandleFunc("/probe.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><meta charset=\"utf-8\"><title>vivat probe</title>"))
	})
	probeSrv := &http.Server{Handler: probeMux}
	go func() { _ = probeSrv.Serve(ln) }()
	defer probeSrv.Close()
	if err := page.Navigate(ctx, "http://"+ln.Addr().String()+"/probe.html"); err != nil {
		return nil, err
	}
	if err := page.WaitReady(ctx); err != nil {
		return nil, err
	}
	raw, err := page.Eval(ctx, probeScript)
	if err != nil {
		return nil, err
	}
	var caps Capabilities
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		return nil, fmt.Errorf("decode probe result: %w (%s)", err, raw)
	}
	return &caps, nil
}
