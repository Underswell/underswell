package engine

import (
	"slices"
	"time"
)

const causeNetwork = "network" // its proxy could not get through to the model for a while

// providerAddress is each runtime's model address, a line of its proxy image's allowlist.
var providerAddress = map[string]string{"claude": "api.anthropic.com:443", "codex": "chatgpt.com:443", "opencode": "opencode.ai:443",
	"copilot": "api.individual.githubcopilot.com:443"}

// ModelAddress is the address of a runtime's model, a line of its proxy image's allowlist.
func ModelAddress(runtime string) (string, bool) {
	address, ok := providerAddress[runtime]
	return address, ok
}

// refusedFor is the least span of the refusals: a CLI that dies while connecting leaves refusals of one moment.
const refusedFor = 2 * time.Second

// cutRules are the broken rules by which a runtime's watch tells a cut connection: claude's, codex's two and opencode's
// own. Every other rule is the model's or the CLI's doing.
var cutRules = []string{"api-error", "stream-error", "turn-failed"}

// providerUnreached: no rule broken but a cut one, no setup problem, and the proxy's last lines on the provider's address are its two
// network refusals, over refusedFor at least.
func (a *attempt) providerUnreached() bool {
	v := a.verdict.Violation
	if (v != nil && !slices.Contains(cutRules, v.Reason)) || (a.setup != nil && a.setup.Problem != "") {
		return false
	}
	var first, last time.Time
	for _, d := range a.decisions {
		switch {
		case d.Target != providerAddress[a.runtime().Name()]:
		case d.Decision != "deny" || (d.Reason != "dial-failed" && d.Reason != "resolve-failed"):
			first, last = time.Time{}, time.Time{} // it was reached, or refused for another reason
		case first.IsZero():
			first, last = d.Time, d.Time
		default:
			last = d.Time
		}
	}
	return last.Sub(first) >= refusedFor
}
