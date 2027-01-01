package server

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/models"
	"underswell/internal/product"
	"underswell/internal/startcheck"
	"underswell/internal/storage"
)

// The server starts only when the current model assignment fits the unit: no revision stored, or an
// entry for every key of the product set on a runtime of this release (the unit's or its extra
// one). Extra entries are allowed (a smaller set runs on the same assignment).

// currentAssignments is the one read the start check makes.
type currentAssignments interface {
	CurrentAssignment(ctx context.Context) (storage.StoredAssignment, error)
}

// startRuntimes are the runtimes a stored entry may name at a start: those served and, when it is told who
// has signed in, those nobody has: a task of such an entry fails and says so, and the server starts. So the
// first sign-in of another provider leaves no server that cannot start.
func startRuntimes(served, signedIn []string) []string {
	if signedIn == nil {
		return served
	}
	out := slices.Clone(served)
	for _, name := range []string{"claude", "codex", "opencode", "copilot"} {
		if !slices.Contains(signedIn, name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// checkStartAssignment refuses a start whose keys are not checked, whose read fails, whose current
// revision lacks a key (naming every missing one) or holds an entry of a runtime outside runtimes.
// Every refusal begins with startcheck.AssignmentRefusal, which the host command's upgrade health
// looks for in the log.
func checkStartAssignment(ctx context.Context, reads currentAssignments, keys []models.Key, runtimes ...string) error {
	if err := product.CheckKeys(keys); err != nil {
		return fmt.Errorf("%s keys: %w", startcheck.AssignmentRefusal, err)
	}
	cur, err := reads.CurrentAssignment(ctx)
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", startcheck.AssignmentRefusal, err)
	}
	if cur.ID == 0 {
		return nil
	}
	have := map[models.Key]bool{}
	for _, e := range cur.Entries {
		if !slices.Contains(runtimes, e.Runtime) {
			return fmt.Errorf("%s revision %d has an entry %s/%s for runtime %s, not a runtime of this release (%s)", startcheck.AssignmentRefusal, cur.ID, e.Product, e.Role, e.Runtime, strings.Join(runtimes, ", "))
		}
		have[models.Key{Product: e.Product, Role: e.Role}] = true
	}
	var missing []string
	for _, k := range keys {
		if !have[k] {
			missing = append(missing, k.Product+"/"+k.Role)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s revision %d has no entry for %s", startcheck.AssignmentRefusal, cur.ID, strings.Join(missing, ", "))
	}
	return nil
}
