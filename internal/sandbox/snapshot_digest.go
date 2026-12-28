package sandbox

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
)

// ErrSnapshotRefused is a snapshot that is not exactly the commit's files: an entry that is not
// in the commit (.git included), a missing file, a mode that differs, or an entry that is
// neither a regular file nor a symlink (63b, 63h). Any other error of a snapshot is an
// infrastructure failure.
var ErrSnapshotRefused = errors.New("the snapshot is not exactly the commit's files")

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrSnapshotRefused, fmt.Sprintf(format, args...))
}

// Git's file modes: the only entries a snapshot may hold.
const (
	modeFile    = "100644"
	modeExec    = "100755"
	modeSymlink = "120000"
	modeGitlink = "160000" // a submodule: in a clone, an empty folder
)

// treeFiles reads `git ls-tree -r -z` output into path -> mode, and each gitlink's path -> commit id. An entry that
// is neither a regular file, a symlink nor a gitlink refuses the snapshot.
func treeFiles(tree string) (map[string]string, map[string]string, error) {
	files, commits := map[string]string{}, map[string]string{}
	for _, rec := range strings.Split(tree, "\x00") {
		if rec == "" {
			continue
		}
		meta, path, ok := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || path == "" {
			return nil, nil, fmt.Errorf("unreadable git ls-tree entry %q", rec)
		}
		switch fields[0] {
		case modeFile, modeExec, modeSymlink:
			files[path] = fields[0]
		case modeGitlink:
			files[path], commits[path] = fields[0], fields[2]
		default:
			return nil, nil, refused("the commit holds %s with mode %s, which is neither a regular file nor a symlink", path, fields[0])
		}
	}
	return files, commits, nil
}

// snapshotFile is one entry of a snapshot volume: its git mode and the sha256 of its content (a
// symlink: of its target string).
type snapshotFile struct{ mode, sum, target string } // target: a symlink's, never followed

// readVolume reads the snapshot volume's tar stream: every file and symlink with its mode and sum,
// and every directory; an empty directory is also an entry, a gitlink. Any other entry, and a name that appears twice, refuses the snapshot. An
// entry whose name skip reports is left out; skip may be nil.
func readVolume(r io.Reader, skip func(name string) bool) (map[string]snapshotFile, []string, error) {
	got := map[string]snapshotFile{}
	var dirs []string
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			addEmptyDirs(got, dirs)
			return got, dirs, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("reading the snapshot's tar stream: %w", err)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
		if name == "" || name == "." || (skip != nil && skip(name)) {
			continue
		}
		if _, dup := got[name]; dup {
			return nil, nil, refused("%s appears twice", name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			dirs = append(dirs, name)
		case tar.TypeReg:
			mode := modeFile
			if h.Mode&0o111 != 0 {
				mode = modeExec
			}
			sum := sha256.New()
			if _, err := io.Copy(sum, tr); err != nil {
				return nil, nil, fmt.Errorf("reading %s from the snapshot: %w", name, err)
			}
			got[name] = snapshotFile{mode, hex.EncodeToString(sum.Sum(nil)), ""}
		case tar.TypeSymlink:
			sum := sha256.Sum256([]byte(h.Linkname))
			got[name] = snapshotFile{modeSymlink, hex.EncodeToString(sum[:]), h.Linkname}
		default:
			return nil, nil, refused("%s is neither a regular file nor a symlink (tar type %q)", name, h.Typeflag)
		}
	}
}

// addEmptyDirs adds each directory that holds nothing as a gitlink entry with the sum of no bytes: a submodule that is
// not filled. A .git is never one.
func addEmptyDirs(got map[string]snapshotFile, dirs []string) {
	// Every folder above an entry holds something, also one that only its sub-folder shows.
	parents := map[string]bool{}
	mark := func(name string) {
		for d := path.Dir(name); d != "." && d != "/" && !parents[d]; d = path.Dir(d) {
			parents[d] = true
		}
	}
	for name := range got {
		mark(name)
	}
	for _, d := range dirs {
		mark(d)
	}
	none := sha256.Sum256(nil)
	for _, d := range dirs {
		if _, taken := got[d]; !taken && !parents[d] && !slices.Contains(strings.Split(d, "/"), ".git") {
			got[d] = snapshotFile{modeGitlink, hex.EncodeToString(none[:]), ""}
		}
	}
}

