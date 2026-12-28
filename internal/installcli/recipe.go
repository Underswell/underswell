package installcli

import (
	_ "embed"
)

// The fixed argv pieces: the hardening, the fixed Git environment and the fixed Git prefix. The
// package's recipe table compares each with the recipe's own text.
var (
	harden = []string{"--read-only", "--tmpfs=/tmp:rw,exec,nosuid,nodev,size=512m,mode=1777", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--pids-limit=512", "--memory=2g", "--memory-swap=2g", "--cpus=2.0",
		"--network=none", "--init"}
	gitEnv = []string{"--env=HOME=/tmp", "--env=LANG=C", "--env=LC_ALL=C", "--env=GIT_CONFIG_GLOBAL=/dev/null",
		"--env=GIT_CONFIG_SYSTEM=/dev/null", "--env=GIT_CONFIG_NOSYSTEM=1", "--env=GIT_NO_REPLACE_OBJECTS=1",
		"--env=GIT_TERMINAL_PROMPT=0"}
	gitPrefix = []string{"--no-pager", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "gc.auto=0",
		"-c", "maintenance.auto=false", "-c", "credential.helper=", "-c", "protocol.allow=never",
		"-c", "core.logAllRefUpdates=false"}
)

const (
	repoPath    = "/destination/repository.git"
	volumeUser  = "--user=10002:10100"
	prepareRole = "project-prepare"
	seedRole    = "project-provision"
)

// recipe is one run of the recipe: the project and the image its helper containers run in (the table's uw-core image).
type recipe struct {
	project Registration
	image   string
}

// run is docker run with the hardening, the two labels and then rest.
func (p recipe) run(stdin bool, role string, rest ...string) Cmd {
	args := []string{"run", "--rm"}
	if stdin {
		args = append(args, "-i")
	}
	args = append(args, harden...)
	args = append(args, "--label=uw.project="+p.project.Name, "--label=uw.role="+role)
	return docker(append(args, rest...)...)
}

// mount is the project volume's mount, the only one of every container: read-only or not.
func (p recipe) mount(readOnly bool) string {
	if readOnly {
		return "--volume=" + p.project.Volume() + ":/destination:ro,nocopy"
	}
	return "--volume=" + p.project.Volume() + ":/destination:nocopy"
}

// gitRun is a Git command of the image on the volume's repository, with the fixed environment
// and prefix, writing to the volume.
func (p recipe) gitRun(stdin bool, rest ...string) Cmd {
	args := append([]string{volumeUser}, gitEnv...)
	args = append(args, p.mount(false), "--entrypoint=git", p.image)
	args = append(args, gitPrefix...)
	args = append(args, "--git-dir="+repoPath)
	return p.run(stdin, seedRole, append(args, rest...)...)
}
