package toolimage

import (
	"archive/tar"
	"bytes"
	"time"
)

// Context is the build context of s as a tar archive for docker build on standard input: the Dockerfile df, then the
// context files, each a regular file of root, mode 0644, time 0 (the same input, the same bytes). Nil when there is none,
// and df alone is the input. The legacy builder reads it: no heredoc, no BuildKit syntax.
func Context(s Spec, df string) ([]byte, error) {
	files := contextFiles(s)
	if len(files) == 0 {
		return nil, nil
	}
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, f := range append([]contextFile{{"Dockerfile", 0o644, df}}, files...) {
		h := &tar.Header{Name: f.Name, Mode: f.Mode, Size: int64(len(f.Body)), Typeflag: tar.TypeReg, ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR}
		if err := w.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.Body)); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
