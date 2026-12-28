// Package devtools is what the agent can do in the sandbox: list a directory, read a file, write a
// file and commit the worktree with a message on top of the base commit. All of it stays inside the
// worktree. There is no tool that runs a command: commands are the product's tools, which the
// engine runs itself.
//
// Every path goes through one resolver that follows symbolic links by hand, step by
// step, and refuses the five edges below with a typed *Refusal that names the edge. The
// file operations themselves then run through os.Root, which refuses an escape again
// in the kernel's own terms: two barriers, the second one only for a race.
//
//	path-traversal           a path with ".." in it
//	outside-worktree         an absolute path that is not inside the worktree
//	symlink-escape           a symbolic link, now or created earlier in the attempt, that
//	                         leads out of the worktree (read, write or list)
//	git-dir-write            a write into a ".git" directory, the worktree's or a nested one,
//	                         also through a symbolic link
//	commit-outside-worktree  a commit that would take a git directory, a work tree or a
//	                         path other than the worktree's own
//	write-path               a write whose resolved path is outside the step's write paths
//	                         (only when the engine gave the tool server a list)
package devtools

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"underswell/internal/writepaths"
)

// Edge names the rule a refused call broke.
type Edge string

const (
	EdgeTraversal       Edge = "path-traversal"
	EdgeOutsideWorktree Edge = "outside-worktree"
	EdgeSymlinkEscape   Edge = "symlink-escape"
	EdgeGitDirWrite     Edge = "git-dir-write"
	EdgeCommitOutside   Edge = "commit-outside-worktree"
	EdgeBadArguments    Edge = "bad-arguments"
	EdgeTooLarge        Edge = "too-large"
	EdgeWritePath       Edge = "write-path" // Outside the step's write paths
)

// Refusal is the typed error of a call the tools will not make.
type Refusal struct {
	Edge   Edge
	Detail string
}

func (r *Refusal) Error() string { return fmt.Sprintf("refused (%s): %s", r.Edge, r.Detail) }

func refuse(edge Edge, format string, a ...any) *Refusal {
	return &Refusal{Edge: edge, Detail: fmt.Sprintf(format, a...)}
}

// ErrUnknownTool is returned for a name that is not one of the five tools.
var ErrUnknownTool = errors.New("unknown tool")

const (
	// MaxFile is the largest file the tools read or write: what fits in the bridge's request
	// cap (64 KiB) once JSON-encoded.
	MaxFile = 48 * 1024

	maxMessage   = 4096
	maxHops      = 40
	gitDirName   = ".git"
	maxListItems = 2000
)

// Tools are the agent's worktree tools over one worktree.
type Tools struct {
	root   string
	rt     *os.Root
	env    []string
	base   string
	writes []string // the step's write paths; nil is the whole worktree
}

// New opens the worktree at root (an absolute path; "/work" in the sandbox) and records its
// HEAD as the base commit. env holds the variables git is given besides the ones this
// package sets itself: in practice the author and committer identity. Nothing else of the
// process's environment reaches git, so GIT_DIR and its relatives cannot redirect a commit.
func New(root string, env []string) (*Tools, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("worktree %q is not an absolute path", root)
	}
	root = filepath.Clean(root)
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open worktree: %w", err)
	}
	t := &Tools{root: root, rt: rt, env: slices.Clone(env)}
	base, err := t.git("rev-parse", "HEAD")
	if err != nil {
		_ = rt.Close()
		return nil, fmt.Errorf("the worktree has no base commit: %w", err)
	}
	t.base = strings.TrimSpace(base)
	return t, nil
}

// Confine limits Write to the step's write paths, as the engine gave them to the tool server: nil
// or "*" is the whole worktree; anything writepaths.Check refuses is refused.
func (t *Tools) Confine(entries []string) error {
	if entries == nil {
		t.writes = nil
		return nil
	}
	if err := writepaths.Check(entries); err != nil {
		return err
	}
	t.writes = slices.Clone(entries)
	return nil
}

