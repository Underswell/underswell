package openrun

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// read answers the lines of a file from offset, as many as limit (0: all) and one part allow.
func (t *Tools) read(path string, offset, limit int) (string, error) {
	p := t.path(path)
	info, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file (%s)", p, info.Mode())
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, part)
	binary := fmt.Sprintf("%s is a binary file of %d bytes; inspect it with run", p, info.Size())
	if start, _ := r.Peek(8000); bytes.IndexByte(start, 0) >= 0 {
		return binary, nil
	}
	var out []byte
	line, note := 1, ""
	for note == "" {
		piece, err := r.ReadSlice('\n') // at most a part's size of one line
		if len(piece) > 0 && line >= offset {
			switch {
			case limit > 0 && line >= offset+limit:
				note = fmt.Sprintf("lines %d to %d; more follows: offset=%d", offset, line-1, line)
			case len(out)+len(piece) <= part:
				out = append(out, piece...)
			case bytes.IndexByte(out, '\n') >= 0: // the part ends before this line
				out = out[:bytes.LastIndexByte(out, '\n')+1]
				note = fmt.Sprintf("lines %d to %d; more follows: offset=%d", offset, line-1, line)
			default: // the part ends inside its only line, never inside a character
				n := part - len(out)
				for n > 0 && !utf8.RuneStart(piece[n]) {
					n--
				}
				out = append(out, piece[:n]...)
				note = fmt.Sprintf("line %d is longer than a part and is cut here; see the rest with run (cut -c), the next line with offset=%d", line, line+1)
			}
		}
		if err == nil {
			line++
		} else if errors.Is(err, io.EOF) {
			break
		} else if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
	}
	if bytes.IndexByte(out, 0) >= 0 {
		return binary, nil
	}
	if len(out) == 0 && offset > 1 {
		return "", fmt.Errorf("%s has no line %d", p, offset)
	}
	text := strings.ToValidUTF8(string(out), "\uFFFD")
	if text != string(out) {
		note = strings.TrimPrefix(note+"; not all of it is UTF-8 (shown as \uFFFD): change it with run", "; ")
	}
	if note != "" {
		text += "\n[" + note + "]"
	}
	return text, nil
}
