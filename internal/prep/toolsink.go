package prep

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"

	"underswell/internal/toolchain"
)

// toolSink takes the tools fetcher's output: the length n of the publisher's checksum file in decimal and a newline,
// the n bytes of that file, then the archive to the end, written to w. The checksum file is at most 4096 bytes and the
// archive at most maxDist, the bounds the fetch itself keeps.
type toolSink struct {
	w     io.Writer
	head  []byte
	sum   []byte
	want  int
	size  int64
	ready bool // the length line has been read
}

var errToolFrame = errors.New("the fetch output is not a checksum file and an archive")

func (s *toolSink) Write(p []byte) (int, error) {
	n := len(p)
	if !s.ready {
		i := bytes.IndexByte(p, 10)
		if i < 0 {
			i = len(p)
		}
		s.head = append(s.head, p[:i]...)
		if len(s.head) > 4 {
			return 0, errToolFrame
		}
		if p = p[i:]; len(p) == 0 {
			return n, nil
		}
		p = p[1:]
		v, err := strconv.Atoi(string(s.head))
		if err != nil || v < 1 || v > 4096 || string(s.head) != strconv.Itoa(v) {
			return 0, errToolFrame
		}
		s.want, s.ready = v, true
	}
	k := min(len(p), s.want-len(s.sum))
	s.sum, p = append(s.sum, p[:k]...), p[k:]
	if s.size += int64(len(p)); s.size > maxDist {
		return 0, errToolFrame
	}
	if len(p) > 0 {
		if _, err := s.w.Write(p); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// verify checks the archive in f, which the sink wrote, against the publisher's checksum file it took and the wrapper's
// sum project ("" when there is none), and gives the archive's sha256.
func (s *toolSink) verify(d toolchain.Dist, f *os.File, project string) (string, error) {
	if !s.ready || len(s.sum) != s.want {
		return "", errToolFrame
	}
	pub, err := toolchain.ParseSum(d, s.sum)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		return "", err
	}
	return toolchain.Verify(d, f, pub, project)
}
