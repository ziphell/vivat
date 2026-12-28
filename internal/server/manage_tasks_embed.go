package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/taskops"
	"github.com/vivat-ai/vivat/internal/vindex"
)

func parseTaskSince(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t, nil
	}
	if strings.HasSuffix(strings.ToLower(raw), "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(raw), "d")); err == nil && n >= 0 {
			return time.Now().Add(-time.Duration(n) * 24 * time.Hour), nil
		}
	}
	if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
		return time.Now().Add(-d), nil
	}
	return time.Time{}, fmt.Errorf("invalid since %q (use RFC3339, YYYY-MM-DD, or a duration like 24h / 7d)", raw)
}

// handleTaskPrune answers POST /api/tasks/prune: {"older_than":"7d","dry_run":false}.
func handleTaskPrune(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		OlderThan string `json:"older_than"`
		DryRun    bool   `json:"dry_run"`
	}
	if r.Body != nil {
		if data, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20)); len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
				return
			}
		}
	}
	if strings.TrimSpace(body.OlderThan) == "" {
		body.OlderThan = strings.TrimSpace(r.URL.Query().Get("older_than"))
	}
	if body.OlderThan == "" {
		body.OlderThan = "7d"
	}
	if v := strings.TrimSpace(r.URL.Query().Get("dry_run")); v != "" {
		body.DryRun = v == "1" || strings.EqualFold(v, "true")
	}
	age, err := taskops.ParseAge(body.OlderThan)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cutoff := time.Now().Add(-age)
	tasks, exports, perr := taskops.Prune(config.Home(), cutoff, body.DryRun)
	if perr != nil {
		writeError(w, http.StatusInternalServerError, perr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "olderThan": body.OlderThan, "dryRun": body.DryRun, "tasks": tasks, "exportJobs": exports,
	})
}

// parseEmbedIndexRequest parses the optional POST /api/embed/index body into
// SyncOptions. Empty body means the default incremental sync.
func parseEmbedIndexRequest(r *http.Request) (vindex.SyncOptions, error) {
	opts := vindex.SyncOptions{}
	if r.Body == nil {
		return opts, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return opts, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return opts, nil
	}
	var body struct {
		Force         bool            `json:"force"`
		Kinds         json.RawMessage `json:"kinds"`
		Dim           int             `json:"dim"`
		Videos        bool            `json:"videos"`
		VideoRefs     []string        `json:"video_refs"`
		VideoSampling string          `json:"video_sampling"`
		VideoFrames   int             `json:"video_frames"`
		VideoMaxEdge  int             `json:"video_max_edge"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return opts, fmt.Errorf("invalid JSON body: %w", err)
	}
	if body.Dim != 0 {
		if _, derr := embed.NormalizeDim(body.Dim); derr != nil {
			return opts, derr
		}
		opts.Dim = body.Dim
	}
	if len(body.Kinds) > 0 && string(body.Kinds) != "null" {
		var s string
		if err := json.Unmarshal(body.Kinds, &s); err == nil {
			for _, k := range strings.Split(s, ",") {
				if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
					opts.Kinds = append(opts.Kinds, k)
				}
			}
		} else {
			var list []string
			if err := json.Unmarshal(body.Kinds, &list); err != nil {
				return opts, fmt.Errorf("kinds must be a comma-separated string or an array")
			}
			for _, k := range list {
				if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
					opts.Kinds = append(opts.Kinds, k)
				}
			}
		}
		allowed := map[string]bool{"all": true}
		for _, k := range vindex.AllKinds {
			allowed[k] = true
		}
		for _, k := range opts.Kinds {
			if !allowed[k] {
				return opts, fmt.Errorf("unknown kind %q (use image,frame,prompt,text,transcript or all)", k)
			}
		}
	}
	opts.Force = body.Force
	opts.VideoRefs = body.VideoRefs
	opts.VideoSampling = strings.ToLower(strings.TrimSpace(body.VideoSampling))
	switch opts.VideoSampling {
	case "", "timeline", "changes", "auto":
	default:
		return opts, fmt.Errorf("unknown video_sampling %q (use timeline, changes or auto)", body.VideoSampling)
	}
	if body.VideoFrames < 0 {
		return opts, fmt.Errorf("video_frames must be >= 0")
	}
	if body.VideoMaxEdge < 0 {
		return opts, fmt.Errorf("video_max_edge must be >= 0")
	}
	opts.VideoFrames = body.VideoFrames
	opts.VideoMaxEdge = body.VideoMaxEdge
	opts.Videos = body.Videos || len(body.VideoRefs) > 0 || body.VideoFrames > 0 || opts.VideoSampling != "" || body.VideoMaxEdge > 0
	return opts, nil
}
