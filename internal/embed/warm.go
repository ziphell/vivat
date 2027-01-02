package embed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivat-ai/vivat/internal/browser"
	"github.com/vivat-ai/vivat/internal/render"
)

// localWarmTTL is how long an idle warm embedding page stays open. The
// render-host daemon keeps its Chromium process alive between requests; this
// lets consecutive embedding jobs (query embeds, index batches, previews)
// reuse the loaded WebGPU model instead of paying the ~3s model load each
// time. After the TTL the page and its local server are closed and released.
var localWarmTTL = 5 * time.Minute

// warmMu guards the single process-wide warm embedding page. localQueue
// already serializes local embedding jobs inside one process, so at most one
// job uses the page at a time; warmMu only guards swapping/releasing it.
var (
	warmMu     sync.Mutex
	warmWorker *localWarmWorker
)

type warmReply struct {
	result *pageResult
	err    error
}

type warmCall struct {
	reply chan warmReply
}

type warmJobRequest struct {
	job pageJob
	gen string
}

type localWarmWorker struct {
	home           string
	modelID        string
	host           *render.Host
	modelDir       string
	rtDir          string
	allowedRuntime map[string]bool

	mu      sync.Mutex
	srv     *http.Server
	ln      net.Listener
	page    *browser.Page
	baseURL string
	stopCh  chan struct{}
	jobs    chan *warmJobRequest
	active  *warmCall
	images  map[string][]string
	idle    *time.Timer
	closed  bool
	broken  bool
	nextGen atomic.Int64
}

func acquireWarmWorker(home string, host *render.Host, modelID string) *localWarmWorker {
	warmMu.Lock()
	cur := warmWorker
	if cur != nil && cur.canReuse(home, host, modelID) {
		warmMu.Unlock()
		return cur
	}
	warmWorker = nil
	warmMu.Unlock()
	if cur != nil {
		cur.close()
	}
	w := newLocalWarmWorker(home, host, modelID)
	warmMu.Lock()
	if warmWorker == nil {
		warmWorker = w
		warmMu.Unlock()
		return w
	}
	other := warmWorker
	warmMu.Unlock()
	w.close()
	return other
}

func newLocalWarmWorker(home string, host *render.Host, modelID string) *localWarmWorker {
	allowed := make(map[string]bool, len(RuntimeFiles))
	for _, rf := range RuntimeFiles {
		allowed[rf.Name] = true
	}
	return &localWarmWorker{
		home:           home,
		modelID:        modelID,
		host:           host,
		modelDir:       ModelDir(home, modelID),
		rtDir:          RuntimeDir(home),
		allowedRuntime: allowed,
		stopCh:         make(chan struct{}),
		jobs:           make(chan *warmJobRequest, 1),
	}
}

func (w *localWarmWorker) canReuse(home string, host *render.Host, modelID string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.broken || w.home != home || w.host != host || w.modelID != modelID {
		return false
	}
	// Stop the idle timer now: this call takes ownership of the page and will
	// re-arm the timer when it finishes.
	if w.idle != nil {
		w.idle.Stop()
		w.idle = nil
	}
	return true
}

func (w *localWarmWorker) handler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		rw.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		rw.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		rw.Header().Set("Cache-Control", "no-store")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			rw.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = rw.Write(indexHTML)
		case r.Method == http.MethodGet && r.URL.Path == "/app.bundle.js":
			rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = rw.Write(appBundle)
		case r.Method == http.MethodGet && r.URL.Path == "/bootstrap":
			rw.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(rw).Encode(map[string]any{"model": w.modelID})
		case r.Method == http.MethodGet && r.URL.Path == "/job":
			select {
			case req := <-w.jobs:
				if req == nil {
					http.Error(rw, "closed", http.StatusServiceUnavailable)
					return
				}
				rw.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(rw).Encode(req.job)
			case <-r.Context().Done():
			case <-w.stopCh:
			}
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/img/"):
			rest := strings.TrimPrefix(r.URL.Path, "/img/")
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) != 2 {
				http.NotFound(rw, r)
				return
			}
			idx, ierr := strconv.Atoi(parts[1])
			if ierr != nil || idx < 0 {
				http.NotFound(rw, r)
				return
			}
			w.mu.Lock()
			paths := append([]string(nil), w.images[parts[0]]...)
			w.mu.Unlock()
			if idx >= len(paths) {
				http.NotFound(rw, r)
				return
			}
			http.ServeFile(rw, r, paths[idx])
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/ort/"):
			name := strings.TrimPrefix(r.URL.Path, "/ort/")
			if !w.allowedRuntime[name] {
				http.NotFound(rw, r)
				return
			}
			http.ServeFile(rw, r, filepath.Join(w.rtDir, name))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/models/"):
			rel := strings.TrimPrefix(r.URL.Path, "/models/")
			rel = strings.TrimPrefix(rel, w.modelID+"/")
			clean := filepath.Clean(filepath.FromSlash(rel))
			if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
				http.NotFound(rw, r)
				return
			}
			http.ServeFile(rw, r, filepath.Join(w.modelDir, clean))
		case r.Method == http.MethodPost && r.URL.Path == "/result":
			body, rerr := io.ReadAll(io.LimitReader(r.Body, 512<<20))
			if rerr != nil {
				http.Error(rw, rerr.Error(), http.StatusBadRequest)
				return
			}
			var p pageResult
			if jerr := json.Unmarshal(body, &p); jerr != nil {
				http.Error(rw, jerr.Error(), http.StatusBadRequest)
				return
			}
			w.deliver(warmReply{result: &p})
			rw.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/error":
			body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
			var pe pageError
			msg := strings.TrimSpace(string(body))
			if json.Unmarshal(body, &pe) == nil && pe.Error != "" {
				msg = pe.Error
			}
			w.deliver(warmReply{err: fmt.Errorf("local embedding page failed: %s%s", msg, webgpuUnavailableHint(msg))})
			rw.WriteHeader(http.StatusOK)
		default:
			http.NotFound(rw, r)
		}
	})
}

