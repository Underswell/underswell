package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// The landing backup writer: before a landing, the engine exports the landed ref into a fresh
// directory, proves the bundle by fetching it into a scratch repository, and records checksums. It
// never removes or overwrites anything, also on an error.

// ErrLandingBackup is wrapped by every error Backup returns.
var ErrLandingBackup = errors.New("the landing backup failed")

// BackupRequest is one backup's binding.
type BackupRequest struct {
	DecisionID, ProjectVolume, TargetRef, Commit string
}

// LandingBackups writes one landing backup and returns its new directory.
type LandingBackups interface {
	Backup(ctx context.Context, req BackupRequest) (string, error)
}

// ExportBackups writes backups under Dir with Exporter. Now nil means time.Now.
type ExportBackups struct {
	Dir      string
	Exporter Exporter
	Now      func() time.Time
}

var _ LandingBackups = ExportBackups{}

var backupGitEnv = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "PATH=/usr/bin:/bin"}

func backupErr(step string, reason any) error {
	return fmt.Errorf("%w: %s: %v", ErrLandingBackup, step, reason)
}

func (b ExportBackups) Backup(ctx context.Context, req BackupRequest) (string, error) {
	dir, err := b.makeDir(req)
	if err != nil {
		return "", err
	}
	shallow, err := b.export(ctx, dir, req)
	if err != nil {
		return "", err
	}
	// A project that starts at its registered commit: the bundle restores only into a repository that
	// holds these lines as its shallow file, so they are kept beside it.
	var lines []byte
	names := []string{"refs-before.txt", "repository.bundle", "refs-scratch.txt"}
	if len(shallow) > 0 {
		lines = []byte(strings.Join(shallow, "\n") + "\n")
		if err := writeNew(filepath.Join(dir, "shallow"), lines); err != nil {
			return "", backupErr("shallow", err)
		}
		names = append(names, "shallow")
	}
	if err := verifyBackup(ctx, dir, req, lines); err != nil {
		return "", err
	}
	if err := writeSums(dir, names); err != nil {
		return "", err
	}
	return dir, nil
}

func (b ExportBackups) makeDir(req BackupRequest) (string, error) {
	if !filepath.IsAbs(b.Dir) {
		return "", backupErr("directory", fmt.Sprintf("%q is not absolute", b.Dir))
	}
	st, err := os.Lstat(b.Dir)
	if err != nil {
		return "", backupErr("directory", err)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return "", backupErr("directory", fmt.Sprintf("%q is not a directory", b.Dir))
	}
	if st.Mode().Perm() != 0o700 || st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return "", backupErr("directory", fmt.Sprintf("%q has mode %v, not 0700", b.Dir, st.Mode()))
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(sys.Uid) != os.Getuid() {
		return "", backupErr("directory", fmt.Sprintf("%q is not owned by the engine's user", b.Dir))
	}
	now := time.Now
	if b.Now != nil {
		now = b.Now
	}
	dir := filepath.Join(b.Dir, now().UTC().Format("20060102T150405Z")+"-"+req.DecisionID+"-engine")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", backupErr("directory", err)
	}
	return dir, nil
}

func (b ExportBackups) export(ctx context.Context, dir string, req BackupRequest) (shallow []string, err error) {
	if b.Exporter == nil {
		return nil, backupErr("export", "no exporter")
	}
	f, err := os.OpenFile(filepath.Join(dir, "repository.bundle"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, backupErr("export", err)
	}
	closed := false
	defer func() {
		if !closed {
			f.Close()
		}
	}()
	shallow, exportErr := b.Exporter.Export(ctx, ExportRequest{ProjectVolume: req.ProjectVolume, TargetRef: req.TargetRef, Commit: req.Commit},
		func(ref, commit string) io.Writer { return f })
	closed = true
	closeErr := f.Close()
	if exportErr != nil {
		return nil, backupErr("export", exportErr)
	}
	if closeErr != nil {
		return nil, backupErr("export", closeErr)
	}
	st, err := os.Stat(filepath.Join(dir, "repository.bundle"))
	if err != nil {
		return nil, backupErr("export", err)
	}
	if st.Size() == 0 {
		return nil, backupErr("export", "the bundle is empty")
	}
	return shallow, nil
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func runBackupGit(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/git", args...)
	cmd.Env = append([]string(nil), backupGitEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %v: %q", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func verifyBackup(ctx context.Context, dir string, req BackupRequest, shallow []byte) error {
	before := []byte(req.TargetRef + " " + req.Commit + "\n")
	if err := writeNew(filepath.Join(dir, "refs-before.txt"), before); err != nil {
		return backupErr("verify", err)
	}
	scratch := filepath.Join(dir, "scratch.git")
	if _, err := runBackupGit(ctx, "init", "--quiet", "--bare", "--template=", scratch); err != nil {
		return backupErr("verify", err)
	}
	if shallow != nil {
		if err := writeNew(filepath.Join(scratch, "shallow"), shallow); err != nil {
			return backupErr("verify", err)
		}
	}
	if _, err := runBackupGit(ctx, "-c", "core.hooksPath=/dev/null", "--git-dir="+scratch, "fetch", "--quiet",
		"--no-tags", "--no-write-fetch-head", filepath.Join(dir, "repository.bundle"), "refs/*:refs/*"); err != nil {
		return backupErr("verify", err)
	}
	out, err := runBackupGit(ctx, "--git-dir="+scratch, "for-each-ref", "--format=%(refname) %(objectname)")
	if err != nil {
		return backupErr("verify", err)
	}
	if err := writeNew(filepath.Join(dir, "refs-scratch.txt"), out); err != nil {
		return backupErr("verify", err)
	}
	if !bytes.Equal(out, before) {
		return backupErr("verify", fmt.Sprintf("the bundle holds %q, not %q", out, before))
	}
	return nil
}

func writeSums(dir string, names []string) error {
	var sums strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return backupErr("sums", err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
	}
	if err := writeNew(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String())); err != nil {
		return backupErr("sums", err)
	}
	return nil
}
