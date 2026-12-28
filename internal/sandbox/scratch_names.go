package sandbox

import (
	"errors"
	"regexp"
	"strconv"
)

// The names, labels and roles of the disk /tmp objects of a tool container, of its verifier and of a project check, and
// the rule for the size of that /tmp. Nothing calls this file yet; the tool container's flags, its start and its
// removal use it in the packages that follow.

const (
	// LabelCheck marks the objects of a project check; its value is the check id.
	LabelCheck = "uw.check"

	// The role label values of the disk /tmp objects.
	RoleScratch         = "scratch"          // the tool container's /tmp volume
	RoleScratchGuard    = "scratch-guard"    // the guard of a tool container, of a verifier or of a check
	RoleVerifierScratch = "verifier-scratch" // the verifier's /tmp volume
	RoleCheckScratch    = "check-scratch"    // the /tmp volume of a project check
	RoleProjectCheck    = "project-check"    // the container of a project check
)

// ScratchVolume is the name of the /tmp volume of the attempt's tool container.
func ScratchVolume(attemptID string) string { return "uw-" + attemptID + "-tmp" }

// ScratchGuardContainer is the name of the guard of the attempt's tool container.
func ScratchGuardContainer(attemptID string) string { return "uw-" + attemptID + "-guard" }

// VerifierScratchVolume is the name of the /tmp volume of the attempt's verifier.
func VerifierScratchVolume(attemptID string) string { return "uw-" + attemptID + "-vtmp" }

// VerifierGuardContainer is the name of the guard of the attempt's verifier.
func VerifierGuardContainer(attemptID string) string { return "uw-" + attemptID + "-vguard" }

// CheckScratchVolume is the name of the /tmp volume of a project check.
func CheckScratchVolume(checkID string) string { return "uw-" + checkID + "-ctmp" }

// CheckContainer is the name of the container of a project check.
func CheckContainer(checkID string) string { return "uw-" + checkID + "-check" }

// CheckGuardContainer is the name of the guard of a project check.
func CheckGuardContainer(checkID string) string { return "uw-" + checkID + "-cguard" }

const (
	// MinScratchBytes and MaxScratchBytes bound the /tmp of one tool container: 1 GiB to 1 TiB.
	MinScratchBytes int64 = 1 << 30
	MaxScratchBytes int64 = 1024 << 30

	// DefaultScratchBytes is the /tmp of a tool container when nothing else is set: 8 GiB.
	DefaultScratchBytes int64 = 8 << 30

	// ScratchInodeLimit is the inode limit of one tool container: an installation constant, with no knob: at least 3 times
	// the largest peak measured and walkable in half the guard's walk budget.
	ScratchInodeLimit int64 = 100000

	// ScratchReserveBytes is the free space kept in front of the disk of Docker's volumes: the host bound's reserve.
	ScratchReserveBytes int64 = 4 << 30
)

var scratchForm = regexp.MustCompile("^[1-9][0-9]{0,5}[mg]$")

// CheckScratch parses the /tmp size of a tool container as the server's flag and the install record write it, <n>m or <n>g, and
// refuses what CheckScratchBytes refuses. An error never quotes the value.
func CheckScratch(raw string) (int64, error) {
	if !scratchForm.MatchString(raw) {
		return 0, errors.New("scratch size: <n>m or <n>g, whole MiB, 1g to 1024g")
	}
	n, _ := strconv.ParseInt(raw[:len(raw)-1], 10, 64)
	if raw[len(raw)-1] == 'g' {
		n <<= 10
	}
	n <<= 20
	return n, CheckScratchBytes(n)
}

// CheckScratchBytes refuses a /tmp size that is not a whole number of MiB from 1 GiB to 1 TiB.
func CheckScratchBytes(n int64) error {
	if n < MinScratchBytes || n > MaxScratchBytes || n%(1<<20) != 0 {
		return errors.New("scratch size: whole MiB, 1g to 1024g")
	}
	return nil
}

// ValidCheckID reports whether id may name the objects of a project check: the form of an attempt id.
func ValidCheckID(id string) bool { return attemptIDPattern.MatchString(id) }