// digestOf is "sha256:" and the sha256 over the lines "<mode> <path> <sum>\n", sorted by path.
func digestOf(files map[string]snapshotFile) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var lines strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&lines, "%s %s %s\n", files[p].mode, p, files[p].sum)
	}
	sum := sha256.Sum256([]byte(lines.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contentDigest reads the snapshot volume's tar stream and returns its content digest:
// "sha256:" and the sha256 over the lines "<mode> <path> <sha256 of the content>\n", sorted by
// path, of every file. A symlink is hashed by its target string and never followed (63b). The
// volume must hold exactly the files of tree, with their modes, directories only as their parents,
// and an empty directory for each gitlink: anything else, .git included, refuses the snapshot (63h).
func contentDigest(r io.Reader, tree string) (string, error) {
	digest, _, err := contentManifest(r, tree)
	return digest, err
}

// contentManifest is contentDigest with the manifest of the same files.
func contentManifest(r io.Reader, tree string) (string, []TreeFile, error) {
	want, commits, err := treeFiles(tree)
	if err != nil {
		return "", nil, err
	}
	got, dirs, err := readVolume(r, nil)
	if err != nil {
		return "", nil, err
	}
	for _, d := range dirs {
		if !holdsAFile(d, want) {
			return "", nil, refused("%s/ is a directory that holds no file of the commit", d)
		}
	}
	for path, f := range got {
		mode, ok := want[path]
		switch {
		case !ok:
			return "", nil, refused("%s is not in the commit", path)
		case mode != f.mode:
			return "", nil, refused("%s has mode %s, the commit says %s", path, f.mode, mode)
		}
	}
	for path := range want {
		if _, ok := got[path]; !ok {
			return "", nil, refused("%s of the commit is missing", path)
		}
	}
	// The digest is of the folders; the manifest names each submodule's commit.
	digest := digestOf(got)
	for path, id := range commits {
		sum := sha256.Sum256([]byte(id))
		got[path] = snapshotFile{modeGitlink, hex.EncodeToString(sum[:]), ""}
	}
	return digest, filesOf(got), nil
}

// VolumeDigest is check 63a's digest: the content digest of a snapshot volume read again at verify
// time, when its .git is gone and there is no tree to check it against. It is the same formula as
// contentDigest, so an unchanged volume gives its creation digest; an entry added since (a file,
// .git included) changes it, and an entry that cannot be in a snapshot (a directory that holds no
// file, an empty .git included, or an entry that is neither a regular file nor a symlink) is
// refused. A directory that holds nothing at all, .git apart, counts as a gitlink entry.
func VolumeDigest(r io.Reader) (string, error) {
	return volumeDigest(r, nil)
}

// WorktreeDigest is the content digest (revision 1, the formula of the candidate snapshot) of a
// worktree's tar stream, with the worktree's root .git directory left out: every other entry
// counts, and symlinks are hashed by their target and never followed. An entry that cannot be in
// a snapshot is refused, so it never equals one.
func WorktreeDigest(r io.Reader) (string, error) {
	return volumeDigest(r, func(name string) bool { return name == ".git" || strings.HasPrefix(name, ".git/") })
}

func volumeDigest(r io.Reader, skip func(name string) bool) (string, error) {
	got, dirs, err := readVolume(r, skip)
	if err != nil {
		return "", err
	}
	modes := modesOf(got)
	for _, d := range dirs {
		if !holdsAFile(d, modes) {
			return "", refused("%s/ is a directory that holds no file", d)
		}
	}
	return digestOf(got), nil
}

func modesOf(files map[string]snapshotFile) map[string]string {
	out := make(map[string]string, len(files))
	for p, f := range files {
		out[p] = f.mode
	}
	return out
}

func holdsAFile(dir string, files map[string]string) bool {
	if files[dir] == modeGitlink {
		return true
	}
	for p := range files {
		if strings.HasPrefix(p, dir+"/") {
			return true
		}
	}
	return false
}
