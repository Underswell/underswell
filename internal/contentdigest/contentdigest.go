// Package contentdigest is the content digest of a tree's tar stream (UW Vessel C1 V1): the formula of
// internal/sandbox's VolumeDigest, in a small pure package that the server and the runner binary both
// import. A pin in internal/sandbox keeps the two equal.
package contentdigest

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// ErrRefused is a stream that cannot be a snapshot: a name twice, an entry that is neither a
// regular file nor a symlink, or a directory that holds no file.
var ErrRefused = errors.New("the snapshot is not exactly the commit's files")

// Git's file modes, the only entries a digest counts.
const (
	ModeFile    = "100644"
	ModeExec    = "100755"
	ModeSymlink = "120000"
	ModeGitlink = "160000" // an empty folder: a submodule that is not filled
)

// Volume reads a tar stream and returns "sha256:" and the sha256 over the lines
// "<mode> <path> <sha256 of the content>", each ended by a line feed, sorted by path. A symlink is
// hashed by its target string and never followed. A directory that holds nothing at all, .git apart, is a line of
// mode 160000 with the sum of no bytes.
func Volume(r io.Reader) (string, error) {
	files := map[string]entry{}
	var dirs []string
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("reading the snapshot's tar stream: %w", err)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
		if name == "" || name == "." {
			continue
		}
		if _, dup := files[name]; dup {
			return "", fmt.Errorf("%w: %s appears twice", ErrRefused, name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			dirs = append(dirs, name)
		case tar.TypeReg:
			mode := ModeFile
			if h.Mode&0o111 != 0 {
				mode = ModeExec
			}
			sum := sha256.New()
			if _, err := io.Copy(sum, tr); err != nil {
				return "", fmt.Errorf("reading %s from the snapshot: %w", name, err)
			}
			files[name] = entry{mode, hex.EncodeToString(sum.Sum(nil))}
		case tar.TypeSymlink:
			sum := sha256.Sum256([]byte(h.Linkname))
			files[name] = entry{ModeSymlink, hex.EncodeToString(sum[:])}
		default:
			return "", fmt.Errorf("%w: %s is neither a regular file nor a symlink (tar type %q)", ErrRefused, name, h.Typeflag)
		}
	}
	addEmptyDirs(files, dirs)
	for _, d := range dirs {
		if !holdsAFile(d, files) {
			return "", fmt.Errorf("%w: %s/ is a directory that holds no file", ErrRefused, d)
		}
	}
	return digestOf(files), nil
}

// addEmptyDirs adds each directory that holds nothing as a gitlink entry.
func addEmptyDirs(files map[string]entry, dirs []string) {
	// Every folder above an entry holds something, also one that only its sub-folder shows.
	parents := map[string]bool{}
	mark := func(name string) {
		for d := path.Dir(name); d != "." && d != "/" && !parents[d]; d = path.Dir(d) {
			parents[d] = true
		}
	}
	for name := range files {
		mark(name)
	}
	for _, d := range dirs {
		mark(d)
	}
	none := sha256.Sum256(nil)
	for _, d := range dirs {
		if _, taken := files[d]; !taken && !parents[d] && !slices.Contains(strings.Split(d, "/"), ".git") {
			files[d] = entry{ModeGitlink, hex.EncodeToString(none[:])}
		}
	}
}
