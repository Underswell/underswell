package prep

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"underswell/internal/toolchain"
)

// ToolsVolume is the installation's shared tools cache (design 2.2). A tool lies in its ToolSubpath and is mounted
// read-only from there with volume-subpath at /opt/uw/<tool>.
const ToolsVolume = "uw-tools"

// ToolSubpath is a distribution's place in the tools volume: <tool>/<version>.
func ToolSubpath(d toolchain.Dist) string { return d.Tool + "/" + d.Version }

// UnpackTool unpacks a verified archive of d (.tar.gz or .zip, by its URL) into dir, a new directory, without the
// archive's one top directory (apache-maven-V/, gradle-V/), so that dir/bin/mvn or dir/bin/gradle is the tool. Only
// directories and regular files are taken: a link, another entry type, a second top directory or a path that would
// leave dir is refused, and nothing is left. Files are 0755 when executable, else 0644; directories 0755.
func UnpackTool(d toolchain.Dist, archive, dir string) (err error) {
	if err = os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
			err = errors.New("prep: unpacking " + d.Tool + " " + d.Version + ": " + err.Error())
		}
	}()
	top := ""
	put := func(name string, mode os.FileMode, r io.Reader) error {
		first, rest, _ := strings.Cut(strings.TrimPrefix(name, "./"), "/")
		if top == "" {
			top = first
		}
		clean := path.Clean(rest)
		switch {
		case first == "" || first != top || path.IsAbs(rest) || clean == ".." || strings.HasPrefix(clean, "../"):
			return errors.New(name + " is outside the archive's one top directory")
		case mode.IsDir():
			return os.MkdirAll(filepath.Join(dir, clean), 0o755)
		case !mode.IsRegular():
			return errors.New(name + " is not a directory or a regular file")
		}
		p := filepath.Join(dir, clean)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644|mode.Perm()&0o111)
		if err == nil {
			_, err = io.Copy(f, r)
			err = errors.Join(err, f.Close())
		}
		return err
	}
	if strings.HasSuffix(d.URL, ".zip") {
		return unzip(archive, put)
	}
	return untar(archive, put)
}
