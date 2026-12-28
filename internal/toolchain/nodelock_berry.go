package toolchain

import (
	"regexp"
	"strings"
)

// berrySum is the checksum of a Yarn Berry entry: an optional cache key and a hex digest.
var berrySum = regexp.MustCompile("^([0-9a-z]+/)?[0-9a-f]{32,}$")

// berryVersion is the version of a Berry lock file's metadata: a number.
var berryVersion = regexp.MustCompile("^[0-9]+$")

// berryBuiltin reports whether a resolution protocol is Yarn's own patch of a package: patch: and a source, then # and the
// patches, each of them a builtin compat patch (~builtin<compat/x> or optional!builtin<compat/x>), then the parameters
// after ::. A patch of the project (a path in the repository) is no builtin one, wherever it stands among the others.
func berryBuiltin(proto string) bool {
	rest, ok := strings.CutPrefix(proto, "patch:")
	rest, _, _ = strings.Cut(rest, "::")
	_, patches, found := strings.Cut(rest, "#")
	if !ok || !found {
		return false
	}
	for _, p := range strings.Split(patches, "&") {
		p = strings.TrimPrefix(strings.TrimPrefix(p, "optional!"), "~")
		if !strings.HasPrefix(p, "builtin<compat/") || !strings.HasSuffix(p, ">") {
			return false
		}
	}
	return true
}

// berryLock checks a Yarn Berry yarn.lock: it has the __metadata block with a version, every spec on any line is a registry package, and each entry resolves to an
// npm package or to Yarn's own builtin patch of one, with a checksum. The project's own root workspace entry is the only
// one without a checksum; a member workspace, a link, a portal and a patch of the project are refused. What is no structure
// of the file is refused: a line at the left edge that is no entry header, a tab or an odd number of spaces in the indentation.
func berryLock(c *lockCheck, data []byte) {
	head, headLine, res, sum, root, meta, inMeta := "", 0, false, false, false, false, false
	quotes := "'" + string(rune(34))
	end := func() {
		switch {
		case head == "":
		case !res:
			c.fail(headLine, "the entry "+head, "it has no resolution: regenerate the lock file with yarn")
		case !sum && !root:
			c.fail(headLine, "the entry "+head, "it has no checksum: regenerate the lock file with yarn")
		}
		head = ""
	}
	for i, l := range strings.Split(string(data), nl) {
		no, t := i+1, strings.TrimSpace(l)
		if t == "" || t[0] == '#' {
			continue
		}
		indent := c.indent(no, l)
		c.scan(no, t)
		switch {
		case indent == 0 && strings.HasSuffix(t, ":"):
			end()
			head, headLine, res, sum, root = strings.TrimSuffix(t, ":"), no, false, false, false
			if inMeta = head == "__metadata"; inMeta {
				head = ""
			}
		case indent == 0:
			c.fail(no, "the line "+t, "it is no entry header: regenerate the lock file with yarn")
		case inMeta && indent == 2 && strings.HasPrefix(t, "version:"):
			meta = true
			if v := strings.TrimSpace(strings.TrimPrefix(t, "version:")); !berryVersion.MatchString(v) {
				c.fail(no, "the metadata version "+v, "it is no number: regenerate the lock file with yarn")
			}
		case head != "" && strings.HasPrefix(l, "  resolution: "):
			res = true
			r := strings.Trim(strings.TrimPrefix(t, "resolution: "), quotes)
			_, proto, _ := strings.Cut(strings.TrimPrefix(r, "@"), "@")
			root = proto == "workspace:."
			if !root && !strings.HasPrefix(proto, "npm:") && !berryBuiltin(proto) {
				c.fail(no, "the entry "+head, "its resolution "+r+" is no registry package: only npm packages and Yarn's builtin patches are installed")
			}
		case head != "" && strings.HasPrefix(l, "  checksum: "):
			sum = true
			if !berrySum.MatchString(strings.Trim(strings.TrimPrefix(t, "checksum: "), quotes)) {
				c.fail(no, "the entry "+head, "its checksum is not a hex digest: regenerate the lock file with yarn")
			}
		}
	}
	end()
	if !meta {
		c.fail(1, "the lock file", "it has no __metadata block with a version, so it is no Yarn Berry lock: regenerate it with yarn")
	}
}
