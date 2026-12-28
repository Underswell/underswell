package tdd

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Copy copies the tree at from to the new directory to: directories (with owner rwx added, so the copy can be filled),
// regular files with their permission bits, and symbolic links as links (their targets are not followed); every .git is
// left out, and so is every .cargo (file, directory or link, at any depth): cargo reads the configuration of the
// directory it runs in, so a repository's .cargo/config.toml must not reach the build copy (R-1, a source or a registry
// the repository chose). Any other kind of file is an error.
func (ObserverHost) Copy(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if (d.Name() == ".git" || d.Name() == ".cargo") && p != from {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.Mkdir(target, info.Mode().Perm()|0o700)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if err := os.WriteFile(target, data, 0o600); err != nil {
				return err
			}
			return os.Chmod(target, info.Mode().Perm())
		}
		return &fs.PathError{Op: "copy", Path: p, Err: fs.ErrInvalid}
	})
}
