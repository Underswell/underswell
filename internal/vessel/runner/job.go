package runner

import (
	"path/filepath"
	"sync/atomic"
	"time"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/wire"
)

// job is the executor's view of x: its directories, the configured PATH, language and variables.
func (r *Runner) job(x wire.Execution, cancel chan struct{}, step *atomic.Int32) executor.Job {
	dir := r.Cfg.ExecDir(x.ExecutionID)
	work := filepath.Join(dir, "work")
	return executor.Job{ExecutionID: x.ExecutionID, Workspace: work, LogDir: filepath.Join(dir, "logs"),
		Home: filepath.Join(work, ".uw-home"), Tmp: filepath.Join(work, ".uw-tmp"), Path: r.Cfg.Path, Lang: r.Cfg.Lang,
		JobEnv: r.Cfg.JobEnv, Tools: x.Requirements.Tools, Steps: x.Steps, LogBytes: x.Limits.LogBytes,
		Timeout: time.Duration(x.TimeoutSeconds) * time.Second, Grace: time.Duration(r.Cfg.GraceSeconds) * time.Second,
		Role: r.Cfg.Role, CgroupProcs: r.CgroupProcs, Cancel: cancel, Hooks: r.stepHooks(step),
		WindowsJobSID: r.Cfg.WindowsJobSID, WindowsJobCredentialFile: r.Cfg.WindowsJobCredentialFile}
}