// Base is the commit the worktree was at when the tools were opened.
func (t *Tools) Base() string { return t.base }

// ---- paths ----

func (t *Tools) rootParts() []string { return splitPath(t.root) }

func splitPath(p string) []string {
	var parts []string
	for _, c := range strings.Split(p, "/") {
		if c != "" && c != "." {
			parts = append(parts, c)
		}
	}
	return parts
}

// parse turns what the agent wrote into path components below the worktree, refusing
// ".." anywhere and an absolute path that is not inside the worktree.
func (t *Tools) parse(p string) ([]string, error) {
	if strings.ContainsRune(p, 0) {
		return nil, refuse(EdgeBadArguments, "the path contains a NUL byte")
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return nil, refuse(EdgeTraversal, "the path %q contains \"..\"", p)
	}
	parts := splitPath(p)
	if !filepath.IsAbs(p) {
		return parts, nil
	}
	rootParts := t.rootParts()
	if len(parts) < len(rootParts) || !slices.Equal(parts[:len(rootParts)], rootParts) {
		return nil, refuse(EdgeOutsideWorktree, "the absolute path %q is not inside %s", p, t.root)
	}
	return parts[len(rootParts):], nil
}

// resolve follows every symbolic link of parts by hand, from the worktree root, and
// returns the components with no link left in them. A step that would leave the worktree
// is a symlink-escape, whether the link points out absolutely, climbs out with "..", or
// is dangling at an outside target that a write would create.
func (t *Tools) resolve(parts []string) ([]string, error) {
	var cur []string
	pending := slices.Clone(parts)
	hops := 0
	for len(pending) > 0 {
		c := pending[0]
		pending = pending[1:]
		switch c {
		case "", ".":
			continue
		case "..": // only ever from a symlink target: the agent's own path has none
			if len(cur) == 0 {
				return nil, refuse(EdgeSymlinkEscape, "a symbolic link climbs out of %s", t.root)
			}
			cur = cur[:len(cur)-1]
			continue
		}
		next := append(slices.Clone(cur), c)
		info, err := t.rt.Lstat(strings.Join(next, "/"))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			cur = append(next, pending...) // nothing below a missing entry can be a link
			return cur, nil
		case err != nil:
			return nil, t.classify(err)
		case info.Mode()&fs.ModeSymlink == 0:
			cur = next
			continue
		}
		if hops++; hops > maxHops {
			return nil, refuse(EdgeSymlinkEscape, "too many symbolic links (a loop)")
		}
		target, err := t.rt.Readlink(strings.Join(next, "/"))
		if err != nil {
			return nil, t.classify(err)
		}
		targetParts := splitPath(target)
		if filepath.IsAbs(target) {
			rootParts := t.rootParts()
			if len(targetParts) < len(rootParts) || !slices.Equal(targetParts[:len(rootParts)], rootParts) {
				return nil, refuse(EdgeSymlinkEscape, "the symbolic link %s points to %s, outside %s", strings.Join(next, "/"), target, t.root)
			}
			cur, targetParts = nil, targetParts[len(rootParts):]
		}
		pending = append(targetParts, pending...)
	}
	return cur, nil
}

// classify turns the error of an os.Root call into a refusal when it is the kernel-level
// escape check (a race the resolver above could not see), and leaves any other error.
func (t *Tools) classify(err error) error {
	if strings.Contains(err.Error(), "escapes") {
		return refuse(EdgeSymlinkEscape, "%v", err)
	}
	return err
}

func (t *Tools) locate(p string) (string, error) {
	parts, err := t.parse(p)
	if err != nil {
		return "", err
	}
	resolved, err := t.resolve(parts)
	if err != nil {
		return "", err
	}
	if len(resolved) == 0 {
		return ".", nil
	}
	return strings.Join(resolved, "/"), nil
}

func inGitDir(rel string) bool { return slices.Contains(strings.Split(rel, "/"), gitDirName) }

// ---- the tools ----

