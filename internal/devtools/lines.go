package devtools

import "strings"

// lines splits a regular file of at most MaxEdit after each newline.
func (t *Tools) lines(path string) ([]string, error) {
	rel, err := t.locate(path)
	if err != nil {
		return nil, err
	}
	info, err := t.rt.Lstat(rel)
	if err != nil {
		return nil, t.classify(err)
	}
	if !info.Mode().IsRegular() || info.Size() > MaxEdit {
		return nil, refuse(EdgeTooLarge, "%s is not a regular file of at most %d bytes", path, MaxEdit)
	}
	data, err := t.rt.ReadFile(rel)
	if err != nil {
		return nil, t.classify(err)
	}
	all := strings.SplitAfter(string(data), "\n")
	if all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	return all, nil
}
