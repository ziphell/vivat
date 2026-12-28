package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/vindex"
)

var embedIndexRun struct {
	sync.Mutex
	running bool
	jobID   string
}

// startEmbedIndexJob kicks an async asset index sync unless one is already
// running or the embedding model/runtime is not installed. It returns the job
// id when started ("" when skipped or already running).
//
// Indexing is explicit: uploading assets, generating, or installing the
// embedding model never calls this — the user/agent starts indexing through
// POST /api/embed/index, `vivat embed index`, or MCP vivat_asset action=index.
func startEmbedIndexJob(home string, syncOpts ...vindex.SyncOptions) string {
	if !embed.ModelInstalled(home, embed.DefaultModel) || !embed.RuntimeInstalled(home) {
		return ""
	}
	embedIndexRun.Lock()
	if embedIndexRun.running {
		embedIndexRun.Unlock()
		return ""
	}
	jobID := jobs.NewID()
	embedIndexRun.running = true
	embedIndexRun.jobID = jobID
	embedIndexRun.Unlock()
	opts := vindex.SyncOptions{JobID: jobID}
	if len(syncOpts) > 0 {
		opts = syncOpts[0]
		opts.JobID = jobID
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		_, _, _ = vindex.RunJob(ctx, home, vindex.Embed, opts)
		embedIndexRun.Lock()
		embedIndexRun.running = false
		embedIndexRun.jobID = ""
		embedIndexRun.Unlock()
	}()
	return jobID
}

// handleEmbedIndex answers /api/embed/index:
//
//	GET  {available, running, jobId, index:{exists,model,dim,records,kinds,updatedAt,path}}
//	POST explicitly starts an async index sync job (tracked in GET /api/tasks) → 202 {ok,jobId}
//	     (nothing starts this automatically; uploads and generation never index)
func handleEmbedIndex(w http.ResponseWriter, r *http.Request) {
	home := config.Home()
	available := embed.ModelInstalled(home, embed.DefaultModel) && embed.RuntimeInstalled(home)
	embedIndexRun.Lock()
	running, jobID := embedIndexRun.running, embedIndexRun.jobID
	embedIndexRun.Unlock()
	switch r.Method {
	case http.MethodGet:
		idx, _ := vindex.Inspect(home)
		writeJSON(w, http.StatusOK, map[string]any{"available": available, "running": running, "jobId": jobID, "index": idx})
	case http.MethodPost:
		syncOpts, perr := parseEmbedIndexRequest(r)
		if perr != nil {
			writeError(w, http.StatusBadRequest, perr.Error())
			return
		}
		if !available {
			writeError(w, http.StatusConflict, "local embedding model is not installed — run `vivat embed install`")
			return
		}
		if running {
			writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "alreadyRunning": true, "jobId": jobID})
			return
		}
		id := startEmbedIndexJob(home, syncOpts)
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "jobId": id, "alreadyRunning": false})
	default:
		writeError(w, http.StatusMethodNotAllowed, "use GET or POST")
	}
}
