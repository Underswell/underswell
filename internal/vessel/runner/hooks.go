package runner

import (
	"sync/atomic"

	"underswell/internal/vessel/executor"
	"underswell/internal/vessel/record"
)

// stepHooks record each step boundary in the slot before it is crossed (section 2.4): launch_intent,
// started with pid and start time, and each step's exit; step holds the running step for heartbeats.
func (r *Runner) stepHooks(step *atomic.Int32) executor.Hooks {
	return executor.Hooks{
		Launch: func(n int) error {
			step.Store(int32(n))
			r.st.Phase = record.LaunchIntent
			r.st.Steps = append(r.st.Steps, record.Step{N: n, Launched: true})
			if err := r.save(); err != nil {
				return err
			}
			r.hold("launch_intent")
			return nil
		},
		Started: func(n, pid int, st uint64) error {
			r.st.Phase = record.Started
			last := &r.st.Steps[len(r.st.Steps)-1]
			last.PID, last.StartTime = pid, st
			return r.save()
		},
		Done: func(n int, exit *int, ms int64) error {
			last := &r.st.Steps[len(r.st.Steps)-1]
			last.Done, last.Exit, last.DurationMillis = true, exit, ms
			return r.save()
		},
	}
}
