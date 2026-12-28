package machines

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

// FileName is the file of the records in Dir.
const FileName = "machines.json"

// List are the records, in the order they were added. No file yet is none; no folder is ErrNoVolume.
func (s *Store) List() ([]Machine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Store) read() ([]Machine, error) {
	if info, err := os.Stat(s.Dir); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return nil, ErrNoVolume
	} else if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return []Machine{}, nil
	} else if err != nil {
		return nil, err
	}
	list := []Machine{}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// write replaces the file whole: a new file, synced, renamed over the old one, and the folder synced. A request
// that has ended by the rename publishes nothing; after the rename the new file is there, so nothing fails.
func (s *Store) write(ctx context.Context, list []Machine) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Dir, FileName+".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // nothing after a rename
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rename := s.rename
	if rename == nil {
		rename = os.Rename
	}
	if err := rename(f.Name(), filepath.Join(s.Dir, FileName)); err != nil {
		return err
	}
	dir, err := os.Open(s.Dir)
	if err == nil {
		err = errors.Join(dir.Sync(), dir.Close())
	}
	if err != nil {
		slog.Warn("machines: the change is saved, its folder was not synced", "error", err.Error())
	}
	return nil
}
