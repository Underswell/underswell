package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

// The bounds of a starting tree's read.
const (
	StartTreeCap     = 512 << 20 // bytes of tar stream (64 MiB before)
	StartTreeTimeout = 60 * time.Second
)

// StartTreeArgv is the fixed read of the starting tree, run in the tools sandbox through the same
// exec as the base commit's check: a tar stream of the worktree in which tar itself leaves the root
// .git out, so the repository's objects are never shipped.
func StartTreeArgv() []string {
	return []string{"tar", "-c", "-f", "-", "-C", WorkDir, "--anchored", "--exclude=./.git", "."}
}

// TreeFile is one file of a tree: its git mode, "sha256:" and the sha256 of its bytes (a
// symlink's: of its target string), and a symlink's target.
type TreeFile struct {
	Path, Mode, ContentDigest, SymlinkTarget string
}

// Tree is the manifest of a worktree at a commit, its files sorted by path, and the content
// digest of the same files as a snapshot's (revision 1).
type Tree struct {
	Commit string
	Files  []TreeFile
	Digest string
	// The read's measure: the tar stream's bytes and the read's wall time.
	StreamBytes int64
	Elapsed     time.Duration
}

// readStartTree reads the starting tree once, after verifyWorktree proved the worktree is exactly
// the base commit, and records it with that commit. An overrun, a timeout, a tar error, a root .git
// or an entry WorktreeDigest's reader cannot represent fails the start.
func (e *Engine) readStartTree(ctx context.Context, sb *Sandbox) error {
	tctx, cancel := context.WithTimeout(ctx, e.StartTreeTimeout)
	defer cancel()
	start := time.Now()
	res, err := e.Docker.RunCapped(tctx, nil, StartTreeCap, append([]string{"exec", sb.Container}, StartTreeArgv()...)...)
	elapsed := time.Since(start)
	switch {
	case ctx.Err() == nil && errors.Is(tctx.Err(), context.DeadlineExceeded):
		return stepErrorf("start tree", fmt.Errorf("the read timed out after %v", e.StartTreeTimeout))
	case err != nil:
		return stepErrorf("start tree", err)
	case res.ExitCode != 0:
		return stepErrorf("start tree", fmt.Errorf("tar: exit %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr))))
	case res.StdoutTotal > StartTreeCap:
		return stepErrorf("start tree", fmt.Errorf("the tree's stream is %d bytes, over the cap of %d", res.StdoutTotal, StartTreeCap))
	}
	files, digest, err := treeOfStream(res.Stdout)
	if err != nil {
		return stepErrorf("start tree", err)
	}
	if err := e.nameSubmodules(tctx, sb, files); err != nil {
		return stepErrorf("start tree", err)
	}
	sb.StartTree = &Tree{Commit: sb.BaseCommit, Files: files, Digest: digest, StreamBytes: res.StdoutTotal, Elapsed: elapsed}
	return nil
}

// nameSubmodules gives each empty folder of files the sum of its submodule's commit id at the base commit, as the
// snapshot's manifest names it. A tree without an empty folder asks nothing more.
func (e *Engine) nameSubmodules(ctx context.Context, sb *Sandbox, files []TreeFile) error {
	isGitlink := func(f TreeFile) bool { return f.Mode == modeGitlink }
	if !slices.ContainsFunc(files, isGitlink) {
		return nil
	}
	tree, err := e.Exec(ctx, sb, snapshotTreeArgv(sb.BaseCommit)...)
	if err != nil {
		return err
	}
	_, commits, err := treeFiles(tree.Stdout)
	if err != nil {
		return err
	}
	for i, f := range files {
		if !isGitlink(f) {
			continue
		}
		id, ok := commits[f.Path]
		if !ok {
			return refused("%s/ is a directory that holds no file", f.Path)
		}
		sum := sha256.Sum256([]byte(id))
		files[i].ContentDigest = "sha256:" + hex.EncodeToString(sum[:])
		delete(commits, f.Path)
	}
	for path := range commits {
		return refused("the submodule %s has no empty folder", path)
	}
	return nil
}

// treeOfStream is the manifest of a worktree's tar stream by WorktreeDigest's reader and rules,
// with its content digest. A root .git refuses it: the argv promised to leave it out.
func treeOfStream(stream []byte) ([]TreeFile, string, error) {
	got, dirs, err := readVolume(bytes.NewReader(stream), nil)
	if err != nil {
		return nil, "", err
	}
	for _, name := range append(slices.Collect(maps.Keys(got)), dirs...) {
		if name == ".git" || strings.HasPrefix(name, ".git/") {
			return nil, "", refused("the stream holds the root .git (%s)", name)
		}
	}
	modes := modesOf(got)
	for _, d := range dirs {
		if !holdsAFile(d, modes) {
			return nil, "", refused("%s/ is a directory that holds no file", d)
		}
	}
	return filesOf(got), digestOf(got), nil
}

// filesOf is the files of a read tree, sorted by path.
func filesOf(got map[string]snapshotFile) []TreeFile {
	out := make([]TreeFile, 0, len(got))
	for path, f := range got {
		out = append(out, TreeFile{Path: path, Mode: f.mode, ContentDigest: "sha256:" + f.sum, SymlinkTarget: f.target})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
