package cli

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// startExportProgressPoller watches a ProgressFile written by timeline.Export
// (in this process or in the warm render daemon) and mirrors the encode ratio
// into the background export job record. The returned stop function waits for
// the goroutine and removes the progress file.
func startExportProgressPoller(jobFile, progressPath string) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		last := -1.0
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				raw, err := os.ReadFile(progressPath)
				if err != nil {
					continue
				}
				ratio, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
				if err != nil || ratio < 0 || ratio > 1 {
					continue
				}
				if ratio <= last || ratio-last < 0.01 {
					continue
				}
				last = ratio
				_ = updateExportJobFile(jobFile, map[string]any{"progress": ratio})
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-done
			_ = os.Remove(progressPath)
		})
	}
}
