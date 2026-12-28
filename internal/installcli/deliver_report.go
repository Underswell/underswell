package installcli

import (
	"fmt"
	"regexp"
	"strings"
)

var plainWord = regexp.MustCompile("^[A-Za-z0-9_./-]+$")

// shellWord is s as one word of a shell command line: quoted when it is not plain.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	double := string(rune(34))
	return "'" + strings.ReplaceAll(s, "'", "'"+double+"'"+double+"'") + "'"
}

// describeDelivery reads one line of uw-deliver (state, commit, detail) for the person: what
// became of the branch and, when it was kept, why, with the exact command that moves it.
func describeDelivery(p Registration, line string) (said, next string, err error) {
	state, rest, _ := strings.Cut(line, " ")
	commit, detail, _ := strings.Cut(rest, " ")
	branch := strings.TrimPrefix(p.Ref, "refs/heads/")
	tracking := "refs/underswell/" + branch
	merge := "git -C " + shellWord(p.Folder) + " merge --ff-only " + tracking
	held := map[string]string{"worktree": "another work tree of the folder has " + branch + " checked out", "rebase": "a rebase or a bisect is under way in the folder"}[detail]
	texts, ok := map[string][2]string{
		"forwarded": {"forwarded: " + branch + " moved from " + detail + " to the landed commit, and the folder's files with it", ""},
		"moved":     {"moved: " + branch + ", which is not checked out, went from " + detail + " to the landed commit; no file was touched", ""},
		"current":   {"current: " + branch + " is already at the landed commit", ""},
		"ahead":     {"ahead: " + branch + " holds the landed commit and commits of its own; nothing to move", ""},
		"diverged":  {"kept: " + branch + " has commits that Underswell does not have; it was not moved", "git -C " + shellWord(p.Folder) + " merge " + tracking},
		"dirty":     {"kept: tracked files of the folder are changed or staged; " + branch + " was not moved", "commit or stash them, then " + merge},
		"elsewhere": {"kept: " + held + "; " + branch + " was not moved", "finish there, then underswell project deliver"},
		"unborn":    {"kept: " + branch + " has no commit in the folder; it was not moved", merge},
		"filters":   {"kept: the folder's Git configuration names a filter program, which Underswell never runs; " + branch + " was not moved", merge},
		"blocked":   {"kept: Git refused to change the files (" + detail + "); " + branch + " was not moved", "move what is in the way, then " + merge},
	}[state]
	if !ok || !commitPattern.MatchString(commit) || state == "elsewhere" && held == "" {
		return "", "", fmt.Errorf("the delivery answered a line this build does not know: %q", line)
	}
	return texts[0], texts[1], nil
}
