package prep

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// lstatTree is cacheTree for a host with no openat: an Lstat of the entry, then the operation by its path.
type lstatTree struct{ dir string }

// openLstatRoot opens the root as a directory that is no link.
func openLstatRoot(root string) (cacheTree, error) {
	if fi, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return nil, errAbsent
	} else if err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, errNotDir
	}
	return lstatTree{root}, nil
}

func (t lstatTree) kind(name string) (entKind, error) {
	fi, err := os.Lstat(filepath.Join(t.dir, name))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return kindOther, errAbsent
	case err != nil:
		return kindOther, err
	case fi.IsDir():
		return kindDir, nil
	case fi.Mode().IsRegular():
		return kindFile, nil
	}
	return kindOther, nil
}

func (t lstatTree) Sub(name string) (cacheTree, error) {
	switch k, err := t.kind(name); {
	case err != nil:
		return nil, err
	case k != kindDir:
		return nil, errNotDir
	}
	return lstatTree{filepath.Join(t.dir, name)}, nil
}

func (t lstatTree) Mkdir(name string) (cacheTree, error) {
	p := filepath.Join(t.dir, name)
	if _, err := t.kind(name); errors.Is(err, errAbsent) {
		if err := errors.Join(os.Mkdir(p, 0o755), os.Chmod(p, 0o755)); err != nil {
			return nil, err
		}
	}
	return t.Sub(name)
}

func (t lstatTree) Entries() ([]treeEnt, error) {
	es, err := os.ReadDir(t.dir)
	var out []treeEnt
	for _, e := range es {
		k := kindOther
		switch {
		case e.IsDir():
			k = kindDir
		case e.Type().IsRegular():
			k = kindFile
		}
		out = append(out, treeEnt{e.Name(), k})
	}
	return out, err
}

func (t lstatTree) Read(name string) ([]byte, error) {
	switch k, err := t.kind(name); {
	case err != nil:
		return nil, err
	case k != kindFile:
		return nil, errNotFile
	}
	return os.ReadFile(filepath.Join(t.dir, name))
}

func (t lstatTree) Remove(name string) error { return os.RemoveAll(filepath.Join(t.dir, name)) }

func (t lstatTree) Fix(name string, f modeFix) error {
	p := filepath.Join(t.dir, name)
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return errNotFile
	}
	return os.Chmod(p, f(fi.IsDir(), fi.Mode().Perm()))
}

func (t lstatTree) Create(name string, b []byte) error {
	f, err := os.OpenFile(filepath.Join(t.dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

func (t lstatTree) Close() error { return nil }
