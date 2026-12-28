package planner

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

var ledgerLine = regexp.MustCompile("^- L[0-9]+[.] ([0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]+)-")

// CheckFiles is the Planner's check on a project's files by path: every plan under plans/, with the owner paths of
// products/owner-paths.txt (plans/ when the project has none, item 3) and the recorded decisions of the project's
// ledger files. It needs no go.mod: it reads no language's files.
func CheckFiles(files map[string][]byte) []string {
	return CheckFilesAt(files, "", nil)
}

// CheckFilesAt is CheckFiles with the task's base commit and its tree: a plan whose plan.json is not in tree is new
// in the task and gets CheckAt; a plan already there keeps Check, as its base is its own.
func CheckFilesAt(files map[string][]byte, commit string, tree map[string]string, open ...bool) []string {
	ownerPaths, decisions := []string{"plans/"}, []string{}
	if raw, ok := files["products/owner-paths.txt"]; ok {
		ownerPaths = nil
		for line := range strings.Lines(string(raw)) {
			if f := strings.Fields(line); len(f) != 0 && !strings.HasPrefix(line, "#") {
				ownerPaths = append(ownerPaths, f[0])
			}
		}
	}
	plans := map[string]map[string][]byte{}
	var refusals []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		rest, isPlan := strings.CutPrefix(name, "plans/")
		if strings.HasPrefix(name, "docs/decisions/ledger-") && strings.HasSuffix(name, ".md") {
			for line := range strings.Lines(string(files[name])) {
				if m := ledgerLine.FindStringSubmatch(line); m != nil {
					decisions = append(decisions, m[1])
				}
			}
		} else if id, rel, ok := strings.Cut(rest, "/"); isPlan && !ok {
			refusals = append(refusals, name+": not in a plan directory")
		} else if isPlan {
			if plans[id] == nil {
				plans[id] = map[string][]byte{}
			}
			plans[id][rel] = files[name]
		}
	}
	for _, id := range slices.Sorted(maps.Keys(plans)) {
		if !inputPlanForm.MatchString(id) {
			refusals = append(refusals, "plans/"+id+": invalid plan id")
			continue
		}
		at := tree
		if _, old := tree["plans/"+id+"/plan.json"]; old {
			at = nil
		}
		for _, r := range CheckAt(plans[id], ownerPaths, decisions, commit, at, open...) {
			refusals = append(refusals, "plans/"+id+": "+r)
		}
	}
	return append(refusals, checkAfter(plans)...)
}
