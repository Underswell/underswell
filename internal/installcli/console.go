package installcli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// consoleRecord is the build of the console v2 bundle the installation serves at /app/, no secret. No record:
// the server serves its embedded page and console v1.
const consoleRecord = "console"

var consolePattern = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// consolePlace is the placed copy of the bundle whose build is digest, under the data directory.
func consolePlace(dataDir, digest string) string {
	return filepath.Join(dataDir, "console", strings.TrimPrefix(digest, "sha256:"))
}

// LoadConsole reads the record of stateDir: the build and its placed copy, empty when there is none. A record whose
// copy is gone is an error.
func LoadConsole(stateDir, dataDir string) (string, string, error) {
	digest, err := loadWord(stateDir, consoleRecord, consolePattern)
	if err != nil || digest == "" {
		return "", "", err
	}
	dir := consolePlace(dataDir, digest)
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return "", "", fmt.Errorf("the console bundle %s is not placed in %s; underswell console DIR %s places it, underswell console default drops it", digest, dir, digest)
	}
	return digest, dir, nil
}
