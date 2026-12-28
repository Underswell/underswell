package toolchain

import (
	"regexp"
	"strings"
)

// pnpmVersion is a lockfileVersion of pnpm's lock file, 5 to 9 (a number with or without a minor, with or without quotes).
var pnpmVersion = regexp.MustCompile("^[5-9]([.][0-9]+)?$")

// pnpmHead is the key of a package in pnpm's packages table, in every version of the file: a name, @ or / and a version that
// starts with a digit, then the suffix of peers (_ or parentheses) if any. A key that names a URL or a path is no registry package.
var pnpmHead = regexp.MustCompile("^/?(@[A-Za-z0-9._~-]+/)?[A-Za-z0-9._~-]+[@/][0-9][0-9A-Za-z.+-]*([_(].*)?$")

// pnpmLock checks pnpm-lock.yaml line by line: it names its lockfileVersion, every spec on any line is a registry package,
// and each entry of packages has a one-line resolution of an integrity hash, plus a tarball only when it is a registry's.
// What is no structure of the file is refused: a version that is no pnpm version, a top-level line that is no key (the "---" that opens a second document is one), a line
// indented by a tab or an odd number of spaces, a line of packages at the entry depth that is no package header.
func pnpmLock(c *lockCheck, data []byte) {
	section, head, headLine, seen, version := "", "", 0, false, false
	pkgs, snaps := map[string]bool{}, map[string]int{}
	quotes := "'" + string(rune(34))
	end := func() {
		if head != "" && !seen {
			c.fail(headLine, "the package "+head, "it has no resolution: regenerate the lock file with pnpm")
		}
		head = ""
	}
	for i, l := range strings.Split(string(data), nl) {
		no, t := i+1, strings.TrimSpace(l)
		if t == "" || t[0] == '#' {
			continue
		}
		indent := c.indent(no, l)
		if !strings.HasPrefix(t, "deprecated:") {
			c.scan(no, t)
		}
		switch {
		case indent == 0 && t == "---":
			end()
			section = ""
		case indent == 0:
			end()
			key, val, found := strings.Cut(t, ":")
			section = key
			if !found {
				c.fail(no, "the line "+t, "it is no key of a pnpm lock file: regenerate the lock file with pnpm")
			} else if key == "lockfileVersion" {
				version = true
				if v := strings.Trim(strings.TrimSpace(val), quotes); !pnpmVersion.MatchString(v) {
					c.fail(no, "the lockfileVersion "+v, "it is no version of pnpm's lock file (5 to 9): regenerate it with pnpm")
				}
			}
		case section == "packages" && indent == 2 && !strings.HasSuffix(t, ":"):
			c.fail(no, "the line "+t, "it is no package header: regenerate the lock file with pnpm")
		case section == "packages" && indent == 2:
			end()
			head, headLine, seen = strings.Trim(strings.TrimSuffix(t, ":"), quotes), no, false
			pkgs[head] = true
			if !pnpmHead.MatchString(head) {
				c.fail(no, "the package "+head, "its key is no name and version of a registry package: regenerate the lock file with pnpm")
			}
		case section == "snapshots" && indent == 2:
			k, _, _ := strings.Cut(strings.TrimSuffix(t, ":"), ": ")
			k, _, _ = strings.Cut(strings.Trim(k, quotes), "(")
			snaps[k] = no
		case section == "packages" && indent == 4 && strings.HasPrefix(t, "resolution:"):
			seen = true
			c.pnpmResolution(no, head, strings.TrimSpace(strings.TrimPrefix(t, "resolution:")))
		}
	}
	end()
	for k, no := range snaps {
		if !pkgs[k] {
			c.fail(no, "the package "+k, "it has no entry in packages, so nothing resolves it: regenerate the lock file with pnpm")
		}
	}
	if !version {
		c.fail(1, "the lock file", "it has no lockfileVersion: regenerate it with pnpm")
	}
}

// pnpmResolution checks the one-line map of a package: an integrity hash, and a tarball URL when the registry is not the
// default (held to the registries here, whatever its scheme, as the scan reads https URLs only). Any other key (a directory, a git commit and repository) is no registry package.
func (c *lockCheck) pnpmResolution(line int, pkg, v string) {
	what := "the package " + pkg
	body, ok := strings.CutPrefix(v, "{")
	body, ok2 := strings.CutSuffix(body, "}")
	if !ok || !ok2 {
		c.fail(line, what, "its resolution is not a one-line map: regenerate the lock file with pnpm")
		return
	}
	got := map[string]string{}
	for _, f := range strings.Split(body, ",") {
		k, val, _ := strings.Cut(strings.TrimSpace(f), ":")
		got[k] = strings.Trim(strings.TrimSpace(val), "'"+string(rune(34)))
		if k == "tarball" {
			c.url(line, got[k])
		}
		if k != "integrity" && k != "tarball" {
			c.fail(line, what, "its resolution has the key "+k+", it is not a registry package")
		}
	}
	c.integrity(line, what, got["integrity"])
}
