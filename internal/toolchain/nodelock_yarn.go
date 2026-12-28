package toolchain

import "strings"

// yarnLock checks a Yarn classic yarn.lock: it carries Yarn's "# yarn lockfile v1" line, every spec on any line is a registry
// package, and each entry has a resolved URL, held to the registries whatever its scheme, and an integrity hash. What is
// no structure of the file is refused: a line at the left edge that is no entry header, a tab or an odd number of spaces
// in the indentation, a line nested deeper than the dependencies of an entry.
func yarnLock(c *lockCheck, data []byte) {
	head, headLine, res, sum, magic := "", 0, false, false, false
	end := func() {
		switch {
		case head == "":
		case !res:
			c.fail(headLine, "the entry "+head, "it has no resolved URL: regenerate the lock file with yarn")
		case !sum:
			c.fail(headLine, "the entry "+head, "it has no integrity hash: regenerate the lock file with yarn")
		}
		head = ""
	}
	for i, l := range strings.Split(string(data), nl) {
		no, t := i+1, strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if t[0] == '#' {
			magic = magic || t == "# yarn lockfile v1"
			continue
		}
		indent := c.indent(no, l)
		c.scan(no, t)
		switch {
		case indent == 0 && strings.HasSuffix(t, ":"):
			end()
			head, headLine, res, sum = strings.TrimSuffix(t, ":"), no, false, false
		case indent == 0:
			c.fail(no, "the line "+t, "it is no entry header: regenerate the lock file with yarn")
		case indent > 4:
			c.fail(no, "the line "+t, "it is nested deeper than a Yarn lock file is: regenerate it with yarn")
		case indent == 2 && strings.HasPrefix(t, "resolved "):
			res = true
			url, _, _ := strings.Cut(strings.Trim(strings.TrimPrefix(t, "resolved "), string(rune(34))), "#")
			c.url(no, url)
		case indent == 2 && strings.HasPrefix(t, "integrity "):
			sum = true
			c.integrity(no, "the entry "+head, strings.TrimPrefix(t, "integrity "))
		}
	}
	end()
	if !magic {
		c.fail(1, "the lock file", "it has no (# yarn lockfile v1) line, so it is no Yarn classic lock: regenerate it with yarn")
	}
}
