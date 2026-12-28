package tdd

import (
	"slices"
	"strings"
)

// Implementation may lie in any package folder, at the root or under src/ (design profile-layouts row B). Under
// src/<package>/ every folder accepted before stays accepted, except one that would hide a module of the test run (the
// root and src/ are on its import path ahead of the standard library) or that is package metadata. A folder in the
// root must also not be a hidden, private, test, build or environment folder. The decoder does not see the commit, so
// an existing folder is refused like a new one.

// pythonRefused are the closed families of both layouts besides the standard library: the test runner and what it
// imports, and the site hooks.
var pythonRefused = []pythonFamily{
	{"would hide the test runner or one of its modules", "_pytest colorama exceptiongroup iniconfig packaging pluggy py pygments pytest tomli"},
	{"is a site hook", "sitecustomize usercustomize"},
}

// pythonRefusedInRoot are the families of the root only.
var pythonRefusedInRoot = []pythonFamily{
	{"is for tests or their configuration", "conftest tests"},
	{"is a build or environment folder", "build dist env node_modules site-packages venv"},
}

type pythonFamily struct{ reason, names string }

func pythonFamilyRefusal(families []pythonFamily, name string) string {
	for _, f := range families {
		if slices.Contains(strings.Fields(f.names), name) {
			return f.reason
		}
	}
	return ""
}
