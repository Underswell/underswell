package runner

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"runtime"
)

// The macOS launcher starts the service under umask 077, which strips every mode the runner asks for
// to the service account alone: in an installed acceptance run the job account could not read an
// inline input (mode 0600, exit 126). So each file and directory laid for the job gets its mode set
// explicitly after it is created, which the umask does not touch. Windows has no umask and keeps its
// access model: nothing changes there.

// setLaidMode sets mode on f, a file or directory the runner has just created for the job.
func setLaidMode(f *os.File, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return f.Chmod(mode)
}

// writeLaidFile writes b to name inside ws with mode, set on the open file before the bytes.
func writeLaidFile(ws *os.Root, name string, b []byte, mode os.FileMode) error {
	f, err := ws.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	err = setLaidMode(f, mode)
	if err == nil {
		_, err = f.Write(b)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// mkdirLaid is ws.MkdirAll(dir, 0o755) whose new directories get mode 0755 explicitly; one already
// in place is left as it is and must be a directory. On Windows it is ws.MkdirAll unchanged.
func mkdirLaid(ws *os.Root, dir string) error {
	if runtime.GOOS == "windows" {
		return ws.MkdirAll(dir, 0o755)
	}
	if dir == "." {
		return nil
	}
	if err := mkdirLaid(ws, path.Dir(dir)); err != nil {
		return err
	}
	err := ws.Mkdir(dir, 0o755)
	if errors.Is(err, fs.ErrExist) {
		if fi, serr := ws.Stat(dir); serr == nil && fi.IsDir() {
			return nil
		}
		return err
	}
	if err != nil {
		return err
	}
	return ws.Chmod(dir, 0o755)
}
