// Package indexbg starts an opt-in background embedding-index sync for CLI
// commands when config.embed.autoIndex is enabled. It is off by default:
// installing the embedding model, uploading, generating and asset add never
// index unless the user opted in. The helper is the vivat CLI itself
// (`vivat embed index --json`), so it uses the same job tracking and the
// cross-process index lock as a manual run.
package indexbg

import (
	"os"
	"os/exec"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/embed"
	"github.com/vivat-ai/vivat/internal/jobs"
	"github.com/vivat-ai/vivat/internal/proc"
)

// Executable resolves the CLI binary used for the helper (tests may override).
var Executable = os.Executable

// Enabled reports whether embed.autoIndex is on and the local embedding model
// plus onnxruntime-web runtime are installed.
func Enabled(home string) bool {
	cfg, err := config.Load()
	if err != nil || !cfg.Embed.AutoIndex {
		return false
	}
	return embed.ModelInstalled(home, embed.DefaultModel) && embed.RuntimeInstalled(home)
}

// TriggerIfEnabled launches `vivat embed index --json` detached when Enabled.
// It never blocks the caller and never fails a command: the sync runs as a
// normal index task (job kind=index) and the index lock serializes it with any
// other sync.
func TriggerIfEnabled(home string) bool {
	if !Enabled(home) {
		return false
	}
	// Single-flight: if an index task is already running (possibly spawned by an
	// earlier gen/asset add), let it pick up the new assets on a later sync
	// rather than piling up helper processes.
	if list, lerr := jobs.NewStore(home).List(); lerr == nil {
		for _, j := range list {
			if j.Kind == "index" && j.Status == jobs.StatusRunning {
				return false
			}
		}
	}
	exe, err := Executable()
	if err != nil || exe == "" {
		return false
	}
	cmd := exec.Command(exe, "embed", "index", "--json")
	cmd.Env = os.Environ()
	if devnull, derr := os.OpenFile(os.DevNull, os.O_WRONLY, 0); derr == nil {
		cmd.Stdout = devnull
		cmd.Stderr = devnull
		defer devnull.Close()
	}
	cmd.SysProcAttr = proc.DetachedSysProcAttr()
	if err := cmd.Start(); err != nil {
		return false
	}
	_ = cmd.Process.Release()
	return true
}
