package clouddrive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

func shaHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type fakeObject struct {
	kind, id string
	payload  []byte
	sha      string
}

type fakeCloud struct {
	mu          sync.Mutex
	blobs       map[string][]byte // fileID → bytes
	pending     map[string][]byte // direct upload fileID → uploaded bytes
	idBySha     map[string]string
	manifest    []byte
	manifestSha string
	objects     map[string]fakeObject // "kind/id" → object
	tombstones  map[string]Tombstone  // "kind/id" → tombstone
	nextID      int
}

func newFakeCloud(t *testing.T) (*fakeCloud, *httptest.Server) {
	fc := &fakeCloud{blobs: map[string][]byte{}, pending: map[string][]byte{}, idBySha: map[string]string{}, objects: map[string]fakeObject{}, tombstones: map[string]Tombstone{}}
	var srv *httptest.Server
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/_put/") {
			id := strings.TrimPrefix(r.URL.Path, "/_put/")
			data, _ := io.ReadAll(r.Body)
			fc.mu.Lock()
			if fc.pending == nil {
				fc.pending = map[string][]byte{}
			}
			fc.pending[id] = data
			fc.mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			http.Error(w, `{"error":{"code":"invalid_api_key","message":"bad key"}}`, http.StatusUnauthorized)
			return
		}
		fc.mu.Lock()
		defer fc.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files":
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, `{"error":{"message":"bad multipart"}}`, http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, `{"error":{"message":"missing file"}}`, http.StatusBadRequest)
				return
			}
			data, _ := io.ReadAll(f)
			_ = f.Close()
			sum := sha256.Sum256(data)
			sha := hex.EncodeToString(sum[:])
			id := fc.idBySha[sha]
			code := http.StatusOK
			if id == "" {
				fc.nextID++
				id = fmt.Sprintf("file_fake%04d", fc.nextID)
				fc.idBySha[sha] = id
				fc.blobs[id] = data
				code = http.StatusCreated
			}
			w.Header().Set("content-type", "application/json")
			w.WriteHeader(code)
			_, _ = fmt.Fprintf(w, `{"id":%q,"object":"file","bytes":%d,"sha256":%q}`, id, len(data), sha)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files/uploads":
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Filename string `json:"filename"`
				Purpose  string `json:"purpose"`
				Size     int64  `json:"size_bytes"`
				SHA      string `json:"sha256"`
			}
			_ = json.Unmarshal(body, &req)
			fc.nextID++
			id := fmt.Sprintf("file_dir%04d", fc.nextID)
			w.Header().Set("content-type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": id, "status": "pending",
				"upload": map[string]any{"method": "PUT", "url": srv.URL + "/_put/" + id, "headers": map[string]string{}},
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/files/") && strings.HasSuffix(r.URL.Path, "/complete"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/files/"), "/complete")
			data, ok := fc.pending[id]
			if !ok {
				http.Error(w, `{"error":{"code":"upload_not_found","message":"not found"}}`, http.StatusBadRequest)
				return
			}
			delete(fc.pending, id)
			sha := shaHex(data)
			if existing := fc.idBySha[sha]; existing != "" {
				w.Header().Set("content-type", "application/json")
				_, _ = fmt.Fprintf(w, `{"id":%q,"sha256":%q,"bytes":%d}`, existing, sha, len(data))
				return
			}
			fc.idBySha[sha] = id
			fc.blobs[id] = data
			w.Header().Set("content-type", "application/json")
			_, _ = fmt.Fprintf(w, `{"id":%q,"sha256":%q,"bytes":%d}`, id, sha, len(data))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/files/") && strings.HasSuffix(r.URL.Path, "/content"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/files/"), "/content")
			b, ok := fc.blobs[id]
			if !ok {
				http.Error(w, `{"error":{"message":"not found"}}`, http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/cloud/inventory":
			type item struct {
				ID     string `json:"fileId"`
				SHA256 string `json:"sha256"`
				Size   int64  `json:"sizeBytes"`
			}
			data := []item{}
			for sha, id := range fc.idBySha {
				data = append(data, item{ID: id, SHA256: sha, Size: int64(len(fc.blobs[id]))})
			}
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "cloud.inventory", "data": data})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/cloud/manifest":
			if len(fc.manifest) == 0 {
				http.Error(w, `{"error":{"code":"manifest_not_found","message":"none"}}`, http.StatusNotFound)
				return
			}
			w.Header().Set("content-type", "application/json")
			w.Header().Set("x-cloud-sha", fc.manifestSha)
			_, _ = w.Write(fc.manifest)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/cloud/manifest":
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("If-None-Match") == "*" && len(fc.manifest) > 0 {
				http.Error(w, `{"error":{"code":"cloud_conflict","message":"exists"}}`, http.StatusConflict)
				return
			}
			if im := r.Header.Get("If-Match"); im != "" && im != fc.manifestSha {
				http.Error(w, `{"error":{"code":"cloud_conflict","message":"changed"}}`, http.StatusConflict)
				return
			}
			var m Manifest
			if err := json.Unmarshal(body, &m); err != nil || m.Version != 1 {
				http.Error(w, `{"error":{"code":"invalid_manifest","message":"bad"}}`, http.StatusBadRequest)
				return
			}
			fc.manifest = body
			fc.manifestSha = shaHex(body)
			w.Header().Set("content-type", "application/json")
			_, _ = w.Write([]byte(`{"object":"cloud.manifest","assetCount":` + fmt.Sprint(len(m.Assets)) + `}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/cloud/objects":
			kind := r.URL.Query().Get("kind")
			data := []map[string]any{}
			for _, o := range fc.objects {
				if kind != "" && o.kind != kind {
					continue
				}
				data = append(data, map[string]any{"kind": o.kind, "id": o.id, "sha256": o.sha, "sizeBytes": len(o.payload), "updatedAt": "2026-01-01T00:00:00.000Z"})
			}
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "cloud.objects", "data": data})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/cloud/projects/") && strings.HasSuffix(r.URL.Path, "/files"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/cloud/projects/"), "/files")
			filePath := r.URL.Query().Get("path")
			key := "project/" + id
			o, ok := fc.objects[key]
			if !ok {
				http.Error(w, `{"error":{"code":"object_not_found","message":"none"}}`, http.StatusNotFound)
				return
			}
			if r.Header.Get("If-Match") != o.sha {
				http.Error(w, `{"error":{"code":"cloud_conflict","message":"changed"}}`, http.StatusConflict)
				return
			}
			var m map[string]json.RawMessage
			_ = json.Unmarshal(o.payload, &m)
			var files []bundleFile
			_ = json.Unmarshal(m["files"], &files)
			idx := -1
			for i := range files {
				if files[i].Path == filePath {
					idx = i
					break
				}
			}
			if idx < 0 {
				http.Error(w, `{"error":{"code":"object_not_found","message":"file not found"}}`, http.StatusNotFound)
				return
			}
			base := files[idx].SHA256
			files = append(files[:idx], files[idx+1:]...)
			if files == nil {
				files = []bundleFile{}
			}
			nb, _ := json.Marshal(files)
			m["files"] = nb
			payload, _ := json.Marshal(m)
			fc.objects[key] = fakeObject{kind: "project", id: id, payload: payload, sha: shaHex(payload)}
			fc.nextID++
			trashID := fmt.Sprintf("stb_fake%d", fc.nextID)
			fc.tombstones["project_file/"+id+"/"+filePath] = Tombstone{Kind: "project_file", ObjectID: id, Path: filePath, BaseSHA: base}
			w.Header().Set("content-type", "application/json")
			_, _ = fmt.Fprintf(w, `{"ok":true,"trashId":%q,"purgeAfter":"2027-01-30T00:00:00.000Z"}`, trashID)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/cloud/tombstones":
			data := []Tombstone{}
			for _, t := range fc.tombstones {
				data = append(data, t)
			}
			w.Header().Set("content-type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"object": "cloud.tombstones", "data": data})
		case strings.HasPrefix(r.URL.Path, "/v1/cloud/objects/"):
			rest := strings.TrimPrefix(r.URL.Path, "/v1/cloud/objects/")
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) != 2 {
				http.NotFound(w, r)
				return
			}
			kind, id := parts[0], parts[1]
			key := kind + "/" + id
			if r.Method == http.MethodDelete {
				o, ok := fc.objects[key]
				if !ok {
					http.Error(w, `{"error":{"code":"object_not_found","message":"none"}}`, http.StatusNotFound)
					return
				}
				if r.Header.Get("If-Match") != o.sha {
					http.Error(w, `{"error":{"code":"cloud_conflict","message":"changed"}}`, http.StatusConflict)
					return
				}
				fc.nextID++
				trashID := fmt.Sprintf("stb_fake%d", fc.nextID)
				fc.tombstones[key] = Tombstone{Kind: kind, ObjectID: id, BaseSHA: o.sha}
				delete(fc.objects, key)
				w.Header().Set("content-type", "application/json")
				_, _ = fmt.Fprintf(w, `{"ok":true,"trashId":%q,"purgeAfter":"2027-01-30T00:00:00.000Z"}`, trashID)
				return
			}
			if r.Method == http.MethodGet {
				o, ok := fc.objects[key]
				if !ok {
					http.Error(w, `{"error":{"code":"object_not_found","message":"none"}}`, http.StatusNotFound)
					return
				}
				w.Header().Set("content-type", "application/json")
				w.Header().Set("x-cloud-sha", o.sha)
				_, _ = w.Write(o.payload)
				return
			}
			if r.Method == http.MethodPut {
				if _, deleted := fc.tombstones[key]; deleted {
					http.Error(w, `{"error":{"code":"cloud_deleted","message":"restore first"}}`, http.StatusConflict)
					return
				}
				body, _ := io.ReadAll(r.Body)
				if r.Header.Get("If-None-Match") == "*" {
					if _, exists := fc.objects[key]; exists {
						http.Error(w, `{"error":{"code":"cloud_conflict","message":"exists"}}`, http.StatusConflict)
						return
					}
				}
				if im := r.Header.Get("If-Match"); im != "" {
					if cur, exists := fc.objects[key]; !exists || cur.sha != im {
						http.Error(w, `{"error":{"code":"cloud_conflict","message":"changed"}}`, http.StatusConflict)
						return
					}
				}
				sha := shaHex(body)
				fc.objects[key] = fakeObject{kind: kind, id: id, payload: body, sha: sha}
				w.Header().Set("content-type", "application/json")
				_, _ = fmt.Fprintf(w, `{"object":"cloud.object","kind":%q,"id":%q,"sha256":%q}`, kind, id, sha)
				return
			}
			http.NotFound(w, r)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/storage/status":
			w.Header().Set("content-type", "application/json")
			_, _ = w.Write([]byte(`{"object":"storage.status","storage":{"usedBytes":0,"totalBytes":1073741824,"baseBytes":1073741824,"purchasedBytes":0}}`))
		default:
			http.NotFound(w, r)
		}
	})
	srv = httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return fc, srv
}

func TestPushPullStatus(t *testing.T) {
	_, srv := newFakeCloud(t)
	client := &Client{BaseURL: srv.URL, APIKey: "sk-test"}

	// Device A has two local assets.
	storeA := assets.NewStore(t.TempDir())
	one := []byte("asset-one-bytes")
	two := []byte("asset-two-bytes-longer")
	a1, err := storeA.PutBytes(one, "image/png", assets.Source{Kind: "upload", Name: "one.png"})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := storeA.PutBytesScoped(two, "video/mp4", assets.Source{Kind: "upload", Name: "two.mp4"}, assets.Scope{Kind: assets.KindProject, ProjectID: "prj_a"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res, err := Push(ctx, storeA, client, false)
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if res.Uploaded != 2 || res.ManifestAssets != 2 || len(res.Failed) != 0 {
		t.Fatalf("push result = %+v", res)
	}
	// Second push uploads nothing.
	res, err = Push(ctx, storeA, client, false)
	if err != nil || res.Uploaded != 0 || res.AlreadyRemote != 2 || res.ManifestAssets != 2 {
		t.Fatalf("second push = %+v err=%v", res, err)
	}

	// Device B is empty: status shows missing downloads, pull restores both.
	storeB := assets.NewStore(t.TempDir())
	st, err := Status(ctx, storeB, client)
	if err != nil || !st.RemoteManifest || st.RemoteAssets != 2 || st.MissingDownload != 2 || st.MissingUpload != 0 {
		t.Fatalf("status B = %+v err=%v", st, err)
	}
	pres, err := Pull(ctx, storeB, client, false)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if pres.Downloaded != 2 || len(pres.Failed) != 0 || len(pres.MissingBlob) != 0 {
		t.Fatalf("pull result = %+v", pres)
	}
	b1, err := storeB.Get(a1.ID)
	if err != nil || b1.Sha256 != a1.Sha256 {
		t.Fatalf("restored asset1 = %+v err=%v", b1, err)
	}
	b2, err := storeB.Get(a2.ID)
	if err != nil || len(b2.ProjectIDs) != 1 || b2.ProjectIDs[0] != "prj_a" {
		t.Fatalf("restored asset2 = %+v err=%v", b2, err)
	}
	data, err := storeB.Read(a1.ID)
	if err != nil || !bytes.Equal(data, one) {
		t.Fatalf("restored blob mismatch: %v", err)
	}
	// Pull again skips existing.
	pres, err = Pull(ctx, storeB, client, false)
	if err != nil || pres.Downloaded != 0 || pres.SkippedExisting != 2 {
		t.Fatalf("second pull = %+v err=%v", pres, err)
	}
}

func TestProjectAndSessionBundleSync(t *testing.T) {
	_, srv := newFakeCloud(t)
	client := &Client{BaseURL: srv.URL, APIKey: "sk-test"}
	ctx := context.Background()

	homeA := t.TempDir()
	t.Setenv("VIVAT_HOME", homeA)
	p, err := project.CreateNamed("SyncProject", project.CreateOptions{})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(p.Root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	extra := []byte{0x00, 0x01, 0x02, 0xfe, 0xff, 'p', 'r', 'o', 'j'}
	if err := os.WriteFile(filepath.Join(p.Root, "media", "extra.bin"), extra, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "notes.txt"), []byte("project notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	sessDir := filepath.Join(config.Home(), "sessions")
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	line1 := `{"id":"e1","at":"2026-01-01T00:00:00Z","type":"message","role":"user","content":"hi"}`
	line2 := `{"id":"e2","parentId":"e1","at":"2026-01-01T00:00:01Z","type":"message","role":"assistant","content":"hello"}`
	if err := os.WriteFile(filepath.Join(sessDir, "sess_a.jsonl"), []byte(line1+"\n"+line2+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	pushRes, err := Push(ctx, assets.NewStore(homeA), client, false)
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if pushRes.Projects != 1 || pushRes.ProjectFilesUploaded == 0 || pushRes.ProjectBytesUploaded == 0 {
		t.Fatalf("push project stats = %+v", pushRes)
	}
	if pushRes.Sessions != 1 || pushRes.SessionBlobsUploaded == 0 {
		t.Fatalf("push session stats = %+v", pushRes)
	}
	if len(pushRes.BundleFailed) != 0 {
		t.Fatalf("bundle failures: %+v", pushRes.BundleFailed)
	}

	// Device B: empty project store; one session with an overlapping + unique entry.
	homeB := t.TempDir()
	t.Setenv("VIVAT_HOME", homeB)
	sessDirB := filepath.Join(config.Home(), "sessions")
	if err := os.MkdirAll(sessDirB, 0o755); err != nil {
		t.Fatal(err)
	}
	line3 := `{"id":"e3","parentId":"e2","at":"2026-01-01T00:00:02Z","type":"message","role":"user","content":"local only"}`
	if err := os.WriteFile(filepath.Join(sessDirB, "sess_a.jsonl"), []byte(line1+"\n"+line3+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pullRes, err := Pull(ctx, assets.NewStore(homeB), client, false)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if pullRes.Projects != 1 || pullRes.ProjectFilesDownloaded == 0 || pullRes.ProjectBytesDownloaded == 0 {
		t.Fatalf("pull project stats = %+v", pullRes)
	}
	if pullRes.Sessions != 1 || pullRes.SessionBlobsDownloaded == 0 {
		t.Fatalf("pull session stats = %+v", pullRes)
	}
	if len(pullRes.BundleFailed) != 0 {
		t.Fatalf("pull bundle failures: %+v", pullRes.BundleFailed)
	}
	projects, _, err := project.ListProjects()
	if err != nil || len(projects) != 1 || projects[0].Name != "SyncProject" {
		t.Fatalf("restored projects = %+v err=%v", projects, err)
	}
	gotExtra, err := os.ReadFile(filepath.Join(projects[0].Root, "media", "extra.bin"))
	if err != nil || !bytes.Equal(gotExtra, extra) {
		t.Fatalf("restored project file = %v err=%v", gotExtra, err)
	}
	if gotNotes, err := os.ReadFile(filepath.Join(projects[0].Root, "notes.txt")); err != nil || string(gotNotes) != "project notes" {
		t.Fatalf("restored notes = %q err=%v", gotNotes, err)
	}
	// Session JSONL entries merged by id: local e1/e3 + remote e2.
	sessB, err := os.ReadFile(filepath.Join(sessDirB, "sess_a.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"id":"e1"`, `"id":"e2"`, `"id":"e3"`} {
		if !bytes.Contains(sessB, []byte(want)) {
			t.Fatalf("merged session missing %s: %s", want, sessB)
		}
	}
	if strings.Count(string(sessB), `"id":"e1"`) != 1 {
		t.Fatalf("session merge duplicated entries: %s", sessB)
	}
}

