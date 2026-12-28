package engine

import (
	"encoding/json"

	"underswell/internal/evidence"
	"underswell/internal/sandbox"
)

// KindSandboxLimits is the entry of an attempt run under limits other than today's: the evidence names the values
// used. At the defaults there is no such entry, and the ledger is as before.
const KindSandboxLimits = "sandbox-limits"

// SubjectSandboxLimits is its subject.
const SubjectSandboxLimits = "sandbox/limits"

// sandboxLimitsEntry is the entry of the configured limits, and false at the defaults.
func sandboxLimitsEntry() (evidence.Entry, bool, error) {
	l := sandbox.ToolLimits()
	if l == sandbox.DefaultLimits() {
		return evidence.Entry{}, false, nil
	}
	raw, err := json.Marshal(map[string]any{"cpus": l.CPUs, "memory": l.Memory, "tmpfs_bytes": l.TmpfsBytes, "tool_timeout": l.ToolTimeout.String()})
	if err != nil {
		return evidence.Entry{}, false, err
	}
	e, err := evidence.NewEntry(KindSandboxLimits, SubjectSandboxLimits, raw)
	return e, err == nil, err
}
