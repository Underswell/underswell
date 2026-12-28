package runner

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"underswell/internal/vessel/wire"
)

// extract lays a candidate archive into the workspace through ws (os.Root: nothing outside it). It
// refuses an absolute path, "..", a name twice (seen is shared by all inputs), an entry that is not
// a directory, a regular file or a symlink, and any entry below a symlink it created: no write goes
// through a symlink. A fresh extraction creates every regular file exclusively.
func extract(ws *os.Root, archive []byte, seen map[string]bool) error {
	return lay(ws, archive, seen, false)
}

// replayExtract lays again an archive identical to the one an interrupted attempt saved and
// verified. It keeps every guard of extract; the only difference is that a regular member already
// in place is reused when its bytes match the archive exactly and its full mode matches by
// archiveRegularModeMatches, and refused (left untouched) otherwise.
func replayExtract(ws *os.Root, archive []byte, seen map[string]bool) error {
	return lay(ws, archive, seen, true)
}

// lay extracts archive; with replay, a regular member already in place is compared through the
// first non-nil match (archiveRegularModeMatches when there is none) at both mode checks.
func lay(ws *os.Root, archive []byte, seen map[string]bool, replay bool, match ...func(os.FileMode, os.FileMode) bool) error {
	modeMatches := archiveRegularModeMatches
	for _, m := range match {
		if m != nil {
			modeMatches = m
			break
		}
	}
	tr := tar.NewReader(bytes.NewReader(archive))
	links := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
		if name == "" || name == "." {
			continue
		}
		if !wire.RelPath(name) || seen[name] {
			return fmt.Errorf("runner: archive entry %q is outside the workspace or repeated", name)
		}
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			if links[d] {
				return fmt.Errorf("runner: archive entry %q is below a symlink", name)
			}
		}
		seen[name] = true
		if err := place(ws, tr, h, name, links, replay, modeMatches); err != nil {
			return err
		}
	}
}

// regularMode is the mode a regular archive member is created with: executable or not.
func regularMode(h *tar.Header) os.FileMode {
	if h.Mode&0o111 != 0 {
		return 0o755
	}
	return 0o644
}

func place(ws *os.Root, r io.Reader, h *tar.Header, name string, links map[string]bool, replay bool, modeMatches func(os.FileMode, os.FileMode) bool) error {
	if h.Typeflag != tar.TypeDir {
		if err := mkdirLaid(ws, path.Dir(name)); err != nil {
			return err
		}
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return mkdirLaid(ws, name)
	case tar.TypeReg:
		mode := regularMode(h)
		f, err := ws.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if replay && errors.Is(err, fs.ErrExist) {
			if !archiveMatchesRegular(ws, name, r, mode, modeMatches) {
				return fmt.Errorf("runner: archive entry %q differs from the file already in place", name)
			}
			return nil
		}
		if err != nil {
			return err
		}
		err = setLaidMode(f, mode)
		if err == nil {
			_, err = io.Copy(f, r)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	case tar.TypeSymlink:
		links[name] = true
		return ws.Symlink(h.Linkname, name)
	}
	return fmt.Errorf("runner: archive entry %q is neither a directory, a file nor a symlink", name)
}

// archiveMatchesRegular reports whether name, inside ws, is a regular file (not a symlink) whose full
// mode matches mode by modeMatches, both before (Lstat) and after (Stat) it is opened, that is the
// same file both times, and whose bytes are exactly the member's. It only reads: nothing is changed.
func archiveMatchesRegular(ws *os.Root, name string, r io.Reader, mode os.FileMode, modeMatches func(os.FileMode, os.FileMode) bool) bool {
	want, err := io.ReadAll(r)
	if err != nil {
		return false
	}
	before, err := ws.Lstat(name)
	if err != nil || !modeMatches(before.Mode(), mode) || !before.Mode().IsRegular() {
		return false
	}
	f, err := ws.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil || !modeMatches(after.Mode(), mode) || !after.Mode().IsRegular() || !os.SameFile(before, after) ||
		after.Size() != int64(len(want)) {
		return false
	}
	got, err := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
	return err == nil && bytes.Equal(got, want)
}