func TestRemoveProjectTombstonePreventsResurrection(t *testing.T) {
	_, srv := newFakeCloud(t)
	client := &Client{BaseURL: srv.URL, APIKey: "sk-test"}
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("VIVAT_HOME", home)
	if _, err := project.CreateNamed("DelProject", project.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	projects, _, _ := project.ListProjects()
	pid := projects[0].ID
	store := assets.NewStore(home)
	if res, err := Push(ctx, store, client, false); err != nil || res.Projects != 1 {
		t.Fatalf("initial push res=%+v err=%v", res, err)
	}
	// Delete the cloud project (CAS on current sha).
	trashID, purgeAfter, conflict, err := client.RemoveProject(ctx, pid, "dev-a", "test")
	if err != nil || conflict || trashID == "" || purgeAfter == "" {
		t.Fatalf("RemoveProject trash=%q purge=%q conflict=%v err=%v", trashID, purgeAfter, conflict, err)
	}
	if objs, err := client.ListObjects(ctx, "project"); err != nil || len(objs) != 0 {
		t.Fatalf("object still listed after delete: %+v err=%v", objs, err)
	}
	tombs, err := client.ListTombstones(ctx)
	if err != nil || len(tombs) != 1 || tombs[0].Kind != "project" || tombs[0].ObjectID != pid {
		t.Fatalf("tombstones = %+v err=%v", tombs, err)
	}
	// Pushing again from the device that still has the local project must NOT
	// resurrect the tombstoned cloud project; pulling must not restore it either.
	if res, err := Push(ctx, store, client, false); err != nil || res.Projects != 0 {
		t.Fatalf("push should skip tombstoned project: res=%+v err=%v", res, err)
	}
	if objs, _ := client.ListObjects(ctx, "project"); len(objs) != 0 {
		t.Fatalf("project resurrected after push: %+v", objs)
	}
	homeB := t.TempDir()
	t.Setenv("VIVAT_HOME", homeB)
	if res, err := Pull(ctx, assets.NewStore(homeB), client, false); err != nil || res.Projects != 0 {
		t.Fatalf("pull should skip tombstoned project: res=%+v err=%v", res, err)
	}
}

func TestMergeProjectFilesPreservesRemoteConflict(t *testing.T) {
	shaA1 := strings.Repeat("a", 64)
	shaA2 := strings.Repeat("b", 64)
	shaB := strings.Repeat("c", 64)
	remote := []bundleFile{{Path: "timeline.json", SHA256: shaA1, Size: 10}, {Path: "b.txt", SHA256: shaB, Size: 20}}
	local := []bundleFile{{Path: "timeline.json", SHA256: shaA2, Size: 12}}
	merged := mergeProjectFiles(remote, local)
	got := map[string]string{}
	for _, f := range merged {
		got[f.Path] = f.SHA256
	}
	if got["timeline.json"] != shaA2 {
		t.Fatalf("local should keep original path: %+v", got)
	}
	if got["timeline.json.conflict-"+shortSHA(shaA1)] != shaA1 {
		t.Fatalf("remote version must be preserved as conflict copy: %+v", got)
	}
	if got["b.txt"] != shaB {
		t.Fatalf("remote-only path must be preserved: %+v", got)
	}
}

func TestRemoveProjectFilePreventsResurrection(t *testing.T) {
	_, srv := newFakeCloud(t)
	client := &Client{BaseURL: srv.URL, APIKey: "sk-test"}
	ctx := context.Background()
	homeA := t.TempDir()
	t.Setenv("VIVAT_HOME", homeA)
	p, err := project.CreateNamed("FileDelProject", project.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.Root, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	extra := []byte("to be deleted later")
	if err := os.WriteFile(filepath.Join(p.Root, "media", "a.bin"), extra, 0o644); err != nil {
		t.Fatal(err)
	}
	storeA := assets.NewStore(homeA)
	if res, err := Push(ctx, storeA, client, false); err != nil || res.Projects != 1 || len(res.BundleFailed) != 0 {
		t.Fatalf("initial push = %+v err=%v", res, err)
	}
	projects, _, _ := project.ListProjects()
	pid := projects[0].ID
	bundle, _, found, err := client.GetProject(ctx, pid)
	if err != nil || !found {
		t.Fatalf("get project: found=%v err=%v", found, err)
	}
	hasA := false
	for _, f := range bundle.Files {
		if f.Path == "media/a.bin" {
			hasA = true
		}
	}
	if !hasA {
		t.Fatalf("media/a.bin missing from initial manifest: %+v", bundle.Files)
	}
	// Delete one project file from the cloud (CAS on the project manifest).
	trashID, purgeAfter, conflict, err := client.RemoveProjectFile(ctx, pid, "media/a.bin", "dev-a", "cleanup")
	if err != nil || conflict || trashID == "" || purgeAfter == "" {
		t.Fatalf("RemoveProjectFile trash=%q purge=%q conflict=%v err=%v", trashID, purgeAfter, conflict, err)
	}
	bundle, _, _, _ = client.GetProject(ctx, pid)
	for _, f := range bundle.Files {
		if f.Path == "media/a.bin" {
			t.Fatalf("media/a.bin still in manifest after delete: %+v", bundle.Files)
		}
	}
	tombs, err := client.ListTombstones(ctx)
	if err != nil || len(tombs) != 1 || tombs[0].Kind != "project_file" || tombs[0].Path != "media/a.bin" || tombs[0].ObjectID != pid {
		t.Fatalf("tombstones = %+v err=%v", tombs, err)
	}
	// Pushing again from the device that still has media/a.bin locally must not
	// resurrect the deleted cloud file.
	if res, err := Push(ctx, storeA, client, false); err != nil || len(res.BundleFailed) != 0 {
		t.Fatalf("second push = %+v err=%v", res, err)
	}
	bundle, _, _, _ = client.GetProject(ctx, pid)
	for _, f := range bundle.Files {
		if f.Path == "media/a.bin" {
			t.Fatalf("media/a.bin resurrected by push: %+v", bundle.Files)
		}
	}
	// A new device pulling the project must not download the deleted file.
	homeB := t.TempDir()
	t.Setenv("VIVAT_HOME", homeB)
	if res, err := Pull(ctx, assets.NewStore(homeB), client, false); err != nil || res.Projects != 1 {
		t.Fatalf("pull on new device = %+v err=%v", res, err)
	}
	restored, _, _ := project.ListProjects()
	if len(restored) != 1 {
		t.Fatalf("restored projects = %+v", restored)
	}
	if _, statErr := os.Stat(filepath.Join(restored[0].Root, "media", "a.bin")); !os.IsNotExist(statErr) {
		t.Fatalf("deleted file should not be pulled to a new device: %v", statErr)
	}
}
