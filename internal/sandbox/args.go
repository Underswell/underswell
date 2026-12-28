// Package sandbox creates, uses and destroys the step 1 tool sandbox of one attempt (approved): a
// container from the uw-sandbox image holding the attempt's worktree, with no network, no Docker
// socket and no CLI session.
//
// The container-creation arguments are built here, as pure functions, and every container the
// engine creates for the sandbox goes through them, so a test can assert every flag of the note
// without Docker. Nothing here decides a flag, a limit, a UID or a mount: each value below is
// fixed.
package sandbox

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"underswell/internal/writepaths"
)

const (
	// Users ("Images"): the sandbox is 10002; the shared group, which the identity container (10001)
	// also belongs to, is 10100.
	SandboxUser = "10002:10100"
	SandboxUID  = 10002
	SharedGID   = 10100

	SockDir  = "/run/uw"
	SockPath = SockDir + "/mcp.sock"
	WorkDir  = "/work"

	// Starting limits of the sandbox row ("Flags for every agent container"). They are the note's
	// proposals, unmeasured; a test that shows one is too small is a measurement for the owner, not a
	// change here.
	cpus      = "2.0"
	memory    = "2g"
	pidsLimit = "512"

	labelAttempt = "uw.attempt"
)

const (
	// ToolTmpfsBytes is the /tmp tmpfs of the two containers that run the product's tools, the sandbox
	// and the verifier: 768 MiB (the owner's a79 pair peaked at 545,038,336 bytes). Its pages count
	// against the 2 GiB memory limit. The product's evidence records it; past 85% of it on an
	// owner-run measurement the limit goes back to the owner; no agent raises it.
	ToolTmpfsBytes = 768 << 20

	// HelperTmpfsBytes is the /tmp tmpfs of every other container (preparation, population, transfer,
	// snapshot, source and target read): 512 MiB, unchanged.
	HelperTmpfsBytes = 512 << 20

	// LabelAttempt is the label every object of an attempt carries; the leftover check of
	// Destroy looks for it, so every container, volume and network the engine creates for
	// an attempt must carry it.
	LabelAttempt = labelAttempt
)

var attemptIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{3,39}$`)

// ValidAttemptID reports whether id may name the objects of an attempt.
func ValidAttemptID(id string) bool { return attemptIDPattern.MatchString(id) }

// Spec names the objects of one attempt's sandbox.
type Spec struct {
	AttemptID          string
	Image, HelperImage string // HelperImage: the helper containers' image (helper_image.go)
	SockVolume         string // mounted at /run/uw; shared with the identity container
	WorkVolume         string // mounted at /work; the attempt's worktree
	// Writes is the step's write paths, given to the tool server as argv: "*" alone passes no flag; a
	// sandbox without a valid declaration is not started.
	Writes []string
}

// NewSpec derives the object names of an attempt from its id.
func NewSpec(attemptID, image string) Spec {
	return Spec{
		AttemptID:  attemptID,
		Image:      image,
		SockVolume: "uw-" + attemptID + "-sock",
		WorkVolume: "uw-" + attemptID + "-work",
	}
}

// ContainerName is the name of the sandbox container.
func (s Spec) ContainerName() string { return "uw-" + s.AttemptID + "-sandbox" }

func (s Spec) validate(check MountChecker) error {
	if !attemptIDPattern.MatchString(s.AttemptID) {
		return fmt.Errorf("attempt id %q is not a plain lower-case name of 4 to 40 characters", s.AttemptID)
	}
	if s.Image == "" {
		return errors.New("sandbox image is empty")
	}
	for _, m := range []Mount{
		{Source: s.SockVolume, Target: SockDir, Volume: true},
		{Source: s.WorkVolume, Target: WorkDir, Volume: true},
	} {
		if err := check.Check(m); err != nil {
			return err
		}
	}
	return nil
}

func (s Spec) volumes() []string {
	return []string{"--volume=" + s.SockVolume + ":" + SockDir, "--volume=" + s.WorkVolume + ":" + WorkDir}
}

// hardening is the set of flags every container the engine creates for an attempt gets ("Flags for
// every agent container"): read-only root, tmpfs for /tmp (HOME lives inside it; `exec` is explicit
// because Docker's tmpfs default is noexec and the Go toolchain runs the binaries it builds there;
// nosuid and nodev stay), all capabilities dropped, no-new-privileges, the default seccomp profile
// (no flag, so no custom or unconfined one), limits, no network, an init process and the attempt
// label. --rm-style destruction is the engine's Destroy. The /tmp tmpfs is HelperTmpfsBytes;
// toolHardening is the same set with ToolTmpfsBytes, for the sandbox, which runs the product's
// tools.
func hardening(attemptID string) []string {
	return append(hardeningFlags(HelperTmpfsBytes, 0), "--label="+labelAttempt+"="+attemptID)
}

// toolHardening is hardening for a container that runs the product's tools.
func toolHardening(attemptID string) []string {
	return append(toolFlags(), "--label="+labelAttempt+"="+attemptID)
}

// tmpfsFlag is the /tmp tmpfs flag of the given size in bytes, a whole number of MiB.
func tmpfsFlag(bytes int) string {
	return "--tmpfs=/tmp:rw,exec,nosuid,nodev,size=" + strconv.Itoa(bytes>>20) + "m,mode=1777"
}

// hardeningFlags are the flags of hardening without the attempt label, with a /tmp tmpfs of tmpfsBytes
// and, only when dataBytes is not zero, the data tmpfs of D1 (data_tmpfs.go); the verifier container
// carries its own labels, because its attempt is settled.
func hardeningFlags(tmpfsBytes int, dataBytes int) []string {
	return append([]string{
		"--read-only",
		tmpfsFlag(tmpfsBytes),
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--pids-limit=" + pidsLimit,
		"--memory=" + memory,
		"--memory-swap=" + memory,
		"--cpus=" + cpus,
		"--network=none",
		"--init",
	}, dataTmpfsFlags(dataBytes)...)
}

func join(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// RunArgs are the `docker` arguments that start the attempt's sandbox container.
func RunArgs(s Spec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	if err := writepaths.Check(s.Writes); err != nil {
		return nil, fmt.Errorf("sandbox write paths: %w", err)
	}
	return join(
		[]string{"run", "--detach", "--name=" + s.ContainerName()},
		toolHardening(s.AttemptID),
		[]string{
			"--label=uw.role=sandbox",
			"--user=" + SandboxUser,
			// The environment the Go toolchain and git need on a read-only root: all of it
			// under /tmp. No variable here is a secret.
			"--env=HOME=/tmp",
			"--env=GOCACHE=/tmp/gocache",
			"--env=GOPATH=/tmp/gopath",
			"--env=GOTOOLCHAIN=local",
			"--env=CGO_ENABLED=0",
			"--env=GIT_AUTHOR_NAME=Underswell Agent",
			"--env=GIT_AUTHOR_EMAIL=agent@underswell.invalid",
			"--env=GIT_COMMITTER_NAME=Underswell Agent",
			"--env=GIT_COMMITTER_EMAIL=agent@underswell.invalid",
			"--workdir=" + WorkDir,
		},
		s.volumes(),
		[]string{s.Image, "serve", SockPath},
		writepaths.Argv(s.Writes),
	), nil
}

// PrepareArgs are the arguments of the one-shot container that gives the two volumes the ownership
// they need before the sandbox starts: the sandbox's UID owns them, the shared group can enter the
// socket directory (0750). It is the engine's job, outside any agent container, so it alone gets
// CAP_CHOWN and CAP_FOWNER.
func PrepareArgs(s Spec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	script := fmt.Sprintf("chown %d:%d %s %s && chmod 0750 %s", SandboxUID, SharedGID, SockDir, WorkDir, SockDir)
	return join(
		[]string{"run", "--rm"},
		hardening(s.AttemptID),
		[]string{"--label=uw.role=prepare", "--user=0:0", "--cap-add=CHOWN", "--cap-add=FOWNER"},
		s.volumes(),
		[]string{"--entrypoint=sh", s.helperImage(), "-c", script},
	), nil
}

// PopulateArgs are the arguments of the one-shot container that extracts the project
// tar from its stdin into the worktree volume, as the sandbox's own user.
func PopulateArgs(s Spec, check MountChecker) ([]string, error) {
	if err := s.validate(check); err != nil {
		return nil, err
	}
	return join(
		[]string{"run", "--rm", "--interactive"},
		hardening(s.AttemptID),
		[]string{"--label=uw.role=populate", "--user=" + SandboxUser, "--volume=" + s.WorkVolume + ":" + WorkDir},
		[]string{"--entrypoint=tar", s.helperImage(), "-x", "-C", WorkDir},
	), nil
}
