package tdd

import (
	"slices"
	"strings"
)

// A module is the folder, at any depth, in front of a test root or of a report's own path, with its final "/"; the
// project's own is "" (design profile-layouts, package E). A file belongs to the module in front of the first test root
// in its path, and no module folder lies under a test root.

// jvmNested reports whether the module folder lies under a test root, of Java or of Kotlin.
func jvmNested(module string) bool {
	return slices.ContainsFunc([]string{"src/test/java/", "src/test/kotlin/"}, func(root string) bool {
		return strings.Contains("/"+module, "/"+root)
	})
}

// jvmSplit is the folder in front of the first place p holds root as whole folders.
func jvmSplit(p, root string) (string, bool) {
	i := strings.Index("/"+p, "/"+root)
	if i < 0 {
		return "", false
	}
	return p[:i], true
}

// jvmModule is the module that owns the test file p under root; no module owns a file of a nested module folder.
func jvmModule(p, root string) (string, bool) {
	module, ok := jvmSplit(p, root)
	return module, ok && !jvmNested(module)
}

// jvmReportModule is the module of the report name, which lies in the folder reports of its module.
func jvmReportModule(name, reports string) string {
	dir := name[:strings.LastIndex(name, "/")+1]
	if module, ok := strings.CutSuffix(dir, reports); ok && (module == "" || strings.HasSuffix(module, "/")) {
		return module
	}
	return ""
}
