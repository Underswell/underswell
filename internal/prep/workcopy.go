package prep

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CopyInputs copies a preparation's read-only inputs to its work copy, which the recipe runs in and writes to
// (Maven's stub classes): directories and regular files only. A link or any other kind of file is refused, so that
// nothing written into the copy lands outside it.
func CopyInputs(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case !d.Type().IsRegular():
			return errors.New("prep: the input " + rel + " is not a regular file or a directory")
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, raw, 0o644)
	})
}

// LineRedactor writes on to W each whole line with every credential form R knows hidden, so that a form split
// between two writes is whole when it is hidden. Flush writes what follows the last line end.
type LineRedactor struct {
	W   io.Writer
	R   *Redactor
	buf []byte
}

func (l *LineRedactor) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	i := bytes.LastIndexByte(l.buf, nl[0])
	if i < 0 {
		return len(p), nil
	}
	_, err := l.W.Write(l.R.Redact(l.buf[:i+1]))
	l.buf = append(l.buf[:0], l.buf[i+1:]...)
	return len(p), err
}

// Flush writes the rest, after the last line end, hidden the same way.
func (l *LineRedactor) Flush() error {
	_, err := l.W.Write(l.R.Redact(l.buf))
	l.buf = nil
	return err
}