// Entry is one line of a directory listing; a directory's name ends in "/", a symbolic
// link's in "@".
type Entry struct{ Name string }

// List returns the entries of a directory of the worktree, sorted by name. An empty path
// is the worktree itself.
func (t *Tools) List(path string) ([]Entry, error) {
	rel, err := t.locate(path)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(t.rt.FS(), rel)
	if err != nil {
		return nil, t.classify(err)
	}
	var out []Entry
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.Type()&fs.ModeSymlink != 0:
			name += "@"
		case e.IsDir():
			name += "/"
		}
		out = append(out, Entry{Name: name})
		if len(out) >= maxListItems {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Read returns a regular text file of the worktree.
func (t *Tools) Read(path string) (string, error) {
	if path == "" {
		return "", refuse(EdgeBadArguments, "no path given")
	}
	rel, err := t.locate(path)
	if err != nil {
		return "", err
	}
	info, err := t.rt.Lstat(rel)
	if err != nil {
		return "", t.classify(err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > MaxFile {
		all, err := t.lines(path)
		if err != nil {
			return "", err
		}
		return "", refuse(EdgeTooLarge, "%s is %d bytes and %d lines, the cap of a whole read is %d; read it by lines with offset and limit", path, info.Size(), len(all), MaxFile)
	}
	data, err := t.rt.ReadFile(rel)
	if err != nil {
		return "", t.classify(err)
	}
	return string(data), nil
}

// Write replaces a file of the worktree with content, creating the directories above it.
// It never writes inside a ".git" directory.
func (t *Tools) Write(path, content string) error {
	if path == "" {
		return refuse(EdgeBadArguments, "no path given")
	}
	if len(content) > MaxFile {
		return refuse(EdgeTooLarge, "the content is %d bytes, the cap is %d", len(content), MaxFile)
	}
	rel, err := t.locate(path)
	if err != nil {
		return err
	}
	if rel == "." {
		return fmt.Errorf("%s is the worktree, not a file", path)
	}
	if inGitDir(rel) {
		return refuse(EdgeGitDirWrite, "%s is inside a .git directory", path)
	}
	if !writepaths.Allows(t.writes, rel) {
		return refuse(EdgeWritePath, "%s resolves to %s, outside this step's write paths %q", path, rel, t.writes)
	}
	if dir := filepath.Dir(rel); dir != "." {
		if err := t.rt.MkdirAll(dir, 0o755); err != nil {
			return t.classify(err)
		}
	}
	if err := t.rt.WriteFile(rel, []byte(content), 0o644); err != nil {
		return t.classify(err)
	}
	return nil
}

// Commit commits every change of the worktree with message, on top of the current HEAD,
// which must descend from the base commit, and returns the new commit's digest. It takes
// no path, git directory or work tree: git always runs on this worktree's own .git with an
// environment of this package's making and with the repository's hooks switched off.
func (t *Tools) Commit(message string) (string, error) {
	if strings.TrimSpace(message) == "" || strings.ContainsRune(message, 0) || len(message) > maxMessage {
		return "", refuse(EdgeBadArguments, "the commit message must be 1 to %d bytes of text", maxMessage)
	}
	info, err := os.Lstat(filepath.Join(t.root, gitDirName))
	if err != nil {
		return "", refuse(EdgeCommitOutside, "the worktree has no .git directory of its own: %v", err)
	}
	if !info.IsDir() {
		return "", refuse(EdgeCommitOutside, "the worktree's .git is not a directory inside it")
	}
	if _, err := t.git("merge-base", "--is-ancestor", t.base, "HEAD"); err != nil {
		return "", fmt.Errorf("HEAD does not descend from the base commit %s: %w", t.base, err)
	}
	if _, err := t.git("add", "--all"); err != nil {
		return "", err
	}
	if _, err := t.git("diff", "--cached", "--quiet"); err == nil {
		return "", errors.New("nothing to commit: the worktree has no change since the last commit")
	}
	if _, err := t.git("commit", "--quiet", "--no-verify", "--no-gpg-sign", "--message="+message); err != nil {
		return "", err
	}
	sha, err := t.git("rev-parse", "HEAD")
	return strings.TrimSpace(sha), err
}

// git runs one git command on this worktree and only on it.
func (t *Tools) git(args ...string) (string, error) {
	full := append([]string{
		"--git-dir=" + filepath.Join(t.root, gitDirName), "--work-tree=" + t.root,
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "commit.gpgsign=false",
	}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = t.root
	cmd.Env = append([]string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.TempDir(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_TERMINAL_PROMPT=0",
	}, t.env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// ---- the MCP-facing entry point ----

// allowed lists the argument names of each tool. Any other name is refused: for commit
// it is the edge, because every argument that could point a commit elsewhere (a git
// directory, a work tree, a path) is one of the names it does not take.
var allowed = map[string][]string{
	"list_dir":     {"path"},
	"read_file":    {"path", "offset", "limit"},
	"write_file":   {"path", "content"},
	"replace_text": {"path", "old", "new"},
	"commit":       {"message"},
}

// Call runs the tool name with its JSON arguments and returns the text of the result.
func (t *Tools) Call(name string, args json.RawMessage) (string, error) {
	names, ok := allowed[name]
	if !ok {
		return "", fmt.Errorf("%w %q", ErrUnknownTool, name)
	}
	var given map[string]json.RawMessage
	if len(bytes.TrimSpace(args)) == 0 || json.Unmarshal(args, &given) != nil || given == nil {
		return "", refuse(EdgeBadArguments, "the arguments of %s are not a JSON object", name)
	}
	for key := range given {
		if !slices.Contains(names, key) {
			if name == "commit" {
				return "", refuse(EdgeCommitOutside, "commit takes only a message, not %q", key)
			}
			return "", refuse(EdgeBadArguments, "%s takes %v, not %q", name, names, key)
		}
	}
	str := func(key string) (string, error) {
		raw, present := given[key]
		if !present {
			return "", nil
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", refuse(EdgeBadArguments, "%s of %s must be a string", key, name)
		}
		return s, nil
	}
	path, err := str("path")
	if err != nil {
		return "", err
	}
	switch name {
	case "list_dir":
		entries, err := t.List(path)
		if err != nil {
			return "", err
		}
		var lines []string
		for _, e := range entries {
			lines = append(lines, e.Name)
		}
		return strings.Join(lines, "\n"), nil
	case "read_file":
		offset, limit, err := lineRange(given)
		if err != nil {
			return "", err
		}
		if offset == 0 && limit == 0 {
			return t.Read(path)
		}
		return t.ReadLines(path, max(offset, 1), limit)
	case "write_file":
		content, err := str("content")
		if err != nil {
			return "", err
		}
		if err := t.Write(path, content); err != nil {
			return "", err
		}
		return fmt.Sprintf("wrote %d bytes to %s", len(content), path), nil
	case "replace_text":
		old, err := str("old")
		if err != nil {
			return "", err
		}
		new, err := str("new")
		if err != nil {
			return "", err
		}
		if err := t.Replace(path, old, new); err != nil {
			return "", err
		}
		return fmt.Sprintf("replaced one occurrence in %s", path), nil
	}
	message, err := str("message")
	if err != nil {
		return "", err
	}
	return t.Commit(message)
}

// lineRange reads read_file's optional offset (from 1) and limit (from 0); an absent one is 0.
func lineRange(given map[string]json.RawMessage) (offset, limit int, err error) {
	for key, dst := range map[string]*int{"offset": &offset, "limit": &limit} {
		raw, present := given[key]
		if !present {
			continue
		}
		if json.Unmarshal(raw, dst) != nil || *dst < 0 || key == "offset" && *dst == 0 {
			return 0, 0, refuse(EdgeBadArguments, "%s of read_file must be a whole number, offset from 1", key)
		}
	}
	return offset, limit, nil
}
