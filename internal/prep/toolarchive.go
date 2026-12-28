package prep

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
)

// entry takes one archive entry: its name, its type and permission bits, and its content.
type entry func(name string, mode os.FileMode, r io.Reader) error

// untar gives each entry of a .tar.gz archive to put: a directory as a directory, a regular file as a regular file,
// and every other type (a link included) as an irregular entry; pax global headers are skipped.
func untar(archive string, put entry) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		mode := os.ModeIrregular
		switch h.Typeflag {
		case tar.TypeXGlobalHeader:
			continue
		case tar.TypeDir:
			mode = os.ModeDir | 0o755
		case tar.TypeReg:
			mode = os.FileMode(h.Mode).Perm()
		}
		if err := put(h.Name, mode, t); err != nil {
			return err
		}
	}
}

// unzip gives each entry of a .zip archive to put, with the mode its header records (a link is a link).
func unzip(archive string, put entry) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		r, err := f.Open()
		if err == nil {
			err = put(f.Name, f.Mode(), r)
			r.Close()
		}
		if err != nil {
			return err
		}
	}
	return nil
}
