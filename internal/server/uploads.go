package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/mcp"
	"github.com/vivat-ai/vivat/internal/project"
)

// Remote upload tickets: remote MCP clients (e.g. a Windows agent calling the
// NAS daemon over Streamable HTTP) cannot hand the daemon a local path. When a
// tool receives a path that does not exist on the server, it answers
// upload_required with a one-time upload URL + curl hint minted here; the agent
// uploads the file itself over plain HTTP, receives asset:<id>, and calls the
// tool again with that handle. MCP itself never carries base64/binary bytes.

const (
	uploadTicketTTL     = 15 * time.Minute
	maxTicketUploadSize = int64(4) << 30 // 4 GiB per ticket upload
)

type uploadTicket struct {
	Kind      string // asset | project | attachment
	ProjectID string // canonical project id for kind=project
	Filename  string
	ExpiresAt time.Time
}

func randomUploadToken() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// requestBaseURL is the externally reachable base URL of the daemon for this
// request (honours a reverse proxy's X-Forwarded-Proto).
func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// mintUploadHint issues a one-time upload ticket and returns the hint payload
// embedded in upload_required answers and the vivat_asset upload_hint action.
func (s *Server) mintUploadHint(r *http.Request, opts mcp.UploadHintOptions) (map[string]any, error) {
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if kind == "" {
		kind = "asset"
	}
	projectID := ""
	switch kind {
	case "asset", "attachment":
	case "project":
		ref := strings.TrimSpace(opts.ProjectID)
		if ref == "" {
			return nil, errors.New("upload target scope=project needs project (name or id)")
		}
		p, err := project.ResolveStoredProject(ref)
		if err != nil {
			return nil, fmt.Errorf("project %q: %w", ref, err)
		}
		projectID = p.ID()
	default:
		return nil, fmt.Errorf("unknown upload scope %q (asset|project|attachment)", kind)
	}
	id := randomUploadToken()
	exp := time.Now().Add(uploadTicketTTL)
	s.uploadMu.Lock()
	if s.uploadTickets == nil {
		s.uploadTickets = map[string]uploadTicket{}
	}
	for k, t := range s.uploadTickets {
		if time.Now().After(t.ExpiresAt) {
			delete(s.uploadTickets, k)
		}
	}
	s.uploadTickets[id] = uploadTicket{Kind: kind, ProjectID: projectID, Filename: strings.TrimSpace(opts.Filename), ExpiresAt: exp}
	s.uploadMu.Unlock()

	url := requestBaseURL(r) + "/api/uploads/" + id
	localFile := strings.TrimSpace(opts.Filename)
	if localFile == "" {
		localFile = "<local-file>"
	} else {
		localFile = "<path-to-" + strings.ReplaceAll(strings.ReplaceAll(localFile, `"`, ""), " ", "_") + ">"
	}
	hint := fmt.Sprintf("curl -sS -F \"file=@%s\" \"%s\"", localFile, url)
	out := map[string]any{
		"method":       "POST",
		"url":          url,
		"field":        "file",
		"headers":      map[string]string{},
		"expires_at":   exp.UTC().Format(time.RFC3339),
		"hint":         hint,
		"hint_windows": fmt.Sprintf("curl.exe -sS -F \"file=@%s\" \"%s\"", localFile, url),
		"result":       `{"ok":true,"asset":"asset_<id>","ref":"asset:<id>"}`,
		"scope":        kind,
		"one_time":     true,
	}
	if projectID != "" {
		out["project"] = projectID
	}
	return out, nil
}

func (s *Server) consumeUploadTicket(id string) (uploadTicket, bool) {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	t, ok := s.uploadTickets[id]
	if !ok {
		return uploadTicket{}, false
	}
	delete(s.uploadTickets, id)
	if time.Now().After(t.ExpiresAt) {
		return uploadTicket{}, false
	}
	return t, true
}

// peekUploadTicket validates a ticket without spending it, so malformed
// requests (wrong field name, missing multipart, etc.) do not burn the one-time
// ticket before the file bytes are actually accepted.
func (s *Server) peekUploadTicket(id string) (uploadTicket, bool) {
	s.uploadMu.Lock()
	defer s.uploadMu.Unlock()
	t, ok := s.uploadTickets[id]
	if !ok || time.Now().After(t.ExpiresAt) {
		return uploadTicket{}, false
	}
	return t, true
}

// handleUploadTicket ingests one uploaded file for a one-time ticket:
//
//	POST /api/uploads/<ticket>   multipart/form-data, file part ("file")
//
// It streams the bytes into the content-addressed asset store in the ticket's
// scope (library asset / project media / attachment) and answers
// {ok, asset:"asset_<id>", ref:"asset:<id>", ...}. No bearer token is needed:
// the unguessable, single-use, short-lived ticket is the authorization.
func (s *Server) handleUploadTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/uploads/"), "/")
	if id == "" {
		writeError(w, http.StatusNotFound, "upload ticket is required")
		return
	}
	ticket, ok := s.peekUploadTicket(id)
	if !ok {
		writeError(w, http.StatusNotFound, "upload ticket is invalid, already used, or expired (request a new upload hint)")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTicketUploadSize)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart/form-data with a file part is required: "+err.Error())
		return
	}
	for {
		part, perr := mr.NextPart()
		if errors.Is(perr, io.EOF) {
			break
		}
		if perr != nil {
			writeError(w, http.StatusBadRequest, "read upload: "+perr.Error())
			return
		}
		name := strings.TrimSpace(part.FileName())
		if name == "" {
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 1<<20))
			_ = part.Close()
			continue
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(part, head)
		head = head[:n]
		// Spend the ticket only now that a real file part is in hand; a racing
		// second upload with the same ticket loses here and gets 404.
		if consumed, ok := s.consumeUploadTicket(id); !ok {
			_ = part.Close()
			writeError(w, http.StatusNotFound, "upload ticket is invalid, already used, or expired (request a new upload hint)")
			return
		} else {
			ticket = consumed
		}
		mimeType := assets.GuessMime(part.Header.Get("Content-Type"), head, name)
		scope := assets.Scope{}
		switch ticket.Kind {
		case "project":
			scope = assets.Scope{Kind: assets.KindProject, ProjectID: ticket.ProjectID}
		case "attachment":
			scope = assets.Scope{Kind: assets.KindAttachment}
		}
		store := assets.NewStore(config.Home())
		asset, serr := store.PutReaderScoped(io.MultiReader(bytes.NewReader(head), part), mimeType,
			assets.Source{Kind: "upload", Name: name}, scope)
		_ = part.Close()
		if serr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(serr, &maxErr) {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than the %d GiB upload limit", maxTicketUploadSize>>30))
				return
			}
			writeError(w, http.StatusInternalServerError, serr.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok":        true,
			"asset":     asset.ID,
			"ref":       "asset:" + asset.ID,
			"id":        asset.ID,
			"name":      asset.Source.Name,
			"mime":      asset.Mime,
			"size":      asset.Size,
			"mediaType": asset.MediaType,
			"kind":      ticket.Kind,
			"project":   ticket.ProjectID,
		})
		return
	}
	writeError(w, http.StatusBadRequest, "no file part: send multipart/form-data with a file field (curl -F file=@<path> <url>)")
}
