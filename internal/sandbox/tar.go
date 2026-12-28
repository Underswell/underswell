package sandbox

import (
	"archive/tar"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// tarDir streams dir (the project checkout with its .git directory) as a tar the
// populate container extracts into the worktree volume. Entry names are relative; only
// directories and regular files are allowed, so nothing in the stream can point
// outside the destination. An unsupported entry fails the stream.
func tarDir(dir string) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(writeTar(pw, dir))
	}()
	return pr
}

func writeTar(w io.Writer, dir string) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := &tar.Header{
			Name:    filepath.ToSlash(rel),
			Mode:    int64(info.Mode().Perm()),
			ModTime: info.ModTime(),
			Uid:     SandboxUID,
			Gid:     SharedGID,
		}
		switch {
		case d.IsDir():
			h.Typeflag = tar.TypeDir
			h.Name += "/"
			return tw.WriteHeader(h)
		case d.Type().IsRegular():
			h.Typeflag = tar.TypeReg
			h.Size = info.Size()
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(tw, f)
			return err
		}
		return fmt.Errorf("project entry %s is neither a directory nor a regular file (%v)", rel, d.Type())
	})
	if err != nil {
		return err
	}
	return tw.Close()
}
