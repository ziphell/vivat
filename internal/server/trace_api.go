package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

var traceIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func traceDir() string { return filepath.Join(config.Home(), "traces") }

func traceFilePath(id string) (string, error) {
	if !traceIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid trace id %q", id)
	}
	return filepath.Join(traceDir(), id+".jsonl"), nil
}

func countTraceLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	buf := make([]byte, 64*1024)
	lines, inLine := 0, false
	for {
		n, rerr := f.Read(buf)
		for _, b := range buf[:n] {
			if b == '\n' {
				if inLine {
					lines++
					inLine = false
				}
			} else {
				inLine = true
			}
		}
		if rerr != nil {
			break
		}
	}
	if inLine {
		lines++
	}
	return lines
}

func readTraceEvents(path string) ([]map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64*1024)
	events := make([]map[string]any, 0, 4)
	for {
		line, rerr := r.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
			var ev map[string]any
			if jerr := json.Unmarshal(trimmed, &ev); jerr == nil && ev != nil {
				events = append(events, ev)
			} else {
				head := string(trimmed)
				if len(head) > 400 {
					head = head[:400] + "…"
				}
				events = append(events, map[string]any{"kind": "parse-error", "raw": head, "error": jerr.Error()})
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return events, rerr
		}
	}
	return events, nil
}

func traceJobSummary(id string) map[string]any {
	job, err := jobs.NewStore(config.Home()).Load(id)
	if err != nil {
		return nil
	}
	return map[string]any{
		"id": job.ID, "kind": job.Kind, "capability": job.Capability, "status": job.Status,
		"provider": job.Provider, "model": job.Model, "createdAt": job.CreatedAt,
		"finishedAt": job.FinishedAt, "error": job.Error,
	}
}

// handleTraces answers GET /api/traces: list of trace JSONL files with their
// job record summary, size, modification time and HTTP event count.
func handleTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	dir := traceDir()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".jsonl")
		if !traceIDRe.MatchString(id) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, serr := entry.Info()
		if serr != nil {
			continue
		}
		row := map[string]any{
			"jobId": id, "path": path, "size": info.Size(),
			"modifiedAt": info.ModTime().UTC().Format(time.RFC3339),
			"events":     countTraceLines(path),
		}
		if job := traceJobSummary(id); job != nil {
			row["job"] = job
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["modifiedAt"].(string) > rows[j]["modifiedAt"].(string)
	})
	if rows == nil {
		rows = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dir": dir, "count": len(rows), "traces": rows})
}

// handleTracePath answers /api/traces/<jobId>[/raw]:
//
//	GET    detail → {ok, jobId, path, size, modifiedAt, events:[...], job?}
//	GET    .../raw → the raw JSONL file as an attachment
//	DELETE remove the trace file
func (s *Server) handleTracePath(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/traces/"), "/")
	if rest == "" {
		writeError(w, http.StatusBadRequest, "trace id is required")
		return
	}
	id, action := rest, ""
	if before, after, found := strings.Cut(rest, "/"); found {
		id, action = before, after
	}
	path, perr := traceFilePath(id)
	if perr != nil {
		writeError(w, http.StatusBadRequest, perr.Error())
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if action == "raw" {
			f, ferr := os.Open(path)
			if ferr != nil {
				if os.IsNotExist(ferr) {
					writeError(w, http.StatusNotFound, "trace not found")
					return
				}
				writeError(w, http.StatusInternalServerError, ferr.Error())
				return
			}
			defer f.Close()
			info, _ := f.Stat()
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+id+`.jsonl"`)
			if info != nil {
				http.ServeContent(w, r, id+".jsonl", info.ModTime(), f)
				return
			}
			_, _ = io.Copy(w, f)
			return
		}
		if action != "" {
			writeError(w, http.StatusNotFound, "unknown trace path")
			return
		}
		info, serr := os.Stat(path)
		if serr != nil {
			if os.IsNotExist(serr) {
				writeError(w, http.StatusNotFound, "trace not found")
				return
			}
			writeError(w, http.StatusInternalServerError, serr.Error())
			return
		}
		events, rerr := readTraceEvents(path)
		if rerr != nil {
			writeError(w, http.StatusInternalServerError, rerr.Error())
			return
		}
		payload := map[string]any{
			"ok": true, "jobId": id, "path": path, "size": info.Size(),
			"modifiedAt": info.ModTime().UTC().Format(time.RFC3339), "events": events,
		}
		if job := traceJobSummary(id); job != nil {
			payload["job"] = job
		}
		writeJSON(w, http.StatusOK, payload)
	case http.MethodDelete:
		if action != "" {
			writeError(w, http.StatusNotFound, "unknown trace path")
			return
		}
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				writeError(w, http.StatusNotFound, "trace not found")
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "jobId": id, "removed": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "GET or DELETE required")
	}
}
