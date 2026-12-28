package main

import (
	"os"
	"os/user"
	"runtime"
	"strconv"
)

// sysvAccounts are the two installed job accounts: the general runner's and the verify runner's.
// The verbs sweep and census accept either on every platform; the other verbs accept either on
// macOS only (jobAccountFor), where the run verb takes USER and LOGNAME from the account it runs as.
var sysvAccounts = []string{"uwjob", "uwverify"}

// lookupJobAccount and processIDs are the account database and the process's real and effective
// UIDs; a check replaces them.
var lookupJobAccount = user.Lookup

var processIDs = func() (realID, effectiveID int) { return os.Getuid(), os.Geteuid() }

// ownJobAccount names the installed job account this process runs as: both its real and effective
// UID must be the non-root UID of one of the two accounts.
func ownJobAccount() (name string, uid uint32, ok bool) {
	realID, effectiveID := processIDs()
	for _, candidate := range sysvAccounts {
		account, err := lookupJobAccount(candidate)
		if err != nil {
			continue
		}
		number, err := strconv.ParseUint(account.Uid, 10, 32)
		if err == nil && number != 0 && number == uint64(realID) && number == uint64(effectiveID) {
			return candidate, uint32(number), true
		}
	}
	return "", 0, false
}

// hostOS is the platform the helper runs on; a check replaces it.
var hostOS = runtime.GOOS

const (
	refusedNoJobAccount = "uw-vessel-job requires both UIDs to match an installed non-root job account"
	refusedNotUwjob     = "uw-vessel-job requires both UIDs to match the installed non-root uwjob account"
)

// jobAccountFor names the installed job account the helper runs as for the verb of cmd, or says why
// it may not run. The verbs sweep and census accept either installed account everywhere. The other
// verbs (run, reap, pins) accept either on macOS, where the step is confined and the account names
// USER and LOGNAME; on every other platform they accept uwjob only, as they did before.
func jobAccountFor(cmd command) (account, refusal string) {
	onlyUwjob := cmd.sysv == "" && hostOS != "darwin"
	name, _, ok := ownJobAccount()
	switch {
	case !ok && onlyUwjob:
		return "", refusedNotUwjob
	case !ok:
		return "", refusedNoJobAccount
	case onlyUwjob && name != "uwjob":
		return "", refusedNotUwjob
	}
	return name, ""
}
