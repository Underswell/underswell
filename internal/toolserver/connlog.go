package toolserver

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// The lines the server writes for each connection it sees. They are constants so that the
// writer and ParseConnections cannot drift apart (a test writes and reads them back).
const (
	logAccepted   = "connection peer uid=%d gid=%d"
	logNotAllowed = "DENIED peer uid=%d gid=%d, expected uid=%d gid=%d"
	logSecond     = "DENIED second connection from peer uid=%d gid=%d while one is open"
	logNoCreds    = "DENIED peer credentials unreadable"
)

// Connection is one connection the tool server saw: accepted, or refused with a reason.
// UID and GID are -1 when the peer's credentials could not be read.
type Connection struct {
	Decision string `json:"decision"` // accepted | refused
	Reason   string `json:"reason,omitempty"`
	UID      int    `json:"uid"`
	GID      int    `json:"gid"`
}

// ParseConnections reads the server's log and returns its connections in order. Lines that
// are not about a connection (the listening line, a refused request) are not connections.
// A read failure returns the connections seen before it and the error.
func ParseConnections(r io.Reader) ([]Connection, error) {
	var out []Connection
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		var uid, gid, wantUID, wantGID int
		switch {
		case scanned(line, logAccepted, &uid, &gid):
			out = append(out, Connection{Decision: "accepted", UID: uid, GID: gid})
		case scanned(line, logNotAllowed, &uid, &gid, &wantUID, &wantGID):
			out = append(out, Connection{Decision: "refused", Reason: "peer not authorized", UID: uid, GID: gid})
		case scanned(line, logSecond, &uid, &gid):
			out = append(out, Connection{Decision: "refused", Reason: "second connection while one is open", UID: uid, GID: gid})
		case strings.HasPrefix(line, logNoCreds):
			out = append(out, Connection{Decision: "refused", Reason: "peer credentials unreadable", UID: -1, GID: -1})
		}
	}
	return out, sc.Err()
}

// scanned reports whether the whole line is the format with its numbers filled in.
func scanned(line, format string, dst ...any) bool {
	n, err := fmt.Sscanf(line, format, dst...)
	return err == nil && n == len(dst)
}
