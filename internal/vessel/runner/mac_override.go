package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"time"
)

// overrideDir holds the launchd override databases, disabled.<uid>.plist.
const overrideDir = "/private/var/db/com.apple.xpc.launchd"

// macClaimMargin is the least claim margin of a Mac runner: two hours.
const macClaimMargin = 2 * time.Hour

// overrideCheck compares the SHA-256 of the job account's launchd override database to the install record.
// A recorded "not available" skips the comparison; a pinned digest that is unreadable or different fails.
// Without a resolved job account, or with one that resolved to root, the line fails and reads nothing: it has no file to judge.
func (r *Runner) overrideCheck(h MacHost, job uint32, resolved bool) Check {
	const name = "launchd override record"
	if !resolved {
		return Check{name, "the job account is not resolved", false}
	}
	if job == 0 {
		return Check{name, "the job account resolved to root (UID 0): it is not usable", false}
	}
	if r.Cfg.OverrideUnavailable != "" {
		return Check{name, "not available: " + r.Cfg.OverrideUnavailable, true}
	}
	b, err := h.readFile(filepath.Join(overrideDir, fmt.Sprintf("disabled.%d.plist", job)))
	sum := sha256.Sum256(b)
	return Check{name, "pinned digest", err == nil && hex.EncodeToString(sum[:]) == r.Cfg.OverrideSHA256}
}

// credentialMargin requires a claim margin of two hours at least and a token that outlasts it.
// The margin is compared in whole seconds first: a count too large for a Duration (about 292 years) would
// wrap when multiplied to nanoseconds and could look shorter than the token's life; such a margin fails.
func (r *Runner) credentialMargin(expiry time.Time) Check {
	secs, left := int64(r.Cfg.ExpiryMarginSeconds), expiry.Sub(r.Now())
	shown, ok := fmt.Sprintf("%d s", secs), false
	if limit := int64(math.MaxInt64 / int64(time.Second)); secs <= limit && secs >= -limit {
		margin := time.Duration(secs) * time.Second
		shown, ok = margin.String(), margin >= macClaimMargin && left > margin
	}
	return Check{"credential margin", fmt.Sprintf("token expires in %s, claim margin %s", left.Round(time.Second), shown), ok}
}
