package installcli

import (
	"regexp"
	"strconv"
	"strings"
)

// uw-source refuses a commit that tracks anything but ordinary files, links and submodule entries at safe paths
// (internal/sourcedriver/inventory.go, checkInventoryRecord), and every attempt then stops before its agent.
// project add and project sync read the commit's tracked entries with the host's Git first and refuse such a
// commit, naming each entry and why.

// trackedRecord is uw-source's record rule: the mode and type of an ordinary file, a link or a
// submodule entry, its object, a tab, the path.
var trackedRecord = regexp.MustCompile("^(100644 blob|100755 blob|120000 blob|160000 commit) [0-9a-f]{40}" + tab + "(.+)$")

// lsTree lists the tracked entries of commit in the folder as uw-source does: NUL-ended records.
func lsTree(folder, commit string) Cmd {
	return git(append(append([]string{"-C", folder}, gitPrefix...), "ls-tree", "-r", "-z", "--full-tree", commit)...)
}

// refusal is the path of the ls-tree record rec and why the door refuses it, empty when it takes it. A
// submodule is taken only for an open project: a closed task has no folder with the submodule's files.
func refusal(rec string, open bool) (path, why string) {
	meta, path, _ := strings.Cut(rec, tab)
	m := trackedRecord.FindStringSubmatch(rec)
	if m == nil {
		mode, _, _ := strings.Cut(meta, " ")
		switch {
		case strings.Contains(path, newline):
			return path, "a path with a line break"
		}
		return path, "an entry of mode " + strconv.Quote(mode)
	}
	for _, part := range strings.Split(m[2], "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return m[2], "a path with an empty, . or .. part or a part named .git"
		}
	}
	if !open && strings.HasPrefix(m[1], "160000") {
		return m[2], "a submodule"
	}
	return m[2], ""
}
