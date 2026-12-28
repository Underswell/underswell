// Package openlay keeps the two folders of an open task together: /work, the clean clone of one commit, and
// /project, the folder as the project's image has it, with what is installed there and what is local. Lay puts the
// commit over the project; Carry takes the agent's changes back into a commit.
package openlay

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"underswell/internal/openimage"
	"underswell/internal/sandbox"
)

// Dirs are the work tree, the project's folder and the folder of the image that says how it runs (/uw).
type Dirs struct{ Work, Project, State string }

func git(dir string, args ...string) ([]byte, error) {
	var out, errOut bytes.Buffer
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

func split(out []byte) []string {
	return slices.DeleteFunc(strings.Split(string(out), "\x00"), func(s string) bool { return s == "" })
}

// files are the regular files and the links under root, without any .git folder. No link is followed.
func files(root string) (map[string]bool, error) {
	all := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.Name() == ".git" && e.IsDir():
			return filepath.SkipDir
		case (e.Type().IsRegular() || e.Type() == fs.ModeSymlink) && e.Name() != ".git":
			rel, err := filepath.Rel(root, path)
			all[rel] = true
			return err
		}
		return nil
	})
	return all, err
}

// reaches is whether every folder on the way from root to name is a folder, not a link and not a file.
func reaches(root, name string) bool {
	for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
		if info, err := os.Lstat(filepath.Join(root, dir)); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// read is the content and the mode of a regular file (0644 or 0755) or of a link (fs.ModeSymlink, the
// content being its target); ok is false for anything else, also for what lies behind a link.
func read(root, name string) (data []byte, mode fs.FileMode, ok bool) {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	switch {
	case err != nil || !reaches(root, name):
		return nil, 0, false
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		return []byte(target), fs.ModeSymlink, err == nil
	case !info.Mode().IsRegular():
		return nil, 0, false
	}
	mode = 0o644
	if info.Mode()&0o111 != 0 {
		mode = 0o755
	}
	data, err = os.ReadFile(path)
	return data, mode, err == nil
}

// write puts a file or a link, as read told it, under root; what it makes is the root folder's owner's.
// Nothing is written through a link: a link or a file on the way is replaced by a folder, and os.Root
// keeps every step inside root.
func write(root, name string, data []byte, mode fs.FileMode) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	var made []string
	parts := strings.Split(name, "/")
	for i := 1; i < len(parts); i++ {
		dir := filepath.Join(parts[:i]...)
		info, err := r.Lstat(dir)
		switch {
		case err == nil && info.IsDir():
			continue
		case err == nil:
			err = r.Remove(dir)
		case errors.Is(err, fs.ErrNotExist):
			err = nil
		}
		if err := errors.Join(err, r.Mkdir(dir, 0o755)); err != nil {
			return err
		}
		made = append(made, dir)
	}
	info, err := r.Lstat(name)
	if err != nil || mode == fs.ModeSymlink || !info.Mode().IsRegular() {
		if err := r.RemoveAll(name); err != nil {
			return err
		}
		made = append(made, name)
	}
	if mode == fs.ModeSymlink {
		err = r.Symlink(string(data), name)
	} else {
		err = errors.Join(r.WriteFile(name, data, mode), r.Chmod(name, mode))
	}
	if err != nil {
		return err
	}
	info, err = os.Stat(root)
	if owner, ok := info.Sys().(*syscall.Stat_t); err == nil && ok && os.Getuid() == 0 {
		for _, at := range made {
			r.Lchown(at, int(owner.Uid), int(owner.Gid))
		}
	}
	return err
}

// outside is whether the target of the link name leaves the project.
func outside(name, target string) bool {
	to := filepath.Join(filepath.Dir(name), target)
	return filepath.IsAbs(target) || to == ".." || strings.HasPrefix(to, "../")
}

// The lists of the paths that were added to the project and that differ from what the image had.
func (d Dirs) list(name string) map[string]bool {
	data, _ := os.ReadFile(filepath.Join(d.State, name))
	all := map[string]bool{}
	for _, p := range split(data) {
		all[p] = true
	}
	return all
}

