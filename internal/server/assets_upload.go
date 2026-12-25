package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
)

// MaxUploadBytes bounds one imported asset (multipart upload or local path).
const MaxUploadBytes int64 = 1 << 30

func tooLargeErr(w http.ResponseWriter, err error) bool {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than the %d MiB upload limit", MaxUploadBytes>>20))
		return true
	}
	return false
}

// handleAssetUpload stores files into the local asset library. Two inputs:
//
//	multipart/form-data  one or more file parts (any field name with a filename;
//	                     the WebUI sends the browser-picked files here — a browser
//	                     never reveals a local path, so bytes are the only option)
//	application/json     {"path": "/local/file", "mime": "optional/override"}
//	                     the daemon reads a file already on this machine
//
// Both answer 201 with {"ok":true,"asset":…,"assets":[…],"count":N}; content is
// content-addressed, so re-uploading the same bytes returns the same asset id.
// maybeAutoIndexOnUpload syncs the embedding index after an upload only when
// the user opted in with embed.autoIndex=true. Indexing is explicit by default.
func maybeAutoIndexOnUpload() {
	cfg, err := config.Load()
	if err != nil || !cfg.Embed.AutoIndex {
		return
	}
	startEmbedIndexJob(config.Home())
}

func handleAssetUpload(w http.ResponseWriter, r *http.Request) {
	store := assets.NewStore(config.Home())
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))

	switch mediaType {
	case "multipart/form-data":
		mr, err := r.MultipartReader()
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart body: "+err.Error())
			return
		}
		var stored []assets.Asset
		for {
			part, perr := mr.NextPart()
			if errors.Is(perr, io.EOF) {
				break
			}
			if perr != nil {
				if tooLargeErr(w, perr) {
					return
				}
				writeError(w, http.StatusBadRequest, "read upload: "+perr.Error())
				return
			}
			name := part.FileName()
			if strings.TrimSpace(name) == "" {
				_ = part.Close()
				continue
			}
			head := make([]byte, 512)
			n, _ := io.ReadFull(part, head)
			head = head[:n]
			mimeType := assets.GuessMime(part.Header.Get("Content-Type"), head, name)
			asset, aerr := store.PutReader(io.MultiReader(bytes.NewReader(head), part), mimeType, assets.Source{Kind: "upload", Name: filepath.Base(name)})
			_ = part.Close()
			if aerr != nil {
				if tooLargeErr(w, aerr) {
					return
				}
				writeError(w, http.StatusInternalServerError, aerr.Error())
				return
			}
			stored = append(stored, asset)
		}
		if len(stored) == 0 {
			writeError(w, http.StatusBadRequest, "no file part: send one or more files (multipart file field)")
			return
		}
		maybeAutoIndexOnUpload()
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok": true, "count": len(stored), "asset": stored[0], "assets": stored,
		})
		return

	case "application/json":
		var body struct {
			Path string `json:"path"`
			Mime string `json:"mime"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
		path := strings.TrimSpace(body.Path)
		if path == "" {
			writeError(w, http.StatusBadRequest, `path is required ({"path":"C:\\path\\to\\file"})`)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if info.IsDir() {
			writeError(w, http.StatusBadRequest, path+" is a directory, not a file")
			return
		}
		if info.Size() > MaxUploadBytes {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than the %d MiB upload limit", MaxUploadBytes>>20))
			return
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		head = head[:n]
		mimeType := assets.GuessMime(body.Mime, head, path)
		asset, aerr := store.PutReader(io.MultiReader(bytes.NewReader(head), f), mimeType, assets.Source{Kind: "file", Name: filepath.Base(path)})
		if aerr != nil {
			writeError(w, http.StatusInternalServerError, aerr.Error())
			return
		}
		maybeAutoIndexOnUpload()
		writeJSON(w, http.StatusCreated, map[string]any{
			"ok": true, "count": 1, "asset": asset, "assets": []assets.Asset{asset},
		})
		return

	default:
		writeError(w, http.StatusUnsupportedMediaType, `send multipart/form-data with a file part, or JSON {"path": "/local/file"} `+
			`(browsers cannot reveal local paths, so the WebUI uploads bytes)`)
	}
}
