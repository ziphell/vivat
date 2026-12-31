package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/proc"
	"github.com/vivat-ai/vivat/internal/timeline"
)

type previewMeta struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	Dir    string `json:"dir,omitempty"`
	PID    int    `json:"pid,omitempty"`
	Port   int    `json:"port,omitempty"`
}

// timelinePreview serves a timeline over loopback HTTP. There is no file://
// launch path: the preview page is rendered by the Go server with the runtime,
// project fonts, custom motion templates, local media and asset blobs served
// same-origin. Foreground mode serves until Ctrl-C; --background launches a
// detached helper and returns its URL immediately.
func timelinePreview(e *env, args []string) int {
	fs := newFlagSet("timeline preview")
	port := fs.Int("port", 0, "ephemeral mode: loopback port to bind (0 = pick a free port; always 127.0.0.1)")
	background := fs.Bool("background", false, "ephemeral mode: run the preview server as a detached helper and return its URL immediately")
	ttl := fs.Duration("ttl", time.Hour, "how long the preview link stays valid (daemon mode); or the helper lifetime in --ephemeral mode")
	ephemeral := fs.Bool("ephemeral", false, "serve an ephemeral loopback preview server instead of using (or starting) the vivat serve daemon")
	asJSON := fs.Bool("json", false, "JSON output")
	helper := fs.Bool("serve-helper", false, "")
	meta := fs.String("meta", "", "")
	rest, err := parseWithLeadingPositional(fs, args)
	if err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintln(e.err, "usage: vivat timeline preview <dir|index.tlml.html> [--ttl 1h] [--json] [--ephemeral [--port N] [--background]]")
		return ExitUsage
	}
	if *helper {
		return servePreviewHelper(e, rest[0], *port, *ttl, *meta)
	}
	if !*ephemeral {
		// Prefer the running `vivat serve` daemon: the preview link shares its
		// port, auth and (optional) LAN/tunnel reachability. Start the daemon
		// when none is reachable; fall back to an ephemeral loopback server if
		// that fails (e.g. port conflict, locked-down environment).
		link, lerr := timeline.DaemonPreviewURL(config.Home(), rest[0], *ttl)
		if errors.Is(lerr, timeline.ErrDaemonNotRunning) {
			if serr := timeline.StartDaemon(config.Home()); serr == nil {
				link, lerr = timeline.DaemonPreviewURL(config.Home(), rest[0], *ttl)
			} else {
				lerr = timeline.ErrDaemonNotRunning
			}
		}
		if lerr == nil {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{
					"ok": true, "mode": "daemon", "url": link.URL, "source": link.Source, "dir": link.Dir,
					"port": link.Port, "expiresAt": link.ExpiresAt,
				})
				return ExitOK
			}
			fmt.Fprintln(e.out, "Timeline preview link (served by vivat serve):")
			fmt.Fprintf(e.out, "  %s\n", link.URL)
			fmt.Fprintf(e.out, "  expires: %s (--ttl)\n", link.ExpiresAt)
			fmt.Fprintln(e.out, "Add #t=12.5 to open at that second. The page compiles the source and plays it with timeline-runtime.js.")
			return ExitOK
		}
		if !errors.Is(lerr, timeline.ErrDaemonNotRunning) {
			if *asJSON {
				_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{"ok": false, "error": lerr.Error()})
			} else {
				fmt.Fprintln(e.err, lerr)
			}
			return ExitError
		}
		// daemon unavailable: fall through to the ephemeral loopback server
	}
	if *background {
		return startBackgroundPreview(e, rest[0], *port, *ttl, *asJSON)
	}
	srv, err := timeline.StartPreviewServerOn(rest[0], *port)
	if err != nil {
		if *asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(e.err, err)
		}
		return ExitError
	}
	defer srv.Close()
	info := map[string]any{
		"ok": true, "serving": true, "source": srv.Source, "dir": srv.Dir, "url": srv.URL, "port": srv.Port, "pid": os.Getpid(),
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", info)
	} else {
		fmt.Fprintln(e.out, "Timeline preview server — open this in a browser:")
		fmt.Fprintf(e.out, "  %s\n", srv.URL)
		fmt.Fprintf(e.out, "Serving %s (127.0.0.1:%d) — Ctrl-C to stop.\n", srv.Dir, srv.Port)
		fmt.Fprintln(e.out, "Add #t=12.5 to open at that second. The page compiles the source and plays it with timeline-runtime.js.")
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
	signal.Stop(sig)
	return ExitOK
}

