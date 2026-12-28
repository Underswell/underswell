package record

import "time"

// Quarantine moves the record and each extra path (a sealed result, an execution directory) into
// state/quarantine/<time>/ and returns that directory. Nothing is deleted or sent elsewhere.
func (s *Store) Quarantine(now time.Time, extra ...string) (string, error) {
	return s.quarantineWith(now, extra, quarantineMove, quarantineFinish)
}
