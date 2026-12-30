package api

import (
	"context"
	"regexp"

	"underswell/internal/storage"
)

// The inside door of the policy's decision: used by Bosun and by no route. A request from outside
// cannot say "policy": its route comes from its session or token.

var policyDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// PolicyApproval approves one exact candidate by the policy with that digest, in the account of the
// owner whose words started the work, and returns the stored decision's id. seen is the pair that it judged on.
type PolicyApproval func(ctx context.Context, accountID, taskID string, b Binding, digest string,
	seen storage.BosunSeen) (string, error)

// PolicyDoor is the door over c's checks and the one writer. Its errors are those of recordDecision.
func PolicyDoor(c *Console) PolicyApproval {
	return func(ctx context.Context, accountID, taskID string, b Binding, digest string,
		seen storage.BosunSeen) (string, error) {
		if accountID == "" || !policyDigest.MatchString(digest) {
			return "", &InvalidDecision{Reason: "a policy's decision has the owner's account and the policy's digest"}
		}
		d, err := c.h.writeDecision(ctx, taskID, DecisionRequest{Version: DecisionRequestVersion, Action: "approve", Binding: b},
			storage.Decision{AccountID: accountID, Via: storage.ViaPolicy, PolicyDigest: digest, Seen: &seen})
		return d.ID, err
	}
}
