package installcli

import (
	"regexp"
	"strings"
)

var packEntry = regexp.MustCompile("^objects/pack/pack-([0-9a-f]{40})[.](idx|pack)$")

// unlisted compares the entries of a new repository with the closed list of the recipe's
// block 7: HEAD, config, the object and ref directories, the branch with its directories, and
// one pack with its index. It answers the first entry that is not in the list, or what is
// missing; empty when the entries are exactly the list.
func unlisted(found, ref string) string {
	want := map[string]bool{"HEAD": false, "config": false, "objects": false, "objects/info": false, "objects/pack": false,
		"refs": false, "refs/heads": false, "refs/tags": false}
	for at := len("refs/heads/"); at >= 0 && at < len(ref); {
		next := strings.Index(ref[at:], "/")
		if next < 0 {
			break
		}
		at += next
		want[ref[:at]] = false
		at++
	}
	want[ref] = false
	packs := map[string]int{}
	for _, line := range strings.Fields(found) {
		entry := strings.TrimPrefix(line, repoPath+"/")
		if m := packEntry.FindStringSubmatch(entry); m != nil {
			packs[m[1]]++
			continue
		}
		if entry == "shallow" { // a cut history: Git's own list of the commits it is cut at
			continue
		}
		if _, listed := want[entry]; !listed {
			return "unexpected " + entry
		}
		want[entry] = true
	}
	for entry, seen := range want {
		if !seen {
			return "missing " + entry
		}
	}
	for _, n := range packs {
		if len(packs) == 1 && n == 2 {
			return ""
		}
	}
	return "not exactly one pack with its index"
}
