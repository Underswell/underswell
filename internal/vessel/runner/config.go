// Package runner is the UW Vessel runner: it talks to one server connection through the runner
// listener, holds one execution slot, and recovers conservatively.
package runner

import "path/filepath"

// ToolProbe is a configured tool and the argv that prints its version.
type ToolProbe struct {
	Name        string
	VersionArgv []string
}

// Mount is the filesystem the data root must be on: the runner fails closed without it.
type Mount struct{ Path, Source, FSType string }

// Config is the runner's configuration file (no secret). Times are seconds.
type Config struct {
	ConnID, ServerURL, Name, DataRoot, Path, Lang string
	JobEnv                                        map[string]string
	Tools                                         []ToolProbe
	Mount                                         Mount
	HeartbeatSeconds, ClaimWaitSeconds            int
	ExpiryMarginSeconds, GraceSeconds             int
	BackoffCapSeconds, Retain                     int

	// WindowsJobSID and WindowsJobCredentialFile identify the installed Windows job account
	// and its protected credential path. Both are nonsecret and may be omitted on Unix.
	// LoadConfig never opens the credential file.
	WindowsJobSID, WindowsJobCredentialFile string

	// Role selects the account pair: empty is the general runner (uwvessel and uwjob), "verify" the
	// verify runner (uwverifier and uwverify). Check refuses any other value.
	Role string

	// The macOS host record, written at installation: the digest of the launchd override database or the
	// reason it is not available, the job domain observation and the DNS control name. All empty
	// elsewhere; once any is set, Check requires all of it, well formed.
	OverrideSHA256, OverrideUnavailable, JobDomain, DNSControlName string
}

// StateDir is the state directory under the data root.
func (c Config) StateDir() string { return filepath.Join(c.DataRoot, "state") }

// ExecDir is the directory of one execution of this connection.
func (c Config) ExecDir(id string) string {
	return filepath.Join(c.StateDir(), "connections", c.ConnID, "exec", id)
}
