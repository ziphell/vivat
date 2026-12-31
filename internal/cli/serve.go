package cli

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/proc"
	"github.com/vivat-ai/vivat/internal/render"
	"github.com/vivat-ai/vivat/internal/server"
	"github.com/vivat-ai/vivat/internal/surface"
	"github.com/vivat-ai/vivat/internal/timeline"
)

// DefaultServeAddr is the local daemon listen address.
const DefaultServeAddr = "127.0.0.1:11616"

func cmdServe(e *env, args []string) int { return serveCmd(e, args, false) }
func cmdUI(e *env, args []string) int    { return serveCmd(e, args, true) }

func serveCmd(e *env, args []string, open bool) int {
	fs := newFlagSet("serve")
	addr := fs.String("addr", DefaultServeAddr, "listen address")
	port := fs.Int("port", 0, "port (overrides the port in --addr)")
	tokenFlag := fs.String("token", "", "bearer token for /api/* (default: $VIVAT_SERVE_TOKEN, else $VIVAT_HOME/serve-token, generated on first run)")
	noAuth := fs.Bool("no-auth", false, "disable token auth (loopback only — not recommended)")
	allowHostsFlag := fs.String("allow-hosts", "", "extra Host values allowed besides loopback (comma separated; e.g. localhost,192.168.1.10,*.example.com or * for any — default: $VIVAT_SERVE_ALLOW_HOSTS)")
	setPassword := fs.Bool("set-password", false, "set the WebUI login password (one line from stdin, or prompt + confirm on a terminal), write its hash to $VIVAT_HOME/serve-password, and exit")
	background := fs.Bool("background", false, "start the daemon detached in the background, wait until healthy, print its WebUI URL and exit (refused inside a container)")
	statusFlag := fs.Bool("status", false, "report whether a `vivat serve` daemon is running (port, pid, URL) and exit")
	stopFlag := fs.Bool("stop", false, "gracefully stop a running `vivat serve` daemon and exit (refused inside a container)")
	asJSON := fs.Bool("json", false, "JSON output for --background / --status / --stop")
	force := fs.Bool("force", false, "start even when another `vivat serve` daemon is already running (not recommended)")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	inContainer := proc.InContainer()
	if *statusFlag {
		return cmdServeStatus(e, *asJSON)
	}
	if *stopFlag {
		if inContainer {
			fmt.Fprintln(e.err, "vivat serve --stop is disabled inside a container: use `docker stop <container>` or `docker compose down` instead")
			return ExitError
		}
		return cmdServeStop(e, *asJSON)
	}
	if *background {
		if inContainer {
			fmt.Fprintln(e.err, "vivat serve --background is disabled inside a container: run `vivat serve` in the foreground (the container runtime manages it — restart: unless-stopped)")
			return ExitError
		}
		return cmdServeBackground(e, *addr, *port, *tokenFlag, *noAuth, *allowHostsFlag, *force, *asJSON)
	}
	if *setPassword {
		reader := bufio.NewReader(os.Stdin)
		fmt.Fprint(e.err, "New WebUI login password: ")
		line, err := reader.ReadString('\n')
		password := strings.TrimRight(line, "\r\n")
		if (err != nil && password == "") || password == "" {
			fmt.Fprintln(e.err, "no password entered")
			return ExitUsage
		}
		if len(password) < 6 {
			fmt.Fprintln(e.err, "password must be at least 6 characters")
			return ExitUsage
		}
		if stdinIsTerminal() {
			fmt.Fprint(e.err, "Confirm password: ")
			line2, _ := reader.ReadString('\n')
			if strings.TrimRight(line2, "\r\n") != password {
				fmt.Fprintln(e.err, "passwords do not match")
				return ExitUsage
			}
		}
		hash, herr := server.HashPassword(password)
		if herr != nil {
			fmt.Fprintln(e.err, "hash password:", herr)
			return ExitError
		}
		if werr := server.WritePasswordHash(config.Home(), hash); werr != nil {
			fmt.Fprintln(e.err, "write password:", werr)
			return ExitError
		}
		fmt.Fprintf(e.out, "WebUI login password saved -> %s\n", server.PasswordPath(config.Home()))
		fmt.Fprintln(e.out, "start `vivat serve` to use password login (the bearer token stays valid for API/automation)")
		return ExitOK
	}
	// Single daemon instance per VIVAT_HOME: refuse to start when another
	// healthy `vivat serve` is already tracked in serve.json.
	if !*force {
		if info, base, running := runningServe(config.Home()); running && info.PID != os.Getpid() {
			target := serveWebURL(base, timeline.ReadServeToken(config.Home()))
			if open {
				_ = openBrowser(target)
				fmt.Fprintf(e.out, "vivat serve is already running (pid %d, %s) — opened %s\n", info.PID, info.Addr, target)
				return ExitOK
			}
			fmt.Fprintf(e.err, "vivat serve is already running (pid %d, %s)\n  webui: %s\n  stop it first with `vivat serve --stop`, or pass --force to start another instance\n", info.PID, info.Addr, target)
			return ExitError
		}
	}
	listenAddr := *addr
	if *port != 0 {
		host, _, err := net.SplitHostPort(listenAddr)
		if err != nil {
			host = "127.0.0.1"
		}
		listenAddr = net.JoinHostPort(host, strconv.Itoa(*port))
	}
	token := ""
	tokenSource := ""
	if !*noAuth {
		switch {
		case strings.TrimSpace(*tokenFlag) != "":
			token = strings.TrimSpace(*tokenFlag)
			tokenSource = "--token"
		case strings.TrimSpace(os.Getenv("VIVAT_SERVE_TOKEN")) != "":
			token = strings.TrimSpace(os.Getenv("VIVAT_SERVE_TOKEN"))
			tokenSource = "VIVAT_SERVE_TOKEN"
		default:
			tok, err := server.LoadOrCreateToken(config.Home())
			if err != nil {
				fmt.Fprintln(e.err, "serve token:", err)
				return ExitError
			}
			token = tok
			tokenSource = server.TokenPath(config.Home())
		}
	}
	webURL := func(base string) string {
		if token == "" {
			return base
		}
		return base + "/?token=" + url.QueryEscape(token)
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		if open {
			// Possibly already running: open the page anyway.
			target := webURL("http://" + listenAddr)
			if openBrowser(target) == nil {
				fmt.Fprintf(e.out, "vivat daemon already running? opened %s\n", target)
				return ExitOK
			}
		}
		fmt.Fprintf(e.err, "listen %s: %v\n", listenAddr, err)
		return ExitError
	}
	if !*force {
		// Re-check after binding: another instance may have won the race and
		// published serve.json between our first check and this listen.
		if info, _, running := runningServe(config.Home()); running && info.PID != os.Getpid() {
			_ = ln.Close()
			fmt.Fprintf(e.err, "another vivat serve daemon started concurrently (pid %d, port %d); stopping this instance\n", info.PID, info.Port)
			return ExitError
		}
	}
	// Publish a discovery file so `vivat timeline preview` / MCP preview can
	// build signed preview links on this same daemon port.
	if host, portStr, sperr := net.SplitHostPort(ln.Addr().String()); sperr == nil {
		if portNum, aerr := strconv.Atoi(portStr); aerr == nil && portNum > 0 {
			info := timeline.ServeInfo{
				Addr: ln.Addr().String(), Host: host, Port: portNum,
				PID: os.Getpid(), StartedAt: time.Now().UTC().Format(time.RFC3339),
			}
			if werr := timeline.WriteServeInfo(config.Home(), info); werr == nil {
				pid := os.Getpid()
				defer timeline.RemoveServeInfo(config.Home(), pid)
			}
		}
	}
	baseURL := "http://" + ln.Addr().String()
	bound := surface.Active()
	fmt.Fprintf(e.out, "vivat server listening on %s\n", baseURL)
	if bound != "" {
		fmt.Fprintf(e.out, "surface: %s (tools/models narrowed; config writes follow the surface policy)\n", bound)
	}
	if token != "" {
		fmt.Fprintf(e.out, "webui: %s\n", webURL(baseURL))
		fmt.Fprintf(e.out, "api:   %s/api/status  (Authorization: Bearer <token>)\n", baseURL)
		fmt.Fprintf(e.out, "token: %s  (override: --token / VIVAT_SERVE_TOKEN; disable: --no-auth)\n", tokenSource)
	} else {
		fmt.Fprintf(e.out, "webui: %s  ·  api: %s/api/health\n", baseURL, baseURL)
		fmt.Fprintln(e.out, "warning: --no-auth — any local process or web page that reaches this port can call the API")
	}
	if open {
		if err := openBrowser(webURL(baseURL)); err != nil {
			fmt.Fprintf(e.err, "open browser: %v\n", err)
		}
	}
	passwordHash := server.ReadPasswordHash(config.Home())
	if pw := strings.TrimSpace(os.Getenv("VIVAT_SERVE_PASSWORD")); pw != "" {
		h, herr := server.HashPassword(pw)
		if herr != nil {
			fmt.Fprintln(e.err, "hash password:", herr)
			return ExitError
		}
		passwordHash = h
	}
	allowHosts := strings.TrimSpace(*allowHostsFlag)
	if allowHosts == "" {
		allowHosts = strings.TrimSpace(os.Getenv("VIVAT_SERVE_ALLOW_HOSTS"))
	}
	var allowHostList []string
	for _, p := range strings.Split(allowHosts, ",") {
		if p = strings.TrimSpace(p); p != "" {
			allowHostList = append(allowHostList, p)
		}
	}
	if len(allowHostList) > 0 {
		fmt.Fprintf(e.out, "allowed hosts: %s\n", strings.Join(allowHostList, ", "))
	}
	if passwordHash != "" {
		fmt.Fprintln(e.out, "login: WebUI password required (single-user login; the bearer token still works for API/automation)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: server.NewWithOptions(server.Options{
		Token: token, Surface: bound, AllowHosts: allowHostList, PasswordHash: passwordHash,
		OnShutdown: stop, // POST /api/shutdown (vivat serve --stop) cancels this context → graceful shutdown
	})}
	defer render.CloseShared()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(e.err, err)
		return ExitError
	}
	return ExitOK
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
