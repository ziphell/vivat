package cli

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/proc"
	"github.com/vivat-ai/vivat/internal/server"
	"github.com/vivat-ai/vivat/internal/timeline"
)

const serveCtlFormat = "vivat.cli-serve@1"

func serveLocalHost(host string) string {
	h := strings.TrimSpace(host)
	if h == "" || h == "0.0.0.0" || h == "::" || h == "[::]" {
		return "127.0.0.1"
	}
	return strings.Trim(h, "[]")
}

func serveBaseURL(host string, port int) string {
	return "http://" + net.JoinHostPort(serveLocalHost(host), strconv.Itoa(port))
}

func serveWebURL(base, token string) string {
	if token == "" {
		return base
	}
	return base + "/?token=" + url.QueryEscape(token)
}

func serveHealthOK(base string) bool {
	cl := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := cl.Get(base + "/api/health")
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func servePasswordRequired(home string) bool {
	if strings.TrimSpace(os.Getenv("VIVAT_SERVE_PASSWORD")) != "" {
		return true
	}
	return server.ReadPasswordHash(home) != ""
}

// runningServe reports the recorded daemon and whether it answers /api/health.
func runningServe(home string) (timeline.ServeInfo, string, bool) {
	info, ok := timeline.ReadServeInfo(home)
	if !ok {
		return timeline.ServeInfo{}, "", false
	}
	base := serveBaseURL(info.Host, info.Port)
	if !serveHealthOK(base) {
		return info, base, false
	}
	return info, base, true
}

// cmdServeStatus implements `vivat serve --status`.
func cmdServeStatus(e *env, asJSON bool) int {
	home := config.Home()
	info, base, running := runningServe(home)
	if !running {
		if asJSON {
			_ = writeJSON(e.out, serveCtlFormat, map[string]any{"ok": true, "running": false})
		} else {
			fmt.Fprintln(e.out, "vivat serve is not running")
		}
		return ExitOK
	}
	token := timeline.ReadServeToken(home)
	web := serveWebURL(base, token)
	payload := map[string]any{
		"ok": true, "running": true, "format": serveCtlFormat,
		"addr": info.Addr, "port": info.Port, "pid": info.PID,
		"api": base, "webui": web, "url": web,
		"passwordRequired": servePasswordRequired(home),
	}
	if asJSON {
		_ = writeJSON(e.out, serveCtlFormat, payload)
		return ExitOK
	}
	fmt.Fprintf(e.out, "vivat serve is running (pid %d, %s)\n", info.PID, info.Addr)
	if payload["passwordRequired"] == true {
		fmt.Fprintf(e.out, "  webui: %s  (login password required)\n", base)
	} else {
		fmt.Fprintf(e.out, "  webui: %s\n", web)
	}
	fmt.Fprintf(e.out, "  api:   %s/api/status  (Authorization: Bearer <token>)\n", base)
	return ExitOK
}

// cmdServeStop implements `vivat serve --stop` (refused inside containers).
func cmdServeStop(e *env, asJSON bool) int {
	home := config.Home()
	info, base, running := runningServe(home)
	if !running {
		if info.Port > 0 {
			// Stale discovery file (process died without cleanup).
			timeline.RemoveServeInfo(home, info.PID)
		}
		if asJSON {
			_ = writeJSON(e.out, serveCtlFormat, map[string]any{"ok": true, "running": false, "stopped": false})
		} else {
			fmt.Fprintln(e.out, "vivat serve is not running")
		}
		return ExitOK
	}
	via := ""
	if token := timeline.ReadServeToken(home); token != "" {
		req, rerr := http.NewRequest(http.MethodPost, base+"/api/shutdown", nil)
		if rerr == nil {
			req.Header.Set("Authorization", "Bearer "+token)
			cl := &http.Client{Timeout: 3 * time.Second}
			if resp, derr := cl.Do(req); derr == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					via = "api"
				}
			}
		}
	}
	if via == "" && info.PID > 0 {
		if terr := proc.Terminate(info.PID); terr == nil {
			via = "signal"
		}
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if !serveHealthOK(base) {
			timeline.RemoveServeInfo(home, info.PID)
			if asJSON {
				_ = writeJSON(e.out, serveCtlFormat, map[string]any{"ok": true, "running": false, "stopped": true, "pid": info.PID, "port": info.Port, "via": via})
			} else {
				fmt.Fprintf(e.out, "stopped vivat serve (pid %d, port %d, via %s)\n", info.PID, info.Port, via)
			}
			return ExitOK
		}
		time.Sleep(100 * time.Millisecond)
	}
	msg := "could not stop vivat serve (pid " + strconv.Itoa(info.PID) + " is still answering)"
	if asJSON {
		_ = writeJSON(e.out, serveCtlFormat, map[string]any{"ok": false, "error": msg, "pid": info.PID, "port": info.Port})
	} else {
		fmt.Fprintln(e.err, msg)
	}
	return ExitError
}

