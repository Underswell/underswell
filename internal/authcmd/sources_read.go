package authcmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"underswell/internal/pkgsource"
)

// readValue reads a credential's value from stdin or its file; none has no value.
func readValue(f sourceFlags, stdin io.Reader) ([]byte, error) {
	switch {
	case f.secretStdin:
		return pkgsource.ReadSecret(stdin)
	case f.secretFile == "":
		return nil, nil
	}
	file, err := os.Open(f.secretFile)
	if err != nil {
		return nil, errors.New("the secret file could not be opened")
	}
	defer file.Close()
	return pkgsource.ReadSecret(file)
}

// readSmall reads a file of at most limit bytes.
func readSmall(path string, limit int64, what string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New(what + " could not be opened")
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(b)) > limit {
		return "", fmt.Errorf("%s could not be read, or holds more than %d bytes", what, limit)
	}
	return string(b), nil
}

// printSource is one line of a source: its definition and the kind of its credential, never a value.
func printSource(w io.Writer, s pkgsource.Stored) {
	cred := s.Credential
	if !s.CredentialSetAt.IsZero() {
		cred += " set " + s.CredentialSetAt.UTC().Format(time.RFC3339)
	}
	fmt.Fprintf(w, "%s %s kind %s mode %s url %s enabled %t revision %d credential %s%s", s.ID, s.Name, s.Kind, s.Mode, s.URL,
		s.Enabled, s.Revision, cred, nl)
}
