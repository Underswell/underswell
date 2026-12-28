// Package selfdigest reads the running binary's SHA-256: the engine's product identity, read from
// the binary itself and never from configuration, the environment or build flags.
package selfdigest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// Read is "sha256:" and the SHA-256 of the running executable's bytes. It opens the kernel's link
// to the process's own executable (/proc/self/exe on Linux, the reference host), which stays the
// running image when its pathname is replaced after the start: never the file now at
// os.Executable's path.
func Read() (string, error) { return readFile(runningExecutable) }

// runningExecutable is the process's own executable, resolved by the kernel.
const runningExecutable = "/proc/self/exe"

func readFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read the binary %s: %w", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("read the binary %s: %w", path, err)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