func servePreviewHelper(e *env, arg string, port int, ttl time.Duration, metaPath string) int {
	writeMeta := func(m previewMeta) {
		if metaPath == "" {
			return
		}
		if data, err := json.Marshal(m); err == nil {
			tmp := metaPath + ".tmp"
			if os.WriteFile(tmp, data, 0o600) == nil {
				_ = os.Rename(tmp, metaPath)
			}
		}
	}
	srv, err := timeline.StartPreviewServerOn(arg, port)
	if err != nil {
		writeMeta(previewMeta{OK: false, Error: err.Error(), PID: os.Getpid()})
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	defer srv.Close()
	writeMeta(previewMeta{OK: true, URL: srv.URL, Source: srv.Source, Dir: srv.Dir, PID: os.Getpid(), Port: srv.Port})
	if ttl <= 0 {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		<-sig
		return ExitOK
	}
	timer := time.NewTimer(ttl)
	defer timer.Stop()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	select {
	case <-timer.C:
	case <-sig:
	}
	return ExitOK
}

func startBackgroundPreview(e *env, arg string, port int, ttl time.Duration, asJSON bool) int {
	fail := func(msg, logPath string) int {
		if asJSON {
			_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{"ok": false, "error": msg, "log": logPath})
		} else {
			fmt.Fprintln(e.err, msg)
		}
		return ExitError
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(err.Error(), "")
	}
	tmpDir := filepath.Join(config.Home(), "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return fail(err.Error(), "")
	}
	id := jobs.NewID()
	metaPath := filepath.Join(tmpDir, "preview-"+id+".json")
	logPath := filepath.Join(tmpDir, "preview-"+id+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return fail(err.Error(), logPath)
	}
	cmd := exec.Command(exe, "timeline", "preview", arg, "--serve-helper", "--meta", metaPath, "--port", fmt.Sprintf("%d", port), "--ttl", ttl.String())
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = os.Environ()
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fail(err.Error(), logPath)
	}
	_ = logFile.Close()
	_ = cmd.Process.Release()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if data, rerr := os.ReadFile(metaPath); rerr == nil && len(data) > 0 {
			var m previewMeta
			if uerr := json.Unmarshal(data, &m); uerr == nil {
				_ = os.Remove(metaPath)
				if !m.OK {
					return fail(m.Error, logPath)
				}
				if asJSON {
					_ = writeJSON(e.out, "vivat.cli-timeline-preview@1", map[string]any{
						"ok": true, "background": true, "url": m.URL, "source": m.Source, "dir": m.Dir,
						"port": m.Port, "pid": m.PID,
					})
					return ExitOK
				}
				fmt.Fprintln(e.out, "Timeline preview server — open this in a browser:")
				fmt.Fprintf(e.out, "  %s\n", m.URL)
				fmt.Fprintf(e.out, "  pid: %d (stop it with: kill %d)\n", m.PID, m.PID)
				fmt.Fprintf(e.out, "  ttl: %s\n", ttl.String())
				fmt.Fprintln(e.out, "Add #t=12.5 to open at that second. The page compiles the source and plays it with timeline-runtime.js.")
				return ExitOK
			}
		}
		if time.Now().After(deadline) {
			return fail("preview server did not report its URL (see log "+logPath+")", logPath)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
