package plan

import (
	"fmt"
	"regexp"
)

// Lanes, delivery A: a plan may name its lane, and an entry may name entries of other plans that must land before it is
// created. Both are optional, so a plan without them reads as before. Field names match the JSON keys "lane" and
// "after" without letter case, as for every field of the format.
const MaxAfter = 4

var (
	laneForm  = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,31}$")
	afterForm = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,31}/[A-Za-z0-9-]{1,32}$")
)

// laneRefusals checks the forms of the plan's lane and of each entry's after list. Whether each named entry
// exists is the Planner's plan-check gate, which reads every plan of the target.
func laneRefusals(p Plan) []string {
	var refusals []string
	if p.Lane != "" && !laneForm.MatchString(p.Lane) {
		refusals = append(refusals, fmt.Sprintf("invalid lane %q", p.Lane))
	}
	for _, e := range p.Entries {
		if len(e.After) > MaxAfter {
			refusals = append(refusals, fmt.Sprintf("entry %q: after names %d entries; at most %d", e.Label, len(e.After), MaxAfter))
		}
		seen := map[string]bool{}
		for _, ref := range e.After {
			if !afterForm.MatchString(ref) {
				refusals = append(refusals, fmt.Sprintf("entry %q: invalid after %q; want <plan>/<label>", e.Label, ref))
			}
			if seen[ref] {
				refusals = append(refusals, fmt.Sprintf("entry %q: after %q is named twice", e.Label, ref))
			}
			seen[ref] = true
		}
	}
	return refusals
}
