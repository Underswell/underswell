package tdd

import (
	"regexp"
	"slices"
	"strings"
)

// Two runs of one commit may name the cases of a parametrized test differently: an id made of a random value, a time
// or an address. The tolerance holds for Python results only, and the recorded result has no field that says which
// names are cases, so pytestCaseOf reads the pytest decoder's encoding.

// pytestCommand says command is the Python observer's with the pytest decoder.
func pytestCommand(command []string) bool {
	return len(command) > 1 && command[0] == "/usr/local/bin/uw-test-observer" && command[1] == "pytest"
}

// pytestFunction is a function's title as pytest collects it by default; a title with another character is escaped, so
// "%" never matches.
var pytestFunction = regexp.MustCompile("^test[A-Za-z0-9_]*$")

// pytestClass is a class's title as pytest collects it by default; a case in another class has no tolerance.
var pytestClass = regexp.MustCompile("^Test[A-Za-z0-9_]*$")

// pytestCaseOf is the test of name, when command ran pytest and name is what its decoder records for a parametrized
// case: the module's path, ".Test", any classes, the function and last "[id]", escaped. A function whose own name
// holds "[id]", which only code that sets attributes can make, is one name in pytest's report with such a case.
// An id that holds "::" may hold a method's name (a class registered under a bracketed name), so it is no case.
// Recorded limit: a test file that rewrites its own report name or class (record_xml_attribute) can make two passing
// tests look like cases of one test; neither is required or baseline, and the file is in the approved diff.
func pytestCaseOf(command []string, name string) (string, bool) {
	at := strings.LastIndex(name, ".py.Test")
	if !pytestCommand(command) || at < 0 {
		return "", false
	}
	parts := strings.Split(name[at+len(".py.Test"):], "/")
	n := len(parts)
	if n < 2 || !strings.HasPrefix(parts[n-1], "%5B") || !strings.HasSuffix(parts[n-1], "%5D") || !pytestFunction.MatchString(parts[n-2]) {
		return "", false
	}
	if strings.Contains(parts[n-1], "%3A%3A") || slices.ContainsFunc(parts[:n-2], func(c string) bool { return !pytestClass.MatchString(c) }) {
		return "", false
	}
	return name[:strings.LastIndex(name, "/")], true
}
