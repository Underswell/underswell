package installcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// recordName is the registration record in the state directory. It holds no secret.
const recordName = "project.json"

// LoadRegistration reads the record of dir. No record is (zero, false, nil); a record with an
// unknown key, trailing data or a value Check refuses is an error.
func LoadRegistration(dir string) (Registration, bool, error) {
	raw, err := os.ReadFile(filepath.Join(dir, recordName))
	if errors.Is(err, fs.ErrNotExist) {
		return Registration{}, false, nil
	}
	if err != nil {
		return Registration{}, false, err
	}
	var r Registration
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Registration{}, false, fmt.Errorf("the registration record: %w", err)
	}
	if dec.More() {
		return Registration{}, false, errors.New("the registration record: data after the object")
	}
	if err := r.Check(); err != nil {
		return Registration{}, false, fmt.Errorf("the registration record: %w", err)
	}
	return r, true, nil
}

// SaveRegistration writes the record of dir, whole or not at all. The same record again changes
// nothing; another one is refused, never replaced.
func SaveRegistration(dir string, r Registration) error {
	if err := r.Check(); err != nil {
		return err
	}
	old, found, err := LoadRegistration(dir)
	if err != nil {
		return err
	}
	if found {
		if old == r {
			return nil
		}
		return typedRefusal("other_project", fmt.Errorf("the project %s is already registered; this build keeps one project", old.Name))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+recordName+".tmp")
	if err := os.WriteFile(tmp, append(raw, newline...), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, recordName))
}
