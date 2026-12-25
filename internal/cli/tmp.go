package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/llmthread"
)

// vivatTmpRoot is the scratch root: $VIVAT_TMP when set, else $VIVAT_HOME/tmp.
func vivatTmpRoot() string { return config.ScratchRoot() }

func newTmpRunDir() (string, error) {
	root := vivatTmpRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	var b [3]byte
	_, _ = rand.Read(b[:])
	dir := filepath.Join(root, fmt.Sprintf("%d-%s", time.Now().UnixMilli(), hex.EncodeToString(b[:])))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// cmdTmp hands out a scratch directory for this run. Files there are
// expendable: they are not in the asset library and `vivat storage gc` removes
// runs older than its TTL. Promote something worth keeping with
// `vivat asset add <file>` (or `vivat draft add <file>`).
func cmdTmp(e *env, args []string) int {
	fs := newFlagSet("tmp")
	asJSON := fs.Bool("json", false, "JSON output")
	rootOnly := fs.Bool("root", false, "print the scratch root without creating a run directory")
	if err := parseFlagSet(fs, args); err != nil {
		fmt.Fprintln(e.err, err)
		return ExitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(e.err, "usage: vivat tmp [--root] [--json]")
		return ExitUsage
	}
	root := vivatTmpRoot()
	path := root
	if !*rootOnly {
		dir, err := newTmpRunDir()
		if err != nil {
			fmt.Fprintln(e.err, err)
			return ExitError
		}
		path = dir
	}
	if *asJSON {
		_ = writeJSON(e.out, "vivat.cli-tmp@1", map[string]any{
			"ok": true, "path": path, "root": root, "ttl": "24h",
			"note": "expendable scratch; run `vivat asset add <file>` to keep something",
		})
		return ExitOK
	}
	fmt.Fprintln(e.out, path)
	return ExitOK
}

func dirSize(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func countEntries(dir, suffix string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || (suffix != "" && !strings.HasSuffix(entry.Name(), suffix)) {
			continue
		}
		count++
	}
	return count
}

// localStorageStats summarizes the local data directories for `storage status`.
func localStorageStats() map[string]any {
	home := config.Home()
	assetsDir := filepath.Join(home, "assets", "blobs")
	jobsDir := filepath.Join(home, "jobs")
	exportDir := filepath.Join(home, "export-jobs")
	tmpRoot := vivatTmpRoot()
	runs, err := os.ReadDir(tmpRoot)
	runCount := 0
	if err == nil {
		for _, entry := range runs {
			if entry.IsDir() {
				runCount++
			}
		}
	}
	assetsCount := countEntries(filepath.Join(home, "assets", "meta"), ".json")
	assetsBytes := dirSize(assetsDir)
	jobsCount := countEntries(jobsDir, ".json")
	exportCount := countEntries(exportDir, ".json")
	exportBytes := dirSize(exportDir)
	tmpBytes := dirSize(tmpRoot)
	modelsBytes := dirSize(filepath.Join(home, "models"))
	preparedDir := filepath.Join(home, "threads", "prepared")
	preparedEntries := countEntries(preparedDir, ".json")
	preparedBytes := dirSize(preparedDir)
	vectorsBytes := dirSize(filepath.Join(home, "vectors"))
	return map[string]any{
		"assets":          assetsCount,
		"assetsBytes":     assetsBytes,
		"jobs":            jobsCount,
		"exportJobs":      exportCount,
		"exportJobsBytes": exportBytes,
		"tmpDir":          tmpRoot,
		"tmpRuns":         runCount,
		"tmpBytes":        tmpBytes,
		"modelsBytes":     modelsBytes,
		"preparedEntries": preparedEntries,
		"preparedBytes":   preparedBytes,
		"vectorsBytes":    vectorsBytes,
		// The same numbers grouped by dimension (assets / tasks / resources).
		"dimensions": map[string]any{
			"assets": map[string]any{"count": assetsCount, "bytes": assetsBytes},
			"tasks":  map[string]any{"jobs": jobsCount, "exportJobs": exportCount, "bytes": exportBytes},
			"resources": map[string]any{
				"modelsBytes": modelsBytes, "scratchRuns": runCount, "scratchBytes": tmpBytes,
				"preparedEntries": preparedEntries, "preparedBytes": preparedBytes, "vectorsBytes": vectorsBytes,
			},
		},
	}
}

// gcLocal removes scratch runs and finished export-job records older than the
// given ages. It never touches the asset library, jobs of running processes, or
// anything a draft/timeline references.
func gcLocal(now time.Time, dryRun bool, tmpMaxAge, exportJobsMaxAge time.Duration) map[string]any {
	tmpRoot := vivatTmpRoot()
	removedTmp := make([]string, 0)
	skippedTmp := 0
	var freedTmp int64
	if entries, err := os.ReadDir(tmpRoot); err == nil {
		for _, entry := range entries {
			path := filepath.Join(tmpRoot, entry.Name())
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			if now.Sub(info.ModTime()) < tmpMaxAge {
				skippedTmp++
				continue
			}
			size := dirSize(path)
			if !dryRun {
				if rerr := os.RemoveAll(path); rerr != nil {
					skippedTmp++
					continue
				}
			}
			removedTmp = append(removedTmp, path)
			freedTmp += size
		}
	}

	// Export working files from older builds (and hard-killed runs that predate the move
	// under $VIVAT_HOME/tmp) live in the OS temp directory as vivat-export-*.bin.
	osTempDir := os.TempDir()
	osExportRemoved := make([]string, 0)
	osExportFreed := int64(0)
	if entries, err := os.ReadDir(osTempDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasPrefix(name, "vivat-export-") || !strings.HasSuffix(name, ".bin") {
				continue
			}
			info, ierr := entry.Info()
			if ierr != nil || now.Sub(info.ModTime()) < tmpMaxAge {
				continue
			}
			path := filepath.Join(osTempDir, name)
			if !dryRun {
				if rerr := os.Remove(path); rerr != nil {
					continue
				}
			}
			osExportRemoved = append(osExportRemoved, path)
			osExportFreed += info.Size()
		}
	}

	exportDir := filepath.Join(config.Home(), "export-jobs")
	removedJobs := make([]string, 0)
	skippedJobs := 0
	var freedJobs int64
	if entries, err := os.ReadDir(exportDir); err == nil {
		jsonStems := map[string]bool{}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
				jsonStems[strings.TrimSuffix(entry.Name(), ".json")] = true
			}
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			stem := name
			if strings.HasSuffix(name, ".json") {
				stem = strings.TrimSuffix(name, ".json")
			} else if strings.HasSuffix(name, ".log") {
				stem = strings.TrimSuffix(name, ".log")
			} else if strings.HasSuffix(name, ".lock") {
				stem = strings.TrimSuffix(name, ".lock")
			} else if strings.HasSuffix(name, ".progress") {
				stem = strings.TrimSuffix(name, ".progress")
			} else {
				continue
			}
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			path := filepath.Join(exportDir, name)
			if strings.HasSuffix(name, ".json") {
				job, lerr := loadExportJob(path)
				if lerr == nil {
					if status, _ := job["status"].(string); status == "running" {
						skippedJobs++
						continue
					}
					if refreshExportJob(job)["status"] == "running" {
						skippedJobs++
						continue
					}
				}
			}
			if now.Sub(info.ModTime()) < exportJobsMaxAge {
				skippedJobs++
				continue
			}
			size := info.Size()
			if !dryRun {
				if rerr := os.Remove(path); rerr != nil {
					skippedJobs++
					continue
				}
			}
			freedJobs += size
			if strings.HasSuffix(name, ".json") {
				removedJobs = append(removedJobs, stem)
			}
			_ = jsonStems
		}
	}

	// Cached video-frame previews (GET /api/assets/<id>/frame) live under
	// threads/prepared/frame-preview-*.d and expire after FramePreviewCacheTTL.
	removedPreviews := make([]string, 0)
	previewSkipped := 0
	var previewFreed int64
	preparedDir := filepath.Join(config.Home(), "threads", "prepared")
	if entries, err := os.ReadDir(preparedDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), llmthread.FramePreviewCachePrefix) {
				continue
			}
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			if now.Sub(info.ModTime()) < llmthread.FramePreviewCacheTTL {
				previewSkipped++
				continue
			}
			path := filepath.Join(preparedDir, entry.Name())
			size := dirSize(path)
			if !dryRun {
				if rerr := os.RemoveAll(path); rerr != nil {
					previewSkipped++
					continue
				}
			}
			removedPreviews = append(removedPreviews, path)
			previewFreed += size
		}
	}

	return map[string]any{
		"tmpDir":                  tmpRoot,
		"tmpRemoved":              removedTmp,
		"tmpSkipped":              skippedTmp,
		"tmpFreedBytes":           freedTmp,
		"exportJobsRemoved":       removedJobs,
		"exportJobsSkipped":       skippedJobs,
		"exportJobsFreed":         freedJobs,
		"osTempExportsRemoved":    osExportRemoved,
		"osTempExportsFreedBytes": osExportFreed,
		"framePreviewsRemoved":    removedPreviews,
		"framePreviewsSkipped":    previewSkipped,
		"framePreviewsFreedBytes": previewFreed,
	}
}