func (d Dirs) keep(name string, all map[string]bool) error {
	return os.WriteFile(filepath.Join(d.State, name), []byte(strings.Join(slices.Sorted(maps.Keys(all)), "\x00")), 0o644)
}

// Changed are the files in which the commits laid so far differ from the image's folder.
func (d Dirs) Changed() []string { return slices.Sorted(maps.Keys(d.list("changed"))) }

// local takes, once, what the discovery changed in tracked files (the field changed of project.json) into
// local.patch, and answers the files of that patch. Without a Git in the project it cannot be told.
func (d Dirs) local() (patch string, names []string, notes []string, err error) {
	patch = filepath.Join(d.State, "local.patch")
	if _, err := os.Stat(patch); err != nil {
		data, _ := os.ReadFile(filepath.Join(d.State, "project.json"))
		c, _ := openimage.ParseCommands(data)
		if len(c.Changed) == 0 {
			return patch, nil, nil, nil
		}
		if _, err := os.Stat(filepath.Join(d.Project, ".git")); err != nil {
			return patch, nil, []string{"the project had no Git, so what was changed to get it running is not kept: " + strings.Join(c.Changed, "; ")}, nil
		}
		out, err := git(d.Project, "diff", "--name-only", "-z", "HEAD")
		if err != nil {
			return patch, nil, nil, err
		}
		tracked := slices.DeleteFunc(split(out), func(name string) bool {
			return !slices.ContainsFunc(c.Changed, func(entry string) bool { return strings.Contains(entry, name) })
		})
		var diff []byte
		if len(tracked) > 0 {
			if diff, err = git(d.Project, append([]string{"--literal-pathspecs", "diff", "--binary", "--no-renames", "HEAD", "--"}, tracked...)...); err != nil {
				return patch, nil, nil, err
			}
		}
		if err := os.WriteFile(patch, diff, 0o644); err != nil {
			return patch, nil, nil, err
		}
	}
	if info, err := os.Stat(patch); err != nil || info.Size() == 0 {
		return patch, nil, nil, err
	}
	out, err := git(d.Project, "apply", "--numstat", "-z", patch)
	for _, line := range split(out) {
		if f := strings.SplitN(line, "\t", 3); len(f) == 3 {
			names = append(names, f[2])
		}
	}
	return patch, names, nil, err
}

