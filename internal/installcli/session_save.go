package installcli

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// SaveSession writes the record of s.Provider in dir, whole or not at all, over an older one:
// only the last check counts.
func SaveSession(dir string, s Session) error { return saveSession(dir, s, 0) }

// saveSession writes the record of s.Provider's slot (0 or 1 is slot 1; lanes B).
func saveSession(dir string, s Session, slot int) error {
	if err := s.Check(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(recordOf(s), "", "  ")
	if err != nil {
		return err
	}
	file := sessionFile(dir, loginRecord(s.Provider, slot))
	tmp := filepath.Join(dir, "."+filepath.Base(file)+".tmp")
	if err := os.WriteFile(tmp, append(raw, newline...), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// recordOf is s as the file holds it: the proxy image only when the record has one, so a claude or
// codex record keeps the bytes an older command wrote and one that rolls back still decodes it.
func recordOf(s Session) any {
	if s.Proxy != "" {
		return s
	}
	return struct {
		Provider, Image, Checked string
		Usable                   bool
	}{s.Provider, s.Image, s.Checked, s.Usable}
}
