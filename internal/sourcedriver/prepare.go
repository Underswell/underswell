package sourcedriver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Paths are where the driver works. In the container they are ContainerPaths; elsewhere they
// are scratch directories, and the git executable may be another one.
type Paths struct {
	Source string // the project's bare repository, read only
	Work   string // the attempt's fresh, empty work tree
	Tmp    string // the private scratch directory (the container's /tmp tmpfs)
	Git    string // the git executable
}

// ContainerPaths are the paths of the exact invocation.
var ContainerPaths = Paths{Source: "/source/repository.git", Work: "/work", Tmp: "/tmp", Git: "git"}

// ChildBytes is what one Git child wrote on each stream (the diagnostics).
type ChildBytes struct {
	Step   string `json:"step"`
	Stdout int64  `json:"stdout_bytes"`
	Stderr int64  `json:"stderr_bytes"`
}

// Report is what the driver prints on success, for G1: no file content, only sizes.
type Report struct {
	PackBytes      int64        `json:"pack_bytes"`
	InventoryBytes int64        `json:"inventory_bytes"`
	WorkBytes      int64        `json:"work_bytes"`
	Diagnostics    []ChildBytes `json:"diagnostics"`
}

// workConfig is the canonical local configuration of the work repository: format 0,
// filemode true, bare false. The driver writes it before any later Git command reads it.
const workConfig = "[core]\n\trepositoryformatversion = 0\n\tfilemode = true\n\tbare = false\n"

// gitPrefix is the fixed prefix, through core.logAllRefUpdates=false.
var gitPrefix = []string{"--no-pager", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "gc.auto=0",
	"-c", "maintenance.auto=false", "-c", "credential.helper=", "-c", "protocol.allow=never", "-c", "core.logAllRefUpdates=false"}

// FixedEnv is the whole environment of every Git child: the image's PATH and the allowlist of
// addendum (c), nothing inherited.
func FixedEnv(path string) []string {
	return []string{"PATH=" + path, "HOME=/tmp", "LANG=C", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0"}
}

type driver struct {
	ctx context.Context
	ps  Paths
	env []string
	rep Report
}

// copyShallow gives the repository at to the shallow file of the one at from, when it has one, so
// that the strict import there accepts the commits that stand without their parents.
func copyShallow(from, to string) error {
	b, err := os.ReadFile(filepath.Join(from, "shallow"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("read shallow: %w", err)
	}
	return os.WriteFile(filepath.Join(to, "shallow"), b, 0o600)
}

// Prepare materializes a.Base in ps.Work as addendum (c)'s table says, in its order. The
// project is only read; on an error, what the driver wrote in the work tree is left for the
// attempt's cleanup, which removes the whole volume.
func Prepare(ctx context.Context, ps Paths, a Args, env []string) (Report, error) {
	if err := ValidateSource(ps.Source); err != nil {
		return Report{}, fmt.Errorf("validate source metadata: %w", err)
	}
	d := &driver{ctx: ctx, ps: ps, env: env}
	src := d.git("--git-dir=" + ps.Source)
	gitDir := filepath.Join(ps.Work, ".git")
	work := d.git("--git-dir="+gitDir, "--work-tree="+ps.Work)
	template := filepath.Join(ps.Tmp, "empty-template")
	steps := []func() error{
		func() error { return d.run("validate pinned object", nil, src("cat-file", "-e", a.Base+"^{commit}")) },
		func() error { return d.inventory(src("ls-tree", "-r", "-z", "--full-tree", a.Base)) },
		func() error { return os.Mkdir(template, 0o700) },
		func() error {
			return d.run("initialize work metadata", nil, work("init", "--template="+template, "--initial-branch=underswell", ps.Work))
		},
		func() error { return os.WriteFile(filepath.Join(gitDir, "config"), []byte(workConfig), 0o600) },
		func() error { return copyShallow(ps.Source, gitDir) },
		func() error {
			return d.pipe(src("pack-objects", "--stdout", "--revs", "--threads=1"), a.Base+"\n", work("index-pack", "--stdin", "--strict", "--threads=1"))
		},
		func() error {
			return d.run("establish detached HEAD", nil, work("update-ref", "--no-deref", "HEAD", a.Base))
		},
		func() error {
			return d.run("populate index and files", nil, work("read-tree", "--reset", "-u", a.Base))
		},
		func() error { return d.verify(work, a.Base) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return Report{}, err
		}
	}
	size, err := treeBytes(ps.Work)
	if err != nil {
		return Report{}, err
	}
	d.rep.WorkBytes = size
	return d.rep, nil
}
