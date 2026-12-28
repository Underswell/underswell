package pkgsource

import (
	"errors"
	"strconv"
	"strings"
)

// ErrRevisionHeader: the credential file carries no valid revision line, which is how a file written before the
// revision was kept looks.
var ErrRevisionHeader = errors.New("credential: the file carries no valid revision line")

// revisionLine is the second line of a credential file: the revision of the source that the file is written for.
func revisionLine(n int64) string { return "revision " + strconv.FormatInt(n, 10) }

// splitRevision takes the revision line off a credential file and gives the revision and the file without it, which is
// the form the rest of Decode reads. A file that begins with the head line and has no canonical revision line next is
// ErrRevisionHeader; one that does not begin with the head line is left as it is for Decode to refuse.
func splitRevision(b []byte) (int64, []byte, error) {
	lines := strings.SplitN(string(b), nl, 3)
	if len(lines) < 2 || lines[0] != fileHead {
		return 0, b, nil
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(lines[1], "revision "), 10, 64)
	if err != nil || n < 0 || lines[1] != revisionLine(n) {
		return 0, nil, ErrRevisionHeader
	}
	rest := fileHead + nl
	if len(lines) == 3 {
		rest += lines[2]
	}
	return n, []byte(rest), nil
}
