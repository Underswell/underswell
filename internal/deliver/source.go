package deliver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"underswell/internal/sourcedriver"
)

// sourceTip reads the landed commit of ref in the volume. The repository's raw metadata must be
// the canonical one first (sourcedriver.ValidateSource, as every reader of the volume), and
// the ref must be a direct ref.
func (d driver) sourceTip(ref string) (string, error) {
	if err := sourcedriver.ValidateSource(d.ps.Source); err != nil {
		return "", fmt.Errorf("the project volume: %w (a landing may be writing it: run the command again)", err)
	}
	a, err := d.source.run("", "symbolic-ref", "-q", ref)
	if err != nil || a.exit != 1 {
		return "", errors.New("the project volume: " + ref + " is not a direct ref")
	}
	tip, err := commitAt(d.source, "the project volume", ref)
	if err == nil && tip == "" {
		err = errors.New("the project volume has no " + ref)
	}
	return tip, err
}

// ErrMissing is a folder with no .git: it is gone, or is no Git work tree any more.
var ErrMissing = errors.New("the folder holds no .git now: it is gone or is not a Git work tree")

// lstat is the look at the folder's .git; replaceable.
var lstat = os.Lstat

var errOwner = errors.New("the folder: its repository is not owned by the account that runs the rootless daemon")

// A Mac's share may show the last looker as owner: look again, under 2 s in all.
var ownerWaits = []time.Duration{10 * time.Millisecond, 40 * time.Millisecond, 100 * time.Millisecond,
	250 * time.Millisecond, 500 * time.Millisecond, 900 * time.Millisecond}

// checkFolder refuses a folder whose .git is not a real directory owned by the expected uid: a
// linked work tree or a submodule keeps its repository outside the mount, and a repository of
// another account is not written.
func (d driver) checkFolder() error {
	for _, wait := range ownerWaits {
		if err := d.lookAtFolder(); !errors.Is(err, errOwner) {
			return err
		}
		time.Sleep(wait)
	}
	return d.lookAtFolder()
}

func (d driver) lookAtFolder() error {
	dotGit := filepath.Join(d.ps.Folder, ".git")
	info, err := lstat(dotGit)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ErrMissing
	case err != nil:
		return fmt.Errorf("the folder: %w", err)
	case info.Mode()&fs.ModeSymlink != 0 || !info.IsDir():
		return errors.New("the folder: .git is not a directory (a linked work tree or a submodule is not delivered to)")
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != d.ps.Owner {
		return errOwner
	}
	return nil
}
