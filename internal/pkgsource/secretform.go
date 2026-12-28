package pkgsource

import (
	"bytes"
	"errors"
	"io"
	"strings"
)

// maxSecret is the largest value; ReadSecret reads at most two bytes more.
const maxSecret = 4096

// fileHead is the first line of a credential file; the version names the form.
const fileHead = "underswell package-source credential 1"

var nl = string(rune(10))

// ReadSecret reads one value from stdin or a file (never argv: design 5.3): one trailing line feed is dropped, then
// the value must pass checkSecret. An error never holds the value.
func ReadSecret(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxSecret+2))
	if err != nil {
		return nil, errors.New("credential: the value could not be read")
	}
	b = bytes.TrimSuffix(b, []byte(nl))
	if err := checkSecret(b); err != nil {
		clear(b)
		return nil, err
	}
	return b, nil
}

// Encode is the file form of a checked credential: the head line, the revision line, the kind, the username of a basic
// credential, the value; one field per line, each line ending in a line feed.
func Encode(c Credential) ([]byte, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	if c.Kind == "none" {
		return nil, errors.New("credential: none has no file")
	}
	if c.Revision < 0 {
		return nil, errors.New("credential: the revision is negative")
	}
	lines := []string{fileHead, revisionLine(c.Revision), "kind " + c.Kind}
	if c.Kind == "basic" {
		lines = append(lines, "username "+c.Username)
	}
	return []byte(strings.Join(append(lines, "secret "+string(c.Secret)), nl) + nl), nil
}

// Decode reads the file form strictly: exactly the lines Encode writes, then Check. A file with no valid revision line
// is ErrRevisionHeader (secretrevision.go).
func Decode(b []byte) (Credential, error) {
	rev, b, err := splitRevision(b)
	if err != nil {
		return Credential{}, err
	}
	bad := errors.New("credential: the file is not in the credential form")
	lines := strings.Split(string(b), nl)
	if len(lines) < 4 || lines[0] != fileHead || lines[len(lines)-1] != "" {
		return Credential{}, bad
	}
	c := Credential{Kind: strings.TrimPrefix(lines[1], "kind "), Revision: rev}
	want := 4
	if c.Kind == "basic" {
		c.Username, want = strings.TrimPrefix(lines[2], "username "), 5
		if c.Username == lines[2] {
			return Credential{}, bad
		}
	}
	secret := lines[want-2]
	if len(lines) != want || c.Kind == lines[1] || !strings.HasPrefix(secret, "secret ") {
		return Credential{}, bad
	}
	c.Secret = []byte(strings.TrimPrefix(secret, "secret "))
	if err := c.Check(); err != nil || c.Kind == "none" {
		return Credential{}, bad
	}
	return c, nil
}
