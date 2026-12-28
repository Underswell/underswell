package toolchain

import (
	"regexp"
	"slices"
	"strings"
)

const hiddenPart = "***"

// suffixParts: no part is empty.
const suffixParts = "[0-9A-Za-z-]+(?:[.][0-9A-Za-z-]+)*"

// versionPart is one bound of a plain range.
const versionPart = "(?:~>|[~^]|[<>]=?|=)? {0,2}v?(?:(?:0|[1-9][0-9]{0,9})[.](?:0|[1-9][0-9]{0,9})[.](?:0|[1-9][0-9]{0,9})(?:-" + suffixParts + ")?(?:[+]" + suffixParts + ")?|" +
	"(?:[0-9]{1,10}|[xX*])(?:[.](?:[0-9]{1,10}|[xX*])){0,2})"

// versionRange is a plain version range, quoted or not.
var versionRange = regexp.MustCompile("^" + string(rune(34)) + "?" + versionPart + "(?:(?: {0,2}[|][|] {0,2}| - | )" + versionPart + "){0,7}" + string(rune(34)) + "?$")

// A suffix over 32 characters and an archive name are no version.
var (
	longSuffix  = regexp.MustCompile("[-+][0-9A-Za-z.+-]{33,}")
	archiveName = regexp.MustCompile("(?i)[.](?:tgz|tar(?:[.]gz)?)(?:[ |]|" + string(rune(34)) + "|$)")
)

// PlainSpec is what a refusal quotes of a dependency's spec: the spec when it is a plain version range, else only the
// package's name, the last one of a path written with " > ". Nothing is cut out of a spec: it is quoted whole or not at all.
func PlainSpec(spec, name string) string {
	if versionRange.MatchString(spec) && !longSuffix.MatchString(spec) && !archiveName.MatchString(spec) {
		return spec
	}
	names := strings.Split(name, " > ")
	return names[len(names)-1]
}

// CutSource cuts the query, the fragment and the user information. An authority with a colon and no port is a user
// and a password cut before their host.
func CutSource(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	rest, relative := strings.CutPrefix(s, "//")
	scheme, ok := "//", relative
	if !relative {
		var before string
		before, rest, ok = strings.Cut(s, "://")
		scheme = before + "://"
	}
	if !ok {
		at := strings.LastIndex(s, "@")
		if at > 0 && strings.Contains(s[:at], ":") && !strings.Contains(s[:at], "/") && !strings.HasPrefix(s, "npm:") {
			return hiddenPart + s[at:]
		}
		return s
	}
	auth, path, slash := strings.Cut(rest, "/")
	if at := strings.LastIndex(auth, "@"); at >= 0 {
		auth = hiddenPart + auth[at:]
	} else if _, port, colon := strings.Cut(auth, ":"); colon && strings.Trim(port, "0123456789") != "" {
		return scheme + hiddenPart
	}
	if slash {
		auth += "/" + path
	}
	return scheme + auth
}

// userCut hides the user of a URL token split before its host.
func userCut(text, tok string, hosts []string) string {
	scheme, auth, ok := strings.Cut(tok, "://")
	if !ok || strings.Contains(auth, "/") || slices.Contains(hosts, auth) || !strings.Contains(text, tok+"@") {
		return tok
	}
	return scheme + "://" + hiddenPart
}
