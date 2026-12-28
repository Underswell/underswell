package executor

import (
	"errors"
	"fmt"
	"os"
)

var readSystemAccountProcesses = func() (acquired int, rows []accountProcess, err error) {
	return 0, nil, errors.New("system account process query is only supported on Darwin")
}

// SystemAccountQuiescent reports whether a complete OS process table has no
// processes with the given UID. A failed or incomplete read returns an error.
func (j Job) SystemAccountQuiescent(uid uint32) (idle bool, matches int, err error) {
	acquired, rows, err := readSystemAccountProcesses()
	if err != nil {
		return j.AccountQuiescent(uid, func() ([]accountProcess, bool, error) {
			return rows, false, err
		})
	}
	return j.judgeSystemAccounts(uid, os.Getpid(), acquired, rows)
}

func (j Job) judgeSystemAccounts(uid uint32, caller, acquired int, rows []accountProcess) (idle bool, matches int, err error) {
	if len(rows) != acquired {
		err = fmt.Errorf("incomplete process table: acquired %d rows, normalized %d", acquired, len(rows))
	} else {
		var initSeen, callerSeen bool
		for _, row := range rows {
			initSeen = initSeen || row.PID == 1
			callerSeen = callerSeen || row.PID == caller
		}
		if !initSeen || !callerSeen || caller <= 1 {
			err = fmt.Errorf("incomplete process table: expected PID 1 and caller PID %d as separate rows", caller)
		}
	}
	return j.AccountQuiescent(uid, func() ([]accountProcess, bool, error) {
		return rows, err == nil, err
	})
}
