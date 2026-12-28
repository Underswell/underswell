//go:build !e2e

package server

import (
	"strings"

	"underswell/internal/sandbox"
)

// The throwaway prefix names only the end-to-end suite's volumes, which the cleanup tool may
// remove; a served project never carries it, so the production build refuses it. Only the e2e build
// accepts it (volume_policy_e2e.go); internal/guards checks that its accepting code is not in the
// production binary.

const projectVolumeRefusal = "--project-volume must not use the throwaway project prefix"

// projectVolumeAllowed says whether the production build serves project volume v.
func projectVolumeAllowed(v string) bool {
	return !strings.HasPrefix(v, "uw-project-"+sandbox.ThrowawayProjectPrefix)
}
