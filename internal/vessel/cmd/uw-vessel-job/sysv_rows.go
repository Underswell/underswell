package main

import (
	"fmt"
	"strconv"
	"strings"
)

// sysvLF is the line break of the ipcs listing.
const sysvLF = string(rune(10))

// sysvHeader is the leading columns of every section header of the ipcs listing.
var sysvHeader = []string{"T", "ID", "KEY", "MODE", "OWNER", "GROUP", "CREATOR", "CGROUP"}

// sysvSections are the three sections of the ipcs listing the census relies on. A listing that lacks
// one of them is incomplete, so it cannot say that nothing remains.
var sysvSections = []string{"Message Queues:", "Shared Memory:", "Semaphores:"}

// sysvKinds is the one object kind each section lists: a row of another kind is not attributable.
var sysvKinds = map[string]byte{"Message Queues:": 'q', "Shared Memory:": 'm', "Semaphores:": 's'}

// A System V object as the macOS ipcs listing names it: kind m (shared memory), s (semaphore set)
// or q (message queue), and its numeric ID.
type sysvObject struct {
	kind byte
	id   int
}

// sysvRow is one listed object with the two accounts that can hold it, the owner and the creator,
// as the listing prints them (a name, or the number when the UID has no name).
type sysvRow struct {
	object  sysvObject
	owner   string
	creator string
}

func sysvTitle(line string) bool {
	switch strings.TrimSpace(line) {
	case "Message Queues:", "Shared Memory:", "Semaphores:":
		return true
	}
	return strings.HasPrefix(line, "IPC status from ")
}

func parseSysvRow(fields []string) (sysvRow, error) {
	if len(fields) < len(sysvHeader) {
		return sysvRow{}, fmt.Errorf("a row has %d columns, need at least %d", len(fields), len(sysvHeader))
	}
	if len(fields[0]) != 1 || !strings.Contains("msq", fields[0]) {
		return sysvRow{}, fmt.Errorf("unknown object kind %q", fields[0])
	}
	id, err := strconv.Atoi(fields[1])
	if err != nil || id < 0 || fields[1] != strconv.Itoa(id) {
		return sysvRow{}, fmt.Errorf("object ID %q is not a plain number", fields[1])
	}
	if !strings.HasPrefix(fields[2], "0x") || len(fields[3]) != 11 {
		return sysvRow{}, fmt.Errorf("key %q or mode %q is not in the listing's form", fields[2], fields[3])
	}
	return sysvRow{object: sysvObject{kind: fields[0][0], id: id}, owner: fields[4], creator: fields[6]}, nil
}
