package installcli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// LoadToolPins reads the recorded overlay of dir: empty when there is none; one that breaks a rule of the release policy is an error.
func LoadToolPins(dir string, policy []byte) (string, error) {
	raw, err := os.ReadFile(toolPinsPath(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := checkToolPins(policy, string(raw)); err != nil {
		return "", fmt.Errorf("the %s record breaks a rule: %w; underswell images pinned off removes it", toolPinsRecord, err)
	}
	return string(raw), nil
}

// SaveToolPins records the overlay text in dir, whole or not at all, after the release policy accepts it; empty text
// removes the record.
func SaveToolPins(dir string, policy []byte, text string) error {
	if text == "" {
		if err := os.Remove(toolPinsPath(dir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if _, err := checkToolPins(policy, text); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+toolPinsRecord+".tmp")
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil { // no secret: the application reads it through a bind mount
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil { // the umask of who runs the command may have taken the reading away
		return err
	}
	return os.Rename(tmp, toolPinsPath(dir))
}
