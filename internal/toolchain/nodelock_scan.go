package toolchain

import (
	"slices"
	"strings"
)

// nodeSources are the starts of a spec that is no registry package: a link, a local file, a workspace member, a git host
// or a plain-text URL. The install takes registry packages only (plan row pkg-dyn-nodewire).
var nodeSources = []string{"link:", "file:", "workspace:", "portal:", "github:", "gitlab:", "bitbucket:", "gist:", "git:", "git+", "ssh:", "http:", "ftp:"}

// specBreaks split a lock line into specs: quotes, braces, brackets, commas, at signs, spaces and tabs.
const specBreaks = "'" + string(rune(34)) + "{}[](),@ " + string(rune(9))

// scan refuses every spec of a lock line that is no registry package, and every URL that is not a registry's.
func (c *lockCheck) scan(line int, text string) {
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(specBreaks, r) }) {
		if i := slices.IndexFunc(nodeSources, func(p string) bool { return strings.HasPrefix(tok, p) }); i >= 0 && !(c.tool == "yarn-berry" && strings.TrimSuffix(tok, ":") == "workspace:.") {
			c.fail(line, "the source "+CutSource(userCut(text, tok, nodeLockHosts[c.tool])), "it is a "+strings.TrimRight(nodeSources[i], ":+")+" source, not a registry package: the install takes registry packages only")
		} else if strings.HasPrefix(tok, "https://") {
			c.url(line, userCut(text, tok, nodeLockHosts[c.tool]))
		}
	}
}

// indent gives the number of spaces a lock line is indented by, and refuses a tab in the indentation or an odd number of
// spaces: every format the install reads indents by two, and a line indented otherwise is no structure this check knows.
func (c *lockCheck) indent(line int, l string) int {
	rest := strings.TrimLeft(l, " ")
	n := len(l) - len(rest)
	if strings.HasPrefix(rest, string(rune(9))) || n%2 != 0 {
		c.fail(line, "a line of the lock file", "it is indented by a tab or an odd number of spaces: regenerate the lock file with the package manager")
	}
	return n
}
