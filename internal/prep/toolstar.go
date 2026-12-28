package prep

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func singleFileTar(name string, mode int64, body []byte) ([]byte, error) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	if err := w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: mode, Size: int64(len(body))}); err != nil {
		return nil, err
	}
	if _, err := w.Write(body); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// writeTree writes tree as a tar of regular files and directories under sub/, and the marker sub.sha256 after them.
func writeTree(w io.Writer, tree, sub, sum string) error {
	tw := tar.NewWriter(w)
	err := filepath.WalkDir(tree, func(p string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(tree, p)
		if err != nil || rel == "." && !e.IsDir() {
			return errors.Join(err, errors.New("not a tree"))
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		h := &tar.Header{Name: filepath.ToSlash(filepath.Join(sub, rel)), Mode: int64(info.Mode().Perm())}
		switch {
		case info.IsDir():
			h.Typeflag = tar.TypeDir
		case info.Mode().IsRegular():
			h.Typeflag, h.Size = tar.TypeReg, info.Size()
		default:
			return errors.New("not a directory or a regular file: " + rel)
		}
		if err := tw.WriteHeader(h); err != nil || h.Typeflag == tar.TypeDir {
			return err
		}
		f, err := os.Open(p)
		if err == nil {
			_, err = io.Copy(tw, f)
			err = errors.Join(err, f.Close())
		}
		return err
	})
	if err == nil {
		err = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: sub + ".sha256", Mode: 0o644, Size: int64(len(sum) + 1)})
	}
	if err == nil {
		_, err = tw.Write([]byte(sum + string(rune(10))))
	}
	return errors.Join(err, tw.Close())
}
