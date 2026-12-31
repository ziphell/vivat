// Package storageops summarizes local storage usage and runs the local
// retention sweep (scratch runs, finished export-job records, expired frame
// previews). It is shared by the HTTP storage API; the CLI keeps its own
// equivalent path for terminal formatting.
package storageops

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/assets"
	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/exportjob"
	"github.com/vivat-ai/vivat/internal/llmthread"
)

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

// Stats summarizes local usage grouped by the three dimensions:
// assets / tasks / resources.
func Stats(home string) map[string]any {
	assetsDir := filepath.Join(home, "assets", "blobs")
	jobsDir := filepath.Join(home, "jobs")
	exportDir := filepath.Join(home, "export-jobs")
	tmpRoot := config.ScratchRoot()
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
		"home":            home,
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
		"pluginsDir":      filepath.Join(home, "plugins"),
		"pricesDir":       filepath.Join(home, "prices"),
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

// GC removes scratch runs, finished export-job records, old OS-temp export
// working files and expired frame previews older than the given ages. It
// never touches the asset library or running jobs.
func GC(home string, now time.Time, dryRun bool, tmpMaxAge, exportJobsMaxAge time.Duration) map[string]any {
	tmpRoot := config.ScratchRoot()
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

	osTempDir := os.TempDir()
	osExportRemoved := make([]string, 0)
	var osExportFreed int64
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

	exportDir := filepath.Join(home, "export-jobs")
	removedJobs := make([]string, 0)
	skippedJobs := 0
	var freedJobs int64
	if entries, err := os.ReadDir(exportDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			stem := name
			switch {
			case strings.HasSuffix(name, ".json"):
				stem = strings.TrimSuffix(name, ".json")
			case strings.HasSuffix(name, ".log"):
				stem = strings.TrimSuffix(name, ".log")
			case strings.HasSuffix(name, ".lock"):
				stem = strings.TrimSuffix(name, ".lock")
			case strings.HasSuffix(name, ".progress"):
				stem = strings.TrimSuffix(name, ".progress")
			default:
				continue
			}
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			path := filepath.Join(exportDir, name)
			if strings.HasSuffix(name, ".json") {
				if job, lerr := exportjob.Load(path); lerr == nil {
					if status, _ := job["status"].(string); status == "running" {
						skippedJobs++
						continue
					}
					if exportjob.Refresh(job)["status"] == "running" {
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
		}
	}

	removedPreviews := make([]string, 0)
	previewSkipped := 0
	var previewFreed int64
	preparedDir := filepath.Join(home, "threads", "prepared")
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

	// Staging attachments (uploaded but never sent to a session) expire after
	// DefaultStagingAttachmentTTL; session-bound attachments are never touched.
	stagingDeleted, stagingFreed, _ := assets.NewStore(home).CleanupStagingAttachments(now, assets.DefaultStagingAttachmentTTL, dryRun)

	return map[string]any{
		"stagingAttachmentsDeleted":    stagingDeleted,
		"stagingAttachmentsFreedBytes": stagingFreed,
		"tmpDir":                       tmpRoot,
		"tmpRemoved":                   removedTmp,
		"tmpSkipped":                   skippedTmp,
		"tmpFreedBytes":                freedTmp,
		"exportJobsRemoved":            removedJobs,
		"exportJobsSkipped":            skippedJobs,
		"exportJobsFreed":              freedJobs,
		"osTempExportsRemoved":         osExportRemoved,
		"osTempExportsFreedBytes":      osExportFreed,
		"framePreviewsRemoved":         removedPreviews,
		"framePreviewsSkipped":         previewSkipped,
		"framePreviewsFreedBytes":      previewFreed,
	}
}
