package prep

import (
	"regexp"
	"strings"
)

// lineEnd is what a JavaScript dot does not match (line feed, carriage return, U+2028, U+2029).
var lineEnd = string([]rune{10, 13, 0x2028, 0x2029})

var (
	// npm 10.9.9 (npm-package-arg 12.0.2) reads [.](tgz|tar.gz|tar)$ with an unescaped dot (any character but a line terminator between tar
	// and gz); npm 11.20.0 (npm-package-arg 13.0.2) reads tar followed by an escaped dot. The union is refused, so that both agree.
	fileSuffix = regexp.MustCompile("(?i)[.](tgz|tar[^" + lineEnd + "]gz|tar)$")
	urlScheme  = regexp.MustCompile("(?i)^(git[+])?[a-z]+:")
	driveStart = regexp.MustCompile("^[a-zA-Z]:")
)

// specClass is the class npm-package-arg gives a package spec, by its order of checks, as the UNION of the rules of npm 10 and npm 11
// (and of their Windows and POSIX branches), so that "registry" is a class both agree on: "file" (a file: prefix, a start with a
// period, a slash, a backslash, ~/ or a drive letter, a slash or backslash anywhere, or a tarball suffix in any case, see fileSuffix),
// "alias" (npm:), "url" (a scheme such as git+ssh:, https:, link: or workspace:), "source" (a colon or an at sign: a git, scp-like or
// hosted source, or no tag), and "registry" (a version, range or tag) for the rest.
func specClass(s string) string {
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "file:") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~/") || driveStart.MatchString(s):
		return "file"
	case strings.HasPrefix(low, "npm:"):
		return "alias"
	case urlScheme.MatchString(s):
		return "url"
	case strings.ContainsAny(s, ":@"):
		return "source"
	case strings.ContainsAny(s, "/"+string(rune(92))) || fileSuffix.MatchString(s):
		return "file"
	}
	return "registry"
}
