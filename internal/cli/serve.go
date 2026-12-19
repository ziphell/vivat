package cli

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"time"

	"github.com/vivat-ai/vivat/internal/server"
)

// DefaultServeAddr is the local daemon listen address.
const DefaultServeAddr = "127.0.0.1:11435"

func cmdServe(e *env, args []string) int { return serveCmd(e, args, false) }
func cmdUI(e *env, args []string) int    { return serveCmd(e, args, true) }

func serveCmd(e *env, args []string, open bool) int {
	fs := newFlagSet("serve")
	addr := fs.String("addr", DefaultServeAddr, "listen address")
	port := fs.Int("port", 0, "port (overrides the port in --addr)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	listenAddr := *addr
	if *port != 0 {
		host, _, err := net.SplitHostPort(listenAddr)
		if err != nil {
			host = "127.0.0.1"
		}
		listenAddr = net.JoinHostPort(host, strconv.Itoa(*port))
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		if open {
			// Possibly already running: open the page anyway.
			url := "http://" + listenAddr
			if openBrowser(url) == nil {
				fmt.Fprintf(e.out, "vivat daemon already running? opened %s\n", url)
				return ExitOK
			}
		}
		fmt.Fprintf(e.err, "listen %s: %v\n", listenAddr, err)
		return ExitError
	}
	url := "http://" + ln.Addr().String()
	fmt.Fprintf(e.out, "vivat server listening on %s\n", url)
	fmt.Fprintf(e.out, "webui: %s  ·  api: %s/api/health\n", url, url)
	if open {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(e.err, "open browser: %v\n", err)
		}
	}
	srv := &http.Server{Handler: server.New()}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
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
