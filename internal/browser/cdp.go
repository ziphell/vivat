package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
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

type session struct {
	cmd         *exec.Cmd
	userDataDir string
	browserWS   string
	httpBase    string
	stderrDone  chan struct{}
}

func (s *session) close() {
	if s == nil {
		return
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
	}
	if s.stderrDone != nil {
		select {
		case <-s.stderrDone:
		case <-time.After(2 * time.Second):
		}
	}
	if s.userDataDir != "" {
		_ = os.RemoveAll(s.userDataDir)
	}
}

// launch starts a headless Chromium with a private profile and waits for its
// DevTools endpoint.
func launch(ctx context.Context, browserPath string) (*session, error) {
	dir, err := os.MkdirTemp("", "vivat-browser-*")
	if err != nil {
		return nil, err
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
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	args = append(args, "about:blank")

	cmd := exec.CommandContext(ctx, browserPath, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("launch %s: %w", browserPath, err)
	}
	s := &session{cmd: cmd, userDataDir: dir, stderrDone: make(chan struct{})}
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
			s.close()
			return nil, fmt.Errorf("invalid DevTools endpoint %q", wsURL)
		}
		s.httpBase = "http://" + parsed.Host
		return s, nil
	case <-time.After(20 * time.Second):
		s.close()
		return nil, fmt.Errorf("browser did not expose a DevTools endpoint in time: %s", browserPath)
	case <-ctx.Done():
		s.close()
		return nil, ctx.Err()
	}
}

// newPageTarget asks the DevTools HTTP endpoint for a fresh page target and
// returns its WebSocket debugger URL.
func newPageTarget(ctx context.Context, httpBase string) (string, error) {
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
		return "", err
	}
	if resp.StatusCode == http.StatusMethodNotAllowed {
		_ = resp.Body.Close()
		resp, err = try(http.MethodGet)
		if err != nil {
			return "", err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("DevTools /json/new returned HTTP %d", resp.StatusCode)
	}
	var target struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&target); err != nil {
		return "", err
	}
	if target.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("DevTools target has no webSocketDebuggerUrl")
	}
	return target.WebSocketDebuggerURL, nil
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
	s, err := launch(ctx, browserPath)
	if err != nil {
		return nil, err
	}
	defer s.close()
	wsURL, err := newPageTarget(ctx, s.httpBase)
	if err != nil {
		return nil, err
	}
	conn, err := dialCDP(wsURL)
	if err != nil {
		return nil, err
	}
	defer conn.close()
	// WebCodecs requires a secure context; about:blank is not one. Load a local
	// file:// probe page (file URLs are potentially trustworthy in Chromium).
	probePath := filepath.Join(s.userDataDir, "probe.html")
	if err := os.WriteFile(probePath, []byte("<!doctype html><meta charset=\"utf-8\"><title>vivat probe</title>"), 0o600); err != nil {
		return nil, err
	}
	if _, err := conn.call(ctx, "Page.navigate", map[string]any{"url": fileURL(probePath)}); err != nil {
		return nil, err
	}
	for i := 0; i < 100; i++ {
		if state, err := conn.evalString(ctx, "document.readyState"); err == nil && state == "complete" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	raw, err := conn.evalString(ctx, probeScript)
	if err != nil {
		return nil, err
	}
	var caps Capabilities
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		return nil, fmt.Errorf("decode probe result: %w (%s)", err, raw)
	}
	return &caps, nil
}

// fileURL converts an absolute path to a file:// URL (Windows drive paths too).
func fileURL(abs string) string {
	p := filepath.ToSlash(abs)
	if strings.HasPrefix(p, "/") {
		return "file://" + p
	}
	return "file:///" + p
}

var _ = net.JoinHostPort
