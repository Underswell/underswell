package prep

import (
	"regexp"
	"strings"
)

var (
	goLangForm      = regexp.MustCompile("^[0-9]+[.][0-9]+([.][0-9]+)?((alpha|beta|rc)[0-9]+)?$")
	goToolchainForm = regexp.MustCompile("^(default|go[0-9]+[.][0-9]+([.][0-9]+)?[A-Za-z0-9.+-]*)$")
	goDebugForm     = regexp.MustCompile("^[A-Za-z0-9_.-]+=[A-Za-z0-9_.,+:-]*$")
	goIgnoreForm    = regexp.MustCompile("^[A-Za-z0-9_./~+-]+$")
)

// goOther checks a directive the preparation does not use: it is read by its shape all the same, so that a go.mod with
// a malformed line is refused by that line and not left to the download (exclude without a pinned version, a go line
// that is no version, a tool or an ignore that is no path, a retract that is no version or range).
func goOther(verb string, args []string, i int) error {
	ok := false
	switch verb {
	case "module":
		ok = len(args) == 1 && goPathOK(args[0])
	case "go":
		ok = len(args) == 1 && goLangForm.MatchString(args[0])
	case "toolchain":
		ok = len(args) == 1 && goToolchainForm.MatchString(args[0])
	case "godebug":
		ok = len(args) == 1 && goDebugForm.MatchString(args[0])
	case "exclude":
		ok = len(args) == 2 && goPathOK(args[0]) && goVersionForm.MatchString(args[1])
	case "tool":
		ok = len(args) == 1 && goPathOK(args[0])
	case "ignore":
		ok = len(args) == 1 && goIgnoreForm.MatchString(args[0])
	case "retract":
		ok = goRetractForm(args)
	}
	if !ok {
		return &LockError{Line: i + 1, What: "a " + verb + " directive", Msg: "the directive is not of the form go mod writes for " + verb}
	}
	return nil
}

// goRetractForm is a version, or a range [low, high] of two versions.
func goRetractForm(args []string) bool {
	s := strings.Join(args, "")
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		low, high, ok := strings.Cut(s[1:len(s)-1], ",")
		return ok && goVersionForm.MatchString(low) && goVersionForm.MatchString(high)
	}
	return len(args) == 1 && goVersionForm.MatchString(s)
}
