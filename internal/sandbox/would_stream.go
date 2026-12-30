package sandbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// WouldRead is what WouldScript wrote: the raw commits, what each of them holds that differs from the base (Records),
// what each of them changes over its parents (Steps), and the files of Records by their object name, without those
// that are only deleted. Digest is of all that was read.
type WouldRead struct {
	Commits []WouldObject
	Records []WouldRecord
	Steps   []WouldRecord
	Blobs   map[string][]byte
	Digest  string
}

// WouldObject is one object of git.
type WouldObject struct {
	ID   string
	Data []byte
}

// WouldRecord is one path of one commit against the base or a parent; a mode of zeros is a side that does not exist.
type WouldRecord struct{ OldMode, NewMode, Old, New, Status, Path string }

// object takes one object of git's batch form off b.
func object(b []byte) (o WouldObject, rest []byte, ok bool) {
	head, b, ok := bytes.Cut(b, []byte{10})
	f := strings.Fields(string(head))
	if !ok || len(f) != 3 {
		return o, nil, false
	}
	n, err := strconv.Atoi(f[2])
	if err != nil || n < 0 || n >= len(b) || b[n] != 10 {
		return o, nil, false
	}
	return WouldObject{f[0], b[:n]}, b[n+1:], true
}

// section takes one length line and its bytes off b.
func section(b []byte) (sec, rest []byte, ok bool) {
	head, b, ok := bytes.Cut(b, []byte{10})
	n, err := strconv.Atoi(strings.TrimSpace(string(head)))
	if !ok || err != nil || n < 0 || n > len(b) {
		return nil, nil, false
	}
	return b[:n], b[n:], true
}

// records reads git's raw records in their form with zero bytes.
func records(b []byte) (all []WouldRecord, ok bool) {
	for len(b) > 0 {
		meta, rest, ok1 := bytes.Cut(b, []byte{0})
		path, rest, ok2 := bytes.Cut(rest, []byte{0})
		f := strings.Fields(strings.TrimPrefix(string(meta), ":"))
		if !ok1 || !ok2 || len(f) != 5 {
			return nil, false
		}
		all, b = append(all, WouldRecord{f[0], f[1], f[2], f[3], f[4], string(path)}), rest
	}
	return all, true
}

// ParseWould reads the whole stream. A stream that is cut or has any other form is refused.
func ParseWould(b []byte) (s WouldRead, ok bool) {
	sum := sha256.Sum256(b)
	s.Digest, s.Blobs = hex.EncodeToString(sum[:]), map[string][]byte{}
	head, b, ok0 := bytes.Cut(b, []byte{10})
	want := strings.Fields(string(head))
	if !ok0 || len(want) != 2 {
		return s, false
	}
	asked, err1 := strconv.Atoi(want[0])
	files, err2 := strconv.Atoi(want[1])
	if err1 != nil || err2 != nil {
		return s, false
	}
	commits, b, ok1 := section(b)
	paths, b, ok2 := section(b)
	steps, b, ok3 := section(b)
	if !ok1 || !ok2 || !ok3 {
		return s, false
	}
	var o WouldObject
	for len(commits) > 0 {
		if o, commits, ok = object(commits); !ok {
			return s, false
		}
		s.Commits = append(s.Commits, o)
	}
	if len(s.Commits) != asked {
		return s, false
	}
	if s.Records, ok = records(paths); !ok {
		return s, false
	}
	if s.Steps, ok = records(steps); !ok {
		return s, false
	}
	for string(b) != "end"+string(rune(10)) {
		if o, b, ok = object(b); !ok {
			return s, false
		}
		s.Blobs[o.ID] = o.Data
	}
	return s, len(s.Blobs) == files
}