func (w *localWarmWorker) deliver(rep warmReply) {
	w.mu.Lock()
	call := w.active
	if call == nil {
		w.broken = true
	}
	w.mu.Unlock()
	if call != nil {
		select {
		case call.reply <- rep:
		default:
		}
	}
}

func (w *localWarmWorker) ensurePage(ctx context.Context) error {
	w.mu.Lock()
	if w.closed || w.broken {
		w.mu.Unlock()
		return errors.New("local embedding warm page is not available")
	}
	if w.page != nil {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: w.handler()}
	go func() { _ = srv.Serve(ln) }()
	cleanup := func() {
		_ = srv.Close()
		_ = ln.Close()
	}
	sess, err := w.host.Session(ctx)
	if err != nil {
		cleanup()
		return err
	}
	page, err := sess.NewPage(ctx)
	if err != nil {
		cleanup()
		return err
	}
	base := "http://" + ln.Addr().String()
	if err := page.Navigate(ctx, base+"/"); err != nil {
		page.Close()
		cleanup()
		return err
	}
	if err := page.WaitReady(ctx); err != nil {
		page.Close()
		cleanup()
		return err
	}
	w.mu.Lock()
	if w.closed || w.broken {
		w.mu.Unlock()
		page.Close()
		cleanup()
		return errors.New("local embedding warm page was closed")
	}
	w.ln = ln
	w.srv = srv
	w.page = page
	w.baseURL = base
	w.mu.Unlock()
	return nil
}

func (w *localWarmWorker) call(ctx context.Context, job pageJob, images []string) (*pageResult, error) {
	w.mu.Lock()
	if w.closed || w.broken {
		w.mu.Unlock()
		return nil, errors.New("local embedding warm page is not available")
	}
	if w.idle != nil {
		w.idle.Stop()
		w.idle = nil
	}
	call := &warmCall{reply: make(chan warmReply, 1)}
	w.active = call
	w.mu.Unlock()

	if err := w.ensurePage(ctx); err != nil {
		w.finish(call, "", true)
		return nil, err
	}
	gen := strconv.FormatInt(w.nextGen.Add(1), 10)
	urls := make([]string, len(images))
	for i := range images {
		urls[i] = "/img/" + gen + "/" + strconv.Itoa(i)
	}
	w.mu.Lock()
	if w.images == nil {
		w.images = map[string][]string{}
	}
	w.images[gen] = images
	w.mu.Unlock()
	job.Images = urls

	select {
	case w.jobs <- &warmJobRequest{job: job, gen: gen}:
	case <-ctx.Done():
		w.finish(call, gen, true)
		return nil, ctx.Err()
	}
	select {
	case rep := <-call.reply:
		w.finish(call, gen, rep.err != nil)
		if rep.err != nil {
			return nil, rep.err
		}
		if rep.result == nil {
			return nil, errors.New("local embedding page returned an empty result")
		}
		return rep.result, nil
	case <-ctx.Done():
		w.finish(call, gen, true)
		return nil, ctx.Err()
	}
}

func (w *localWarmWorker) finish(call *warmCall, gen string, broken bool) {
	w.mu.Lock()
	if w.active == call {
		w.active = nil
	}
	if gen != "" {
		delete(w.images, gen)
	}
	if broken {
		w.broken = true
	}
	if !w.closed && !w.broken && w.active == nil {
		if w.idle != nil {
			w.idle.Stop()
		}
		w.idle = time.AfterFunc(localWarmTTL, w.expire)
	}
	w.mu.Unlock()
	if broken {
		releaseWarmWorker(w)
	}
}

func (w *localWarmWorker) expire() {
	w.mu.Lock()
	idle := !w.closed && !w.broken && w.active == nil
	w.mu.Unlock()
	if idle {
		releaseWarmWorker(w)
	}
}

func releaseWarmWorker(w *localWarmWorker) {
	warmMu.Lock()
	if warmWorker == w {
		warmWorker = nil
	}
	warmMu.Unlock()
	w.close()
}

func (w *localWarmWorker) close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	if w.idle != nil {
		w.idle.Stop()
		w.idle = nil
	}
	close(w.stopCh)
	page, srv, ln := w.page, w.srv, w.ln
	w.page, w.srv, w.ln = nil, nil, nil
	w.mu.Unlock()
	if page != nil {
		page.Close()
	}
	if srv != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

// closeLocalWarm closes and drops the process-wide warm embedding page, if
// any. Tests call it to avoid carrying a warm page between cases; daemon
// shutdown releases the host, which closes the page with it.
func closeLocalWarm() {
	warmMu.Lock()
	w := warmWorker
	warmWorker = nil
	warmMu.Unlock()
	if w != nil {
		w.close()
	}
}

// webgpuUnavailableHint appends actionable guidance when the page reports
// that the Chromium in use cannot provide WebGPU (local embedding needs it).
func webgpuUnavailableHint(msg string) string {
	if !strings.Contains(msg, "WebGPU is not available") && !strings.Contains(msg, "WebGPU adapter unavailable") {
		return ""
	}
	return " — local embedding needs WebGPU. Run `vivat browser install` to install Chrome for Testing (a recent Chromium; `vivat browser status` shows which browser is used). If it is already installed and still fails, this machine exposes no WebGPU adapter (e.g. a VM or remote desktop session without a GPU)."
}
