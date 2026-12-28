package tdd

import "slices"

// controlTable is a profile's own control files with the shared names, sorted and each once.
func controlTable(own []string, shared ...[]string) []string {
	for _, names := range shared {
		own = append(own, names...)
	}
	slices.Sort(own)
	return slices.Compact(own)
}

// The Developer and the Refactorer are told of the control files added later. Each is named by one whole file name,
// so that every example of a files sentence is a control file.
func init() {
	for language, added := range map[string]string{
		"angular": "vitest-base.config.ts, vitest.workspace.ts, postcss.config.json, .postcssrc.json, tailwind.config.js, .browserslistrc, browserslist, browserslist-stats.json, ng-package.json, ",
		"react":   "vitest.workspace.ts, vitest.projects.json, ",
	} {
		row := scriptRed[language]
		row.protected = added + row.protected
		scriptRed[language] = row
	}
}
