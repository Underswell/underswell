package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrCorrupt is a record that cannot be read: the runner refuses to start and never becomes idle.
var ErrCorrupt = errors.New("record: the slot record is unreadable or corrupt")

// Read is Load without the lock, for status.
func Read(dir string) (State, bool, error) {
	b, err := os.ReadFile(filepath.Join(dir, "active.json"))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	var st State
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&st); err != nil || d.More() || !Known(st.Phase) || st.ConnID == "" {
		return State{}, false, fmt.Errorf("%w: %s", ErrCorrupt, filepath.Join(dir, "active.json"))
	}
	return st, true, nil
}
