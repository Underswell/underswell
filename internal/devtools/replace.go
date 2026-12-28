package devtools

import (
	"os"
	"strings"
)

// Replace turns the one old in a file into new, in place, keeping its mode.
func (t *Tools) Replace(path, old, new string) error {
	if old == "" {
		return refuse(EdgeBadArguments, "old is empty")
	}
	if len(old)+len(new) > MaxFile {
		return refuse(EdgeTooLarge, "old and new are %d bytes, the cap is %d", len(old)+len(new), MaxFile)
	}
	rel, data, err := t.editable(path)
	if err != nil {
		return err
	}
	if n := strings.Count(string(data), old); n != 1 {
		return refuse(EdgeBadArguments, "old occurs %d times in %s, not once", n, path)
	}
	out := strings.Replace(string(data), old, new, 1)
	if len(out) > MaxEdit {
		return refuse(EdgeTooLarge, "%s would be %d bytes, the cap is %d", path, len(out), MaxEdit)
	}
	f, err := t.rt.OpenFile(rel, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return t.classify(err)
	}
	if _, err := f.WriteString(out); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
