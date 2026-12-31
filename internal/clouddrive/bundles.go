package clouddrive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/project"
)

// Project and session bundles: the local asset store only holds media assets,
// while a usable project lives in its project folder (manifest, timeline docs,
// shared resources) and a usable session lives in ~/.vivat/sessions/*.jsonl.
// Each project/session becomes a per-object manifest in the cloud; every file
// payload is a content-addressed blob in the same Files API inventory.

type bundleFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type ProjectBundle struct {
	Version   int          `json:"version"`
	UpdatedAt string       `json:"updatedAt,omitempty"`
	ProjectID string       `json:"projectId"`
	Name      string       `json:"name"`
	Files     []bundleFile `json:"files"`
}

type sessionIndexEntry struct {
	ID        string `json:"id"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type SessionIndex struct {
	Version   int                 `json:"version"`
	UpdatedAt string              `json:"updatedAt,omitempty"`
	Sessions  []sessionIndexEntry `json:"sessions"`
}

const sessionIndexObjectID = "index"

func shaFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func shaBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func ignoredProjectName(name string) bool {
	switch name {
	case ".DS_Store", "Thumbs.db", "desktop.ini":
		return true
	}
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".lock") ||
		strings.HasSuffix(lower, ".swp") || strings.HasPrefix(lower, ".vivat-tmp-")
}

// scanProjectFiles walks a project folder: regular files only (no symlinks),
// relative POSIX paths, deterministic order, transient files ignored.
func scanProjectFiles(root string) ([]bundleFile, error) {
	out := []bundleFile{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		name := d.Name()
		if ignoredProjectName(name) {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		sha, size, herr := shaFile(path)
		if herr != nil {
			return herr
		}
		out = append(out, bundleFile{Path: filepath.ToSlash(rel), SHA256: sha, Size: size})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func safeRelPath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	parts := strings.Split(p, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("unsafe path %q", p)
		}
	}
	return strings.Join(parts, "/"), nil
}

func uploadFileBlob(ctx context.Context, client *Client, inv map[string]InventoryItem, path, sha string, size int64, dryRun bool) (uploaded bool, err error) {
	if _, ok := inv[sha]; ok {
		return false, nil
	}
	if dryRun {
		return true, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	name := filepath.Base(path)
	if len(name) > 120 {
		name = name[len(name)-120:]
	}
	id, uerr := client.UploadSmart(ctx, f, size, sha, name, "blob")
	if uerr != nil {
		return false, uerr
	}
	inv[sha] = InventoryItem{ID: id, SHA256: sha, SizeBytes: size}
	return true, nil
}

func uploadBytesBlob(ctx context.Context, client *Client, inv map[string]InventoryItem, data []byte, name string, dryRun bool) (string, bool, error) {
	sha := shaBytes(data)
	if _, ok := inv[sha]; ok {
		return sha, false, nil
	}
	if dryRun {
		return sha, true, nil
	}
	id, err := client.UploadSmart(ctx, bytes.NewReader(data), int64(len(data)), sha, name, "blob")
	if err != nil {
		return "", false, err
	}
	inv[sha] = InventoryItem{ID: id, SHA256: sha, SizeBytes: int64(len(data))}
	return sha, true, nil
}

func downloadWriteAtomic(ctx context.Context, client *Client, fileID, dest, wantSHA string) (int64, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			if err := sleepCtx(ctx, time.Duration(attempt)*300*time.Millisecond); err != nil {
				return 0, err
			}
		}
		n, err := downloadWriteAtomicOnce(ctx, client, fileID, dest, wantSHA)
		if err == nil {
			return n, nil
		}
		lastErr = err
	}
	return 0, lastErr
}

func downloadWriteAtomicOnce(ctx context.Context, client *Client, fileID, dest, wantSHA string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	rc, err := client.Download(ctx, fileID)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".vivat-sync-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(tmp, h), rc)
	if cerr == nil {
		cerr = tmp.Close()
	}
	if cerr != nil {
		_ = tmp.Close()
		return 0, cerr
	}
	got := hex.EncodeToString(h.Sum(nil))
	if wantSHA != "" && got != wantSHA {
		return 0, fmt.Errorf("downloaded blob sha mismatch (want %s got %s)", wantSHA, got)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return 0, err
	}
	return n, nil
}

// --- project push ---

type projectPushStats struct {
	projects      int
	filesUploaded int
	bytesUploaded int64
	failed        []string
}

func mergeProjectFiles(remote, local []bundleFile) []bundleFile {
	byPath := map[string]bundleFile{}
	for _, f := range remote {
		byPath[f.Path] = f
	}
	for _, f := range local {
		if rf, ok := byPath[f.Path]; ok && rf.SHA256 != "" && rf.SHA256 != f.SHA256 {
			// Never silently overwrite another device's version: keep the remote
			// content under a deterministic conflict path; local keeps the path.
			conflictPath := f.Path + ".conflict-" + shortSHA(rf.SHA256)
			byPath[conflictPath] = bundleFile{Path: conflictPath, SHA256: rf.SHA256, Size: rf.Size}
		}
		byPath[f.Path] = f
	}
	out := make([]bundleFile, 0, len(byPath))
	for _, f := range byPath {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func pushProjects(ctx context.Context, client *Client, inv map[string]InventoryItem, dryRun bool, skipProjects map[string]bool, projectTombs map[string]map[string]string) (projectPushStats, error) {
	var stats projectPushStats
	projects, _, err := project.ListProjects()
	if err != nil {
		return stats, err
	}
	for _, p := range projects {
		if skipProjects[p.ID] {
			continue
		}
		files, ferr := scanProjectFiles(p.Root)
		if ferr != nil {
			stats.failed = append(stats.failed, "project "+p.ID+": "+ferr.Error())
			continue
		}
		if tomb := projectTombs[p.ID]; len(tomb) > 0 {
			kept := files[:0]
			for _, f := range files {
				if base, ok := tomb[f.Path]; ok && (base == "" || base == f.SHA256) {
					continue // explicitly deleted cloud file: do not resurrect it
				}
				kept = append(kept, f)
			}
			files = kept
		}
		uploadOK := true
		for _, f := range files {
			path := filepath.Join(p.Root, filepath.FromSlash(f.Path))
			up, uerr := uploadFileBlob(ctx, client, inv, path, f.SHA256, f.Size, dryRun)
			if uerr != nil {
				stats.failed = append(stats.failed, "project "+p.ID+" "+f.Path+": "+uerr.Error())
				uploadOK = false
				continue
			}
			if up {
				stats.filesUploaded++
				stats.bytesUploaded += f.Size
			}
		}
		if !uploadOK {
			continue
		}
		ok := false
		for attempt := 0; attempt < 5; attempt++ {
			obj, found, gerr := client.GetObject(ctx, "project", p.ID)
			if gerr != nil {
				stats.failed = append(stats.failed, "project "+p.ID+": "+gerr.Error())
				break
			}
			var remoteFiles []bundleFile
			remoteSha := ""
			if found && obj != nil {
				remoteSha = obj.SHA
				var rm ProjectBundle
				if json.Unmarshal(obj.Payload, &rm) == nil {
					remoteFiles = rm.Files
				}
			}
			if tomb := projectTombs[p.ID]; len(tomb) > 0 {
				keptR := remoteFiles[:0]
				for _, f := range remoteFiles {
					if base, ok := tomb[f.Path]; ok && (base == "" || base == f.SHA256) {
						continue
					}
					keptR = append(keptR, f)
				}
				remoteFiles = keptR
			}
			merged := mergeProjectFiles(remoteFiles, files)
			manifest := ProjectBundle{
				Version: 1, UpdatedAt: time.Now().UTC().Format(time.RFC3339),
				ProjectID: p.ID, Name: p.Name, Files: merged,
			}
			if dryRun {
				ok = true
				break
			}
			payload, merr := json.Marshal(manifest)
			if merr != nil {
				stats.failed = append(stats.failed, "project "+p.ID+": "+merr.Error())
				break
			}
			_, conflict, perr := client.PutObjectCAS(ctx, "project", p.ID, payload, remoteSha, !found)
			if perr != nil {
				stats.failed = append(stats.failed, "project "+p.ID+": "+perr.Error())
				break
			}
			if !conflict {
				ok = true
				break
			}
		}
		if ok {
			stats.projects++
		}
	}
	return stats, nil
}

// --- project pull ---

type projectPullStats struct {
	projects        int
	filesDownloaded int
	bytesDownloaded int64
	conflicts       []string
	missingBlob     []string
	failed          []string
}

func sanitizeProjectDirName(name, id string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if out == "" || out == "." || out == ".." {
		out = "project-" + id
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func pullProjects(ctx context.Context, client *Client, inv map[string]InventoryItem, dryRun bool, skipProjects map[string]bool, projectTombs map[string]map[string]string) (projectPullStats, error) {
	var stats projectPullStats
	objs, err := client.ListObjects(ctx, "project")
	if err != nil {
		return stats, err
	}
	localProjects, _, _ := project.ListProjects()
	localByID := map[string]string{}
	for _, p := range localProjects {
		localByID[p.ID] = p.Root
	}
	for _, sum := range objs {
		if skipProjects[sum.ID] {
			continue
		}
		obj, found, gerr := client.GetObject(ctx, "project", sum.ID)
		if gerr != nil || !found {
			if gerr != nil {
				stats.failed = append(stats.failed, "project "+sum.ID+": "+gerr.Error())
			}
			continue
		}
		var manifest ProjectBundle
		if jerr := json.Unmarshal(obj.Payload, &manifest); jerr != nil {
			stats.failed = append(stats.failed, "project "+sum.ID+": invalid manifest")
			continue
		}
		root, ok := localByID[manifest.ProjectID]
		if !ok {
			storeDir := project.StoreDir()
			if !dryRun {
				if mkErr := os.MkdirAll(storeDir, 0o755); mkErr != nil {
					stats.failed = append(stats.failed, "project "+manifest.ProjectID+": "+mkErr.Error())
					continue
				}
			}
			dirName := sanitizeProjectDirName(manifest.Name, manifest.ProjectID)
			root = filepath.Join(storeDir, dirName)
			if _, statErr := os.Stat(root); statErr == nil {
				// Directory exists but is not a known project with this ID.
				root = filepath.Join(storeDir, dirName+"-"+manifest.ProjectID)
			}
		}
		files := manifest.Files
		if tomb := projectTombs[manifest.ProjectID]; len(tomb) > 0 {
			kept := files[:0]
			for _, f := range files {
				if base, ok := tomb[f.Path]; ok && (base == "" || base == f.SHA256) {
					continue // deleted cloud file: do not download
				}
				kept = append(kept, f)
			}
			files = kept
		}
		fileOK := true
		for _, f := range files {
			rel, rerr := safeRelPath(f.Path)
			if rerr != nil {
				stats.failed = append(stats.failed, "project "+manifest.ProjectID+": "+rerr.Error())
				continue
			}
			target := filepath.Join(root, filepath.FromSlash(rel))
			// guard against escaping via weird paths
			if relCheck, _ := filepath.Rel(root, target); strings.HasPrefix(relCheck, "..") {
				stats.failed = append(stats.failed, "project "+manifest.ProjectID+": unsafe path "+f.Path)
				continue
			}
			if existingSha, _, herr := shaFile(target); herr == nil {
				if existingSha == f.SHA256 {
					continue
				}
				// Local file differs: keep local and store the cloud copy as a
				// conflict file (content-addressed suffix avoids duplicates).
				conflictPath := target + ".conflict-" + shortSHA(f.SHA256)
				stats.conflicts = append(stats.conflicts, rel)
				if _, cerr := os.Stat(conflictPath); cerr == nil {
					continue
				}
				if dryRun {
					stats.filesDownloaded++
					stats.bytesDownloaded += f.Size
					continue
				}
				it, hasBlob := inv[f.SHA256]
				if !hasBlob {
					stats.missingBlob = append(stats.missingBlob, manifest.ProjectID+":"+f.Path)
					continue
				}
				n, derr := downloadWriteAtomic(ctx, client, it.ID, conflictPath, f.SHA256)
				if derr != nil {
					stats.failed = append(stats.failed, "project "+manifest.ProjectID+" "+f.Path+": "+derr.Error())
					fileOK = false
					continue
				}
				stats.filesDownloaded++
				stats.bytesDownloaded += n
				continue
			}
			if dryRun {
				if _, has := inv[f.SHA256]; !has {
					stats.missingBlob = append(stats.missingBlob, manifest.ProjectID+":"+f.Path)
					fileOK = false
					continue
				}
				stats.filesDownloaded++
				stats.bytesDownloaded += f.Size
				continue
			}
			it, hasBlob := inv[f.SHA256]
			if !hasBlob {
				stats.missingBlob = append(stats.missingBlob, manifest.ProjectID+":"+f.Path)
				fileOK = false
				continue
			}
			n, derr := downloadWriteAtomic(ctx, client, it.ID, target, f.SHA256)
			if derr != nil {
				stats.failed = append(stats.failed, "project "+manifest.ProjectID+" "+f.Path+": "+derr.Error())
				fileOK = false
				continue
			}
			stats.filesDownloaded++
			stats.bytesDownloaded += n
		}
		if fileOK {
			stats.projects++
		}
	}
	return stats, nil
}

func downloadBytesRetry(ctx context.Context, client *Client, fileID string, limit int64) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			if err := sleepCtx(ctx, time.Duration(attempt)*300*time.Millisecond); err != nil {
				return nil, err
			}
		}
		rc, err := client.Download(ctx, fileID)
		if err != nil {
			lastErr = err
			continue
		}
		b, rerr := io.ReadAll(io.LimitReader(rc, limit))
		_ = rc.Close()
		if rerr == nil {
			return b, nil
		}
		lastErr = rerr
	}
	return nil, lastErr
}

func shortSHA(sha string) string {
	if len(sha) >= 8 {
		return sha[:8]
	}
	return sha
}

// --- sessions ---

type sessionPushStats struct {
	sessions      int
	filesUploaded int
	bytesUploaded int64
	failed        []string
}

type sessionPullStats struct {
	sessions        int
	filesDownloaded int
	bytesDownloaded int64
	missingBlob     []string
	failed          []string
}

type localSession struct {
	ID   string
	Path string
	SHA  string
	Size int64
}

func localSessions() []localSession {
	dir := filepath.Join(config.Home(), "sessions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]localSession, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		sha, size, herr := shaFile(path)
		if herr != nil {
			continue
		}
		out = append(out, localSession{ID: strings.TrimSuffix(e.Name(), ".jsonl"), Path: path, SHA: sha, Size: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func countLocalProjects() int {
	projects, _, err := project.ListProjects()
	if err != nil {
		return 0
	}
	return len(projects)
}

func countLocalSessions() int { return len(localSessions()) }

// mergeJSONL unions two append-only session files by entry id (raw lines kept
// verbatim; local order first, then unseen remote lines).
func mergeJSONL(local, remote []byte) []byte {
	lineKey := func(line []byte) string {
		var head struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(line, &head) == nil && strings.TrimSpace(head.ID) != "" {
			return head.ID
		}
		return "raw:" + shaBytes(line)
	}
	seen := map[string]bool{}
	var lines [][]byte
	addAll := func(data []byte) {
		for _, raw := range bytes.Split(data, []byte("\n")) {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) == 0 {
				continue
			}
			key := lineKey(trimmed)
			if seen[key] {
				continue
			}
			seen[key] = true
			cp := make([]byte, len(trimmed))
			copy(cp, trimmed)
			lines = append(lines, cp)
		}
	}
	addAll(local)
	addAll(remote)
	if len(lines) == 0 {
		return nil
	}
	return append(bytes.Join(lines, []byte("\n")), '\n')
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vivat-sync-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func pushSessions(ctx context.Context, client *Client, inv map[string]InventoryItem, dryRun bool, skipSessions map[string]bool) (sessionPushStats, error) {
	var stats sessionPushStats
	for attempt := 0; attempt < 5; attempt++ {
		obj, found, gerr := client.GetObject(ctx, "session", sessionIndexObjectID)
		if gerr != nil {
			return stats, gerr
		}
		remoteSha := ""
		var idx SessionIndex
		idx.Version = 1
		if found && obj != nil {
			remoteSha = obj.SHA
			if jerr := json.Unmarshal(obj.Payload, &idx); jerr != nil {
				idx = SessionIndex{Version: 1}
			}
		}
		if idx.Version == 0 {
			idx.Version = 1
		}
		remoteByID := map[string]sessionIndexEntry{}
		for _, e := range idx.Sessions {
			remoteByID[e.ID] = e
		}
		local := localSessions()
		entries := map[string]sessionIndexEntry{}
		for id, e := range remoteByID {
			if skipSessions[id] {
				continue
			}
			entries[id] = e
		}
		for _, ls := range local {
			if skipSessions[ls.ID] {
				continue
			}
			sha := ls.SHA
			size := ls.Size
			if re, has := remoteByID[ls.ID]; has && re.SHA256 != "" && re.SHA256 != sha {
				// Another device pushed a different snapshot: merge both JSONL
				// files (append-only entries union) instead of overwriting.
				if it, hasBlob := inv[re.SHA256]; hasBlob && !dryRun {
					if remoteBytes, rerr := downloadBytesRetry(ctx, client, it.ID, 64<<20); rerr == nil {
						localBytes, _ := os.ReadFile(ls.Path)
						merged := mergeJSONL(localBytes, remoteBytes)
						if len(merged) > 0 {
							msha := shaBytes(merged)
							if msha != sha {
								if _, up, uerr := uploadBytesBlob(ctx, client, inv, merged, ls.ID+".jsonl", false); uerr == nil && up {
									stats.filesUploaded++
									stats.bytesUploaded += int64(len(merged))
								}
								if werr := writeFileAtomic(ls.Path, merged); werr == nil {
									sha, size = msha, int64(len(merged))
								}
							}
						}
					}
				}
			}
			if _, hasBlob := inv[sha]; !hasBlob {
				if dryRun {
					stats.filesUploaded++
					stats.bytesUploaded += size
				} else {
					up, uerr := uploadFileBlob(ctx, client, inv, ls.Path, sha, size, false)
					if uerr != nil {
						stats.failed = append(stats.failed, "session "+ls.ID+": "+uerr.Error())
						continue
					}
					if up {
						stats.filesUploaded++
						stats.bytesUploaded += size
					}
				}
			}
			entries[ls.ID] = sessionIndexEntry{ID: ls.ID, SHA256: sha, Size: size, UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
		}
		mergedEntries := make([]sessionIndexEntry, 0, len(entries))
		for _, e := range entries {
			mergedEntries = append(mergedEntries, e)
		}
		sort.Slice(mergedEntries, func(i, j int) bool { return mergedEntries[i].ID < mergedEntries[j].ID })
		idx.Sessions = mergedEntries
		idx.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if dryRun {
			stats.sessions = len(local)
			return stats, nil
		}
		payload, merr := json.Marshal(idx)
		if merr != nil {
			return stats, merr
		}
		_, conflict, perr := client.PutObjectCAS(ctx, "session", sessionIndexObjectID, payload, remoteSha, !found)
		if perr != nil {
			return stats, perr
		}
		if conflict {
			continue
		}
		stats.sessions = len(local)
		return stats, nil
	}
	stats.failed = append(stats.failed, "session index conflict persisted after retries")
	return stats, nil
}

func pullSessions(ctx context.Context, client *Client, inv map[string]InventoryItem, dryRun bool, skipSessions map[string]bool) (sessionPullStats, error) {
	var stats sessionPullStats
	objs, err := client.ListObjects(ctx, "session")
	if err != nil {
		return stats, err
	}
	dir := filepath.Join(config.Home(), "sessions")
	for _, sum := range objs {
		obj, found, gerr := client.GetObject(ctx, "session", sum.ID)
		if gerr != nil || !found {
			if gerr != nil {
				stats.failed = append(stats.failed, "session "+sum.ID+": "+gerr.Error())
			}
			continue
		}
		var idx SessionIndex
		if jerr := json.Unmarshal(obj.Payload, &idx); jerr != nil {
			stats.failed = append(stats.failed, "session "+sum.ID+": invalid index")
			continue
		}
		ok := true
		for _, e := range idx.Sessions {
			if skipSessions[e.ID] {
				continue
			}
			rel, rerr := safeRelPath(e.ID + ".jsonl")
			if rerr != nil {
				stats.failed = append(stats.failed, "session "+e.ID+": unsafe id")
				ok = false
				continue
			}
			target := filepath.Join(dir, filepath.FromSlash(rel))
			localSha := ""
			if s, _, herr := shaFile(target); herr == nil {
				localSha = s
			}
			if localSha == e.SHA256 {
				continue
			}
			if dryRun {
				if _, has := inv[e.SHA256]; !has {
					stats.missingBlob = append(stats.missingBlob, "session:"+e.ID)
					ok = false
					continue
				}
				stats.filesDownloaded++
				stats.bytesDownloaded += e.Size
				continue
			}
			it, hasBlob := inv[e.SHA256]
			if !hasBlob {
				stats.missingBlob = append(stats.missingBlob, "session:"+e.ID)
				ok = false
				continue
			}
			if localSha == "" {
				n, derr := downloadWriteAtomic(ctx, client, it.ID, target, e.SHA256)
				if derr != nil {
					stats.failed = append(stats.failed, "session "+e.ID+": "+derr.Error())
					ok = false
					continue
				}
				stats.filesDownloaded++
				stats.bytesDownloaded += n
				continue
			}
			// Both sides have content: download the remote snapshot and union
			// the append-only JSONL entries; fall back to a conflict copy.
			remoteBytes, rerr := downloadBytesRetry(ctx, client, it.ID, 64<<20)
			if rerr != nil {
				stats.failed = append(stats.failed, "session "+e.ID+": "+rerr.Error())
				ok = false
				continue
			}
			localBytes, _ := os.ReadFile(target)
			merged := mergeJSONL(localBytes, remoteBytes)
			if len(merged) == 0 {
				stats.failed = append(stats.failed, "session "+e.ID+": empty merge")
				ok = false
				continue
			}
			if werr := writeFileAtomic(target, merged); werr != nil {
				stats.failed = append(stats.failed, "session "+e.ID+": "+werr.Error())
				ok = false
				continue
			}
			stats.filesDownloaded++
			stats.bytesDownloaded += int64(len(merged))
		}
		if ok {
			stats.sessions++
		}
	}
	return stats, nil
}