// Lay copies the files of the work tree over the project, only those whose bytes differ (so builds stay
// incremental), deletes what the project's commit or an earlier lay had and the work tree has not, and applies the
// local patch. Everything else in the project stays.
func (d Dirs) Lay() (notes []string, err error) {
	source, err := files(d.Work)
	if err != nil {
		return nil, err
	}
	patch, local, notes, err := d.local()
	if err != nil {
		return nil, err
	}
	added, changed := d.list("added"), d.list("changed")
	gone := maps.Clone(added)
	// Submodules are left alone: a work tree has only their empty folders.
	if out, err := git(d.Project, "ls-tree", "-r", "-z", "HEAD"); err == nil {
		for _, line := range split(out) {
			if info, name, ok := strings.Cut(line, "\t"); ok && (strings.HasPrefix(info, "100") || strings.HasPrefix(info, "120000")) {
				gone[name] = true
			}
		}
	}
	for name := range gone {
		if _, _, ok := read(d.Project, name); ok && !source[name] {
			if err := os.Remove(filepath.Join(d.Project, name)); err != nil {
				return nil, err
			}
			changed[name] = true
		}
	}
	for name := range source {
		data, mode, _ := read(d.Work, name)
		have, was, there := read(d.Project, name)
		before := have
		if slices.Contains(local, name) {
			before, _ = git(d.Project, "show", "HEAD:"+name)
		}
		if !there {
			added[name] = true
		}
		if !there || was != mode || !bytes.Equal(before, data) {
			changed[name] = true
		}
		if !there || was != mode || !bytes.Equal(have, data) {
			if err := write(d.Project, name, data, mode); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range local {
		if source[name] {
			if _, err := git(d.Project, "apply", "--include="+name, patch); err != nil {
				notes = append(notes, "the local change of "+name+" does not fit this commit and was left out")
			}
		}
	}
	return notes, errors.Join(d.keep("added", added), d.keep("changed", changed))
}

type file struct {
	sum   [32]byte
	mode  fs.FileMode
	local []byte // the content as laid, of a file that holds a local change
}

// Carry takes the agent's changes of the project into commits of the work tree.
type Carry struct {
	dirs  Dirs
	known map[string]file // the files of the work tree, as they are in the project
	old   map[string]bool // what the project held beside them: never committed
	subs  []string        // the submodules of the commit
	below map[string]file // what their folders held at the start
}

// others are the project's files that its .gitignore does not name, seen by a Git of our own with nothing in it.
func (c *Carry) others() ([]string, error) {
	out, err := git(c.dirs.Project, "--git-dir="+filepath.Join(c.dirs.State, "carry"), "--work-tree=.", "ls-files", "-z", "--others", "--exclude-standard")
	return slices.DeleteFunc(split(out), func(name string) bool { return strings.HasSuffix(name, "/") }), err
}

// inside are the files and links at or below the folder of a submodule, as the project has them now.
func (c *Carry) inside(sub string) (map[string]file, error) {
	all := map[string]file{}
	names := map[string]bool{sub: true}
	if info, err := os.Lstat(filepath.Join(c.dirs.Project, sub)); err == nil && info.IsDir() {
		below, err := files(filepath.Join(c.dirs.Project, sub))
		if err != nil {
			return nil, err
		}
		names = map[string]bool{}
		for name := range below {
			names[filepath.Join(sub, name)] = true
		}
	}
	for name := range names {
		if data, mode, ok := read(c.dirs.Project, name); ok {
			all[name] = file{sum: sha256.Sum256(data), mode: mode}
		}
	}
	return all, nil
}

// Open lays the work tree over the project and remembers how the project then is.
func (d Dirs) Open() (*Carry, []string, error) {
	notes, err := d.Lay()
	if err != nil {
		return nil, nil, err
	}
	own := filepath.Join(d.State, "carry")
	if _, err := git(d.State, "init", "--quiet", "--bare", own); err != nil {
		return nil, nil, err
	}
	if _, err := git(own, "config", "core.bare", "false"); err != nil {
		return nil, nil, err
	}
	if data, mode, ok := read(d.Project, ".git/info/exclude"); ok && mode != fs.ModeSymlink {
		if err := write(own, "info/exclude", data, 0o644); err != nil {
			return nil, nil, err
		}
	}
	c := &Carry{dirs: d, known: map[string]file{}, old: map[string]bool{}, below: map[string]file{}}
	source, err := files(d.Work)
	if err != nil {
		return nil, nil, err
	}
	_, local, _, err := d.local()
	if err != nil {
		return nil, nil, err
	}
	for name := range source {
		data, mode, _ := read(d.Project, name)
		f := file{sum: sha256.Sum256(data), mode: mode}
		if slices.Contains(local, name) && mode != fs.ModeSymlink {
			f.local = data
		}
		c.known[name] = f
	}
	// The second run of a commit has its files without their Git, and commits nothing.
	var tree []byte
	if _, err := os.Lstat(filepath.Join(d.Work, ".git")); !errors.Is(err, fs.ErrNotExist) {
		if tree, err = git(d.Work, "ls-tree", "-r", "-z", "HEAD"); err != nil {
			return nil, nil, err
		}
	}
	for _, line := range split(tree) {
		if info, name, ok := strings.Cut(line, "\t"); ok && strings.HasPrefix(info, "160000") {
			c.subs = append(c.subs, name)
			below, err := c.inside(name)
			if err != nil {
				return nil, nil, err
			}
			maps.Copy(c.below, below)
		}
	}
	others, err := c.others()
	for _, name := range others {
		c.old[name] = !source[name]
	}
	return c, notes, err
}

// merge is the work tree's file with the agent's changes since base, so that the local part of base stays out.
func merge(work string, base, now []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "uw-merge")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := errors.Join(write(dir, "base", base, 0o644), write(dir, "now", now, 0o644)); err != nil {
		return nil, err
	}
	return git(dir, "merge-file", "-p", work, "base", "now")
}

// Commit puts every change the agent made to the project's files into the work tree and commits there. The answer
// lists every file.
func (c *Carry) Commit(message string) (string, error) {
	others, err := c.others()
	if err != nil {
		return "", err
	}
	var lines []string
	names := slices.Collect(maps.Keys(c.known))
	for _, name := range others {
		sub := slices.ContainsFunc(c.subs, func(sub string) bool { return name == sub || strings.HasPrefix(name, sub+"/") })
		if _, ok := c.known[name]; !ok && !c.old[name] && !sub {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, sub := range c.subs {
		below, err := c.inside(sub)
		if err != nil {
			return "", err
		}
		then := maps.Clone(c.below)
		maps.DeleteFunc(then, func(name string, _ file) bool { return name != sub && !strings.HasPrefix(name, sub+"/") })
		if !maps.EqualFunc(below, then, func(a, b file) bool { return a.sum == b.sum && a.mode == b.mode }) {
			lines = append(lines, "not committed, it belongs to the submodule "+sub)
		}
	}
	put := map[string][]byte{} // nil: deleted
	next := map[string]file{}
	for _, name := range names {
		was, known := c.known[name]
		data, mode, there := read(c.dirs.Project, name)
		now := file{sum: sha256.Sum256(data), mode: mode}
		switch {
		case !there:
			// A folder in the place of a file or link, or a link on the way, is a deletion of it.
			if info, err := os.Lstat(filepath.Join(c.dirs.Project, name)); err == nil && !info.IsDir() && reaches(c.dirs.Project, name) {
				lines = append(lines, "not committed, no ordinary file: "+name)
				continue
			}
			put[name], lines = nil, append(lines, "D "+name)
			continue
		case known && now.sum == was.sum && now.mode == was.mode:
			continue
		}
		line := "M " + name
		if !known {
			line = "A " + name
		}
		if mode == fs.ModeSymlink && outside(name, string(data)) {
			line += " -> " + string(data) + " (points outside the project)"
		}
		lines = append(lines, line)
		if was.local != nil && mode != fs.ModeSymlink {
			now.local = data
			if data, err = merge(filepath.Join(c.dirs.Work, name), was.local, data); err != nil {
				return "", fmt.Errorf("the change of %s meets the local change that Underswell keeps there; change other lines: %w", name, err)
			}
		}
		put[name], next[name] = append([]byte{}, data...), now
	}
	added, changed := c.dirs.list("added"), c.dirs.list("changed")
	// Every deletion comes before the first write: a write can put a link where a folder was.
	for _, name := range slices.Sorted(maps.Keys(put)) {
		changed[name] = true
		if put[name] != nil {
			continue
		}
		delete(c.known, name)
		if !reaches(c.dirs.Work, name) {
			continue
		}
		if err := os.Remove(filepath.Join(c.dirs.Work, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(put)) {
		if put[name] == nil {
			continue
		}
		if _, ok := c.known[name]; !ok {
			added[name] = true
		}
		if err := write(c.dirs.Work, name, put[name], next[name].mode); err != nil {
			return "", err
		}
		c.known[name] = next[name]
	}
	sha, err := c.commit(message)
	// Git ran as root here; the work tree stays the sandbox user's.
	if os.Getuid() == 0 {
		filepath.WalkDir(c.dirs.Work, func(path string, _ fs.DirEntry, _ error) error {
			return os.Lchown(path, sandbox.SandboxUID, sandbox.SharedGID)
		})
	}
	if err != nil {
		// What was left out is said also when nothing else changed.
		return "", fmt.Errorf("%w\n%s", err, strings.Join(lines, "\n"))
	}
	return sha + "\n" + strings.Join(lines, "\n"), errors.Join(c.dirs.keep("added", added), c.dirs.keep("changed", changed))
}

func (c *Carry) commit(message string) (string, error) {
	if _, err := git(c.dirs.Work, "add", "--all"); err != nil {
		return "", err
	}
	if _, err := git(c.dirs.Work, "diff", "--cached", "--quiet"); err == nil {
		return "", errors.New("there is nothing to commit")
	}
	if _, err := git(c.dirs.Work, "commit", "--quiet", "--no-verify", "--no-gpg-sign", "--message="+message); err != nil {
		return "", err
	}
	sha, err := git(c.dirs.Work, "rev-parse", "HEAD")
	return strings.TrimSpace(string(sha)), err
}
