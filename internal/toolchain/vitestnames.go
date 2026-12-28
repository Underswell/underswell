package toolchain

// The one table of the files Vite and Vitest find by themselves, used to choose a runner and to protect them.

// vitestForms are the module forms Vite and Vitest load a configuration from.
var vitestForms = []string{".cjs", ".cts", ".js", ".mjs", ".mts", ".ts"}

// ViteConfigNames are the configurations every supported Vitest reads.
func ViteConfigNames() []string {
	var out []string
	for _, ext := range vitestForms {
		out = append(out, "vite.config"+ext, "vitest.config"+ext)
	}
	return out
}

// VitestWorkspaceNames are the workspace and projects files, which only a Vitest below 4 reads.
func VitestWorkspaceNames() []string {
	var out []string
	for _, ext := range append([]string{".json"}, vitestForms...) {
		out = append(out, "vitest.projects"+ext, "vitest.workspace"+ext)
	}
	return out
}
