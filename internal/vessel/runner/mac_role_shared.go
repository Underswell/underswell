package runner

import (
	"fmt"
	"slices"

	"underswell/internal/vessel/executor"
)

// otherRole is the role whose accounts must not share a UID with this role's: the helper picks the job account of a
// process by its UID alone, so a UID that two roles share would run a step of one role as the account of the other.
func otherRole(role string) string {
	if role == executor.RoleVerify {
		return ""
	}
	return executor.RoleVerify
}

// accountText says what the lookup of one account answered: its UID, that it is not installed, or why the lookup failed.
// An account that did not resolve never shows a UID.
func accountText(name string, uid uint32, found bool, err error) string {
	switch {
	case err != nil:
		return name + " lookup failed: " + err.Error()
	case !found:
		return name + " is not installed"
	}
	return fmt.Sprintf("%s uid %d", name, uid)
}

// sharedAccounts judges the accounts of the other role against own, the UIDs that resolved for this role's service and
// job accounts (never a placeholder). It answers one phrase for EVERY installed account that has one of those UIDs and for
// every account whose lookup is indeterminate (the database could not say whether it exists); an account the database
// confirms absent is not judged.
func (h MacHost) sharedAccounts(role string, own []uint32) []string {
	other, _ := executor.PairForRole(otherRole(role))
	var out []string
	for _, name := range []string{other.Service, other.Job} {
		uid, found, err := h.account(name)
		switch {
		case err != nil:
			out = append(out, accountText(name, uid, found, err))
		case found && slices.Contains(own, uid):
			out = append(out, name+" has the same UID")
		}
	}
	return out
}
