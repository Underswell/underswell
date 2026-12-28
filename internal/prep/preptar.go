package prep

import (
	"archive/tar"
	"bytes"
	"slices"
	"strings"
)

// setupTar is the setup container's standard input: the deps proxy's allowlist at allow/allowlist and each input file
// under in/, sorted, mode 0644 (0755 for git's executable mode 100755); tar makes the directories.
func setupTar(allow []byte, files []File, data map[string][]byte) ([]byte, error) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	add := func(name string, mode int64, body []byte) error {
		if err := w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: mode, Size: int64(len(body))}); err != nil {
			return err
		}
		_, err := w.Write(body)
		return err
	}
	err := add("allow/allowlist", 0o644, allow)
	files = slices.Clone(files)
	slices.SortFunc(files, func(x, y File) int { return strings.Compare(x.Path, y.Path) })
	for _, f := range files {
		mode := int64(0o644)
		if f.Mode == "100755" {
			mode = 0o755
		}
		if err == nil {
			err = add("in/"+f.Path, mode, data[f.Path])
		}
	}
	if err == nil {
		err = w.Close()
	}
	return b.Bytes(), err
}
