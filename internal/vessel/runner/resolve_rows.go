package runner

import (
	"errors"
	"fmt"
	"strings"
)

// windowsCensusRowsClear reduces the rows of one native Windows process census (PIDs and their
// owner SIDs, "" when the census has none) for the job SID target. It refuses an empty target and
// rows of unequal length as incomplete, a row owned by target as occupied, and a row without an
// owner SID unless it is the kernel's PID 0 (idle) or 4 (System).
func (r *Runner) windowsCensusRowsClear(target string, pids []uint32, sids []string) error {
	if target == "" {
		return errors.New("runner: the windows census has no job SID to look for")
	}
	if len(pids) != len(sids) {
		return errors.New("runner: the windows census rows are partial")
	}
	for i, pid := range pids {
		switch {
		case strings.EqualFold(sids[i], target):
			return fmt.Errorf("runner: the windows job SID %s is occupied by process %d", target, pid)
		case sids[i] == "" && pid != 0 && pid != 4:
			return fmt.Errorf("runner: the windows census has no owner SID for process %d; the census is incomplete", pid)
		}
	}
	return nil
}
