package record

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// quarantineWith refuses nil callbacks before touching anything, then moves the
// record and each extra path into the quarantine directory with move, and
// completes with finish(dir, s.Dir). A missing source is tolerated; every other
// move error and the finish result are returned unchanged.
func (s *Store) quarantineWith(now time.Time, extra []string, move, finish func(string, string) error) (string, error) {
	if move == nil || finish == nil {
		return "", errors.New("record: quarantine callbacks missing")
	}
	dir := filepath.Join(s.Dir, "quarantine", now.UTC().Format("20060102T150405.000000000Z"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for _, p := range append([]string{filepath.Join(s.Dir, "active.json")}, extra...) {
		err := move(p, filepath.Join(dir, filepath.Base(p)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return dir, err
		}
	}
	return dir, finish(dir, s.Dir)
}
