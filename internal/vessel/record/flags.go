package record

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SetDrain writes state/drain: the loop stops claiming (section 2.12).
func SetDrain(dir string) error { return WriteAtomic(dir, "drain", []byte("drain"), 0o600) }

// Draining reports whether state/drain exists.
func Draining(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "drain"))
	return err == nil
}

// ClearDrain removes state/drain; the runner does it at its own start. It reports whether it was set.
func ClearDrain(dir string) (bool, error) {
	err := os.Remove(filepath.Join(dir, "drain"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// SetContactLost records since when the server is unreachable; the zero time clears it.
func SetContactLost(dir string, since time.Time) error {
	if since.IsZero() {
		err := os.Remove(filepath.Join(dir, "contact"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return WriteAtomic(dir, "contact", []byte(since.UTC().Format(time.RFC3339)), 0o600)
}

// ContactLost reads the time written by SetContactLost, or the zero time.
func ContactLost(dir string) time.Time {
	b, err := os.ReadFile(filepath.Join(dir, "contact"))
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	return t
}
