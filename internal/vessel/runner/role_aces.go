package runner

import (
	"strings"

	"underswell/internal/vessel/executor"
)

// The rights of the three ACL entries of a runner role; the account of each entry comes from the role.
const (
	searchRights  = " allow search"
	grantRights   = " allow search,add_subdirectory"
	serviceRights = " allow list,add_file,search,add_subdirectory,delete_child,readattr,readextattr," +
		"readsecurity,file_inherit,directory_inherit"
)

// roleACEs are the entries of one runner role: the job user's search grant on a workspace or on the setup
// directory, its grant on the incoming directory, and the service user's collection entry that must survive.
type roleACEs struct{ search, grant, service string }

// aces names the entries of the configured role, or refuses an unknown role.
func (r *Runner) aces() (roleACEs, error) {
	pair, err := executor.PairForRole(r.Cfg.Role)
	if err != nil {
		return roleACEs{}, err
	}
	return roleACEs{"user:" + pair.Job + searchRights, "user:" + pair.Job + grantRights,
		"user:" + pair.Service + serviceRights}, nil
}

// workspaceClass classifies the listing of a workspace or setup directory: closed with no ACL, open with
// only the search grant, or anything else.
func (a roleACEs) workspaceClass(listing string) workspaceACL {
	n, header, entry := 0, "", ""
	for line := range strings.Lines(listing) {
		switch n {
		case 0:
			header = line
		case 1:
			entry = line
		}
		n++
	}
	switch {
	case !strings.HasSuffix(header, listingEOL):
		return workspaceACLUnexpected
	case n == 1 && strings.HasPrefix(header, "drwx------ "):
		return workspaceACLClosed
	case n == 2 && strings.HasPrefix(header, "drwx------+ ") && entry == " 0: "+a.search+listingEOL:
		return workspaceACLOpen
	}
	return workspaceACLUnexpected
}
