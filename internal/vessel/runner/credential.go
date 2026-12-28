package runner

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// CredentialName is the credential's name in the unit's LoadCredentialEncrypted line.
const CredentialName = "runner-token"

var tokenRE = regexp.MustCompile("^[0-9a-f]{16}[.][A-Za-z0-9_-]{43}$")

// ReadToken reads the runner token from the service's credentials directory into memory. It is never
// printed, logged, put in argv, env or evidence.
func ReadToken(credDir string) (string, error) {
	if credDir == "" {
		return "", errors.New("runner: no CREDENTIALS_DIRECTORY; the unit must load the runner credential")
	}
	b, err := os.ReadFile(filepath.Join(credDir, CredentialName))
	if err != nil {
		return "", errors.New("runner: the runner credential is not readable")
	}
	if !tokenRE.Match(b) {
		return "", errors.New("runner: the runner credential is not a runner token")
	}
	return string(b), nil
}
