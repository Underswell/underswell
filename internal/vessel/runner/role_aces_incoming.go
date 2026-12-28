package runner

import (
	"slices"
	"strings"
)

// incomingClass classifies the listing of the incoming directory: only the service entry (closed) or the
// job grant first and the service entry second (open).
func (a roleACEs) incomingClass(listing string) workspaceACL {
	lines := slices.Collect(strings.Lines(listing))
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "drwx------+ ") || !strings.HasSuffix(lines[0], listingEOL) {
		return workspaceACLUnexpected
	}
	switch {
	case len(lines) == 2 && lines[1] == " 0: "+a.service+listingEOL:
		return workspaceACLClosed
	case len(lines) == 3 && lines[1] == " 0: "+a.grant+listingEOL && lines[2] == " 1: "+a.service+listingEOL:
		return workspaceACLOpen
	}
	return workspaceACLUnexpected
}

// collectionOnly reports whether the listing of a job stage holds only the service entry, inherited.
func (a roleACEs) collectionOnly(listing string) bool {
	ace := strings.Replace(a.service, " allow ", " inherited allow ", 1)
	lines := slices.Collect(strings.Lines(listing))
	return len(lines) == 2 && strings.HasPrefix(lines[0], "drwx------+ ") &&
		strings.HasSuffix(lines[0], listingEOL) && lines[1] == " 0: "+ace+listingEOL
}
