package engine

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// parseBlobs takes the reader's frames, "blob <size> <path>", LF, the bytes, LF, each of a path that was asked for, once.
func parseBlobs(out []byte, asked []string, into map[string][]byte) error {
	bad := errors.New("engine: the tree read's output is not the reader's framing")
	for len(out) > 0 {
		head, rest, ok := bytes.Cut(out, []byte(string(rune(10))))
		f := strings.SplitN(string(head), " ", 3)
		if !ok || len(f) != 3 || f[0] != "blob" {
			return bad
		}
		n, err := strconv.Atoi(f[1])
		if err != nil || n < 0 || len(rest) < n+1 || rest[n] != 10 {
			return bad
		}
		if _, dup := into[f[2]]; dup || !slices.Contains(asked, f[2]) {
			return fmt.Errorf("%w: the path %q was not asked for or came twice", bad, f[2])
		}
		into[f[2]] = append([]byte(nil), rest[:n]...)
		out = rest[n+1:]
	}
	return nil
}
