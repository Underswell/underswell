package installcli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"underswell/internal/sandbox"
)

// approvedProfiles is the approved profile image set of this build (internal/sandbox).
var approvedProfiles = sandbox.ApprovedProfileImages

// profileNames are the approved profiles, in order.
func profileNames() []string { return slices.Sorted(maps.Keys(approvedProfiles())) }

// profileImage is the approved image of a profile, or why there is none.
func profileImage(name string) (sandbox.ProfileImage, error) {
	if p, ok := approvedProfiles()[name]; ok {
		return p, nil
	}
	names := strings.Join(profileNames(), " ")
	if names == "" {
		names = "none yet"
	}
	return sandbox.ProfileImage{}, fmt.Errorf("this build has no approved image for the profile %q (approved: %s)", name, names)
}
