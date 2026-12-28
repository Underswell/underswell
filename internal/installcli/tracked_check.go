package installcli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// namedAtMost is how many refused entries one refusal names; the others are counted.
const namedAtMost = 10

// checkTracked refuses a commit of the folder that tracks an entry the door does not take, naming each
// entry and why. It changes nothing.
func checkTracked(ctx context.Context, r Runner, folder, commit string, open bool) error {
	res, err := must(ctx, r, "list the entries tracked at "+commit, lsTree(folder, commit))
	if err != nil {
		return typedRefusal("tracked_check", err)
	}
	var named []string
	count := 0
	for _, rec := range strings.Split(res.Stdout, string(rune(0))) {
		if path, why := refusal(rec, open); rec != "" && why != "" {
			count++
			if count <= namedAtMost {
				named = append(named, strconv.Quote(path)+" is "+why)
			}
		}
	}
	if count == 0 {
		return nil
	}
	if count > namedAtMost {
		named = append(named, fmt.Sprintf("and %d more", count-namedAtMost))
	}
	return typedRefusal("tracked_check", fmt.Errorf("%d of the entries tracked at %s cannot be copied into a task: %s. A task's tree holds ordinary "+
		"files (mode 100644 or 100755) and symbolic links at plain paths; a submodule is taken only by an open project "+
		"(underswell project add --open); otherwise bring its files into the repository or remove it, then commit", count, commit,
		strings.Join(named, "; ")))
}
