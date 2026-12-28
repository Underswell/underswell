package planner

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"underswell/internal/plan"
)

// checkAfter is the plan-check gate's rule for after (lanes delivery A): each after names another plan under plans/
// and an entry of it, and no entry waits for itself through waits_for and after. A target must be on the target
// already, so a plan depends only on plans planned before it.
func checkAfter(plans map[string]map[string][]byte) []string {
	decoded := map[string]plan.Plan{}
	for id, dir := range plans {
		if p, err := plan.Decode(dir["plan.json"]); err == nil {
			decoded[id] = p
		}
	}
	next := map[string][]string{}
	var refusals []string
	for _, id := range slices.Sorted(maps.Keys(decoded)) {
		for _, e := range decoded[id].Entries {
			node := id + "/" + e.Label
			if e.WaitsFor != "" {
				next[node] = append(next[node], id+"/"+e.WaitsFor)
			}
			for _, ref := range e.After {
				target, label, _ := strings.Cut(ref, "/")
				t, ok := decoded[target]
				switch {
				case target == id:
					refusals = append(refusals, fmt.Sprintf("plans/%s: entry %q: after %q names its own plan; use waits_for", id, e.Label, ref))
				case !ok:
					refusals = append(refusals, fmt.Sprintf("plans/%s: entry %q: after %q: no plan %s under plans/", id, e.Label, ref, target))
				case !slices.ContainsFunc(t.Entries, func(x plan.Entry) bool { return x.Label == label }):
					refusals = append(refusals, fmt.Sprintf("plans/%s: entry %q: after %q: plan %s has no entry %s", id, e.Label, ref, target, label))
				default:
					next[node] = append(next[node], ref)
				}
			}
		}
	}
	state := map[string]int{} // 1 on the walk, 2 done
	var cycle func(node string) bool
	cycle = func(node string) bool {
		if state[node] != 0 {
			return state[node] == 1
		}
		state[node] = 1
		for _, n := range next[node] {
			if cycle(n) {
				return true
			}
		}
		state[node] = 2
		return false
	}
	for _, node := range slices.Sorted(maps.Keys(next)) {
		if cycle(node) {
			return append(refusals, "after and waits_for form a cycle through "+node)
		}
	}
	return refusals
}
