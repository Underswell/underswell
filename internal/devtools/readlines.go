package devtools

import "strings"

// ReadLines returns limit lines of a file from line offset, the first line being 1; a limit of 0
// reads to the end. A file up to MaxEdit is read; the lines asked for must fit in MaxFile.
func (t *Tools) ReadLines(path string, offset, limit int) (string, error) {
	if offset < 1 || limit < 0 {
		return "", refuse(EdgeBadArguments, "offset starts at 1 and limit at 0")
	}
	all, err := t.lines(path)
	if err != nil {
		return "", err
	}
	if offset > len(all) {
		return "", refuse(EdgeBadArguments, "%s has %d lines", path, len(all))
	}
	end := len(all)
	if limit > 0 && offset-1+limit < end {
		end = offset - 1 + limit
	}
	out := strings.Join(all[offset-1:end], "")
	if len(out) > MaxFile {
		return "", refuse(EdgeTooLarge, "lines %d to %d are %d bytes, the cap is %d; ask for fewer", offset, end, len(out), MaxFile)
	}
	return out, nil
}