// cmdServeBackground implements `vivat serve --background` (refused inside containers):
// spawns a detached `vivat serve` with the same flags, waits for health, and prints
// its WebUI URL. Idempotent: an already-running daemon is reported instead of
// starting a second one.
func cmdServeBackground(e *env, addr string, port int, tokenFlag string, noAuth bool, allowHosts string, force bool, asJSON bool) int {
	home := config.Home()
	report := func(already bool, info timeline.ServeInfo, base, logPath string) int {
		token := timeline.ReadServeToken(home)
		if noAuth {
			token = ""
		}
		pw := servePasswordRequired(home)
		web := serveWebURL(base, token)
		if asJSON {
			_ = writeJSON(e.out, serveCtlFormat, map[string]any{
				"ok": true, "format": serveCtlFormat, "mode": "background", "alreadyRunning": already,
				"addr": info.Addr, "port": info.Port, "pid": info.PID,
				"api": base, "webui": web, "url": web,
				"passwordRequired": pw, "log": logPath,
			})
			return ExitOK
		}
		state := "started"
		if already {
			state = "already running"
		}
		fmt.Fprintf(e.out, "vivat serve %s in the background (pid %d, port %d)\n", state, info.PID, info.Port)
		if pw {
			fmt.Fprintf(e.out, "  webui: %s  (login password required)\n", base)
		} else {
			fmt.Fprintf(e.out, "  webui: %s\n", web)
		}
		fmt.Fprintf(e.out, "  api:   %s/api/status  (Authorization: Bearer <token>)\n", base)
		if logPath != "" {
			fmt.Fprintf(e.out, "  log:   %s\n", logPath)
		}
		fmt.Fprintln(e.out, "  stop:  vivat serve --stop")
		return ExitOK
	}

	// Already running? Reuse it.
	if info, base, running := runningServe(home); running {
		return report(true, info, base, "")
	}

	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(e.err, "vivat serve --background:", err)
		return ExitError
	}
	tmpDir := filepath.Join(home, "tmp")
	_ = os.MkdirAll(tmpDir, 0o700)
	logPath := filepath.Join(tmpDir, "serve.log")
	logFile, lerr := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	childArgs := []string{"serve", "--addr", addr}
	if port != 0 {
		childArgs = append(childArgs, "--port", strconv.Itoa(port))
	}
	if strings.TrimSpace(tokenFlag) != "" {
		childArgs = append(childArgs, "--token", strings.TrimSpace(tokenFlag))
	}
	if noAuth {
		childArgs = append(childArgs, "--no-auth")
	}
	if strings.TrimSpace(allowHosts) != "" {
		childArgs = append(childArgs, "--allow-hosts", strings.TrimSpace(allowHosts))
	}
	if force {
		childArgs = append(childArgs, "--force")
	}
	cmd := exec.Command(exe, childArgs...)
	cmd.Env = append(os.Environ(), "VIVAT_HOME="+home)
	if lerr == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if serr := cmd.Start(); serr != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		fmt.Fprintln(e.err, "start vivat serve:", serr)
		return ExitError
	}
	_ = cmd.Process.Release()
	if logFile != nil {
		_ = logFile.Close()
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if info, base, running := runningServe(home); running {
			return report(false, info, base, logPath)
		}
		time.Sleep(120 * time.Millisecond)
	}
	msg := "vivat serve did not become ready (see " + logPath + ")"
	if asJSON {
		_ = writeJSON(e.out, serveCtlFormat, map[string]any{"ok": false, "error": msg, "log": logPath})
	} else {
		fmt.Fprintln(e.err, msg)
	}
	return ExitError
}
