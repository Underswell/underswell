package tdd

import (
	"path"
	"strings"

	"underswell/internal/toolchain"
)

// The Angular task input (see the profile and Q-NG-NM (a)): every test path is a spec file, and no path names a control
// file: the package manifest, lock file and .npmrc, the Angular and Nx project files, TypeScript project files, Vite,
// Vitest and PostCSS, Tailwind and browser list configurations, ng-package.json (vitest-base.config.* is the one the
// Angular builder looks for), Vite env files, test setup files, mocks and snapshots directories, and node_modules at
// any depth (a nested node_modules/vitest would shadow /node_modules).
var angularControl = controlTable([]string{
	".browserslistrc", ".env", ".env.local", ".env.production", ".env.production.local", ".env.test", ".env.test.local",
	".npmrc", ".postcssrc", ".postcssrc.cjs", ".postcssrc.cts", ".postcssrc.js", ".postcssrc.json", ".postcssrc.mjs",
	".postcssrc.mts", ".postcssrc.ts", ".postcssrc.yaml", ".postcssrc.yml", "__mocks__/", "__snapshots__/",
	"angular.json", "browserslist", "browserslist-stats.json", "jsconfig.json", "ng-package.json", "node_modules/", "npm-shrinkwrap.json",
	"nx.json", "package-lock.json", "package.json", "postcss.config.cjs", "postcss.config.cts", "postcss.config.js",
	"postcss.config.json", "postcss.config.mjs", "postcss.config.mts", "postcss.config.ts", "project.json",
	"tailwind.config.cjs", "tailwind.config.js", "tailwind.config.mjs", "tailwind.config.ts", "test-setup.ts",
	"tsconfig.app.json", "tsconfig.base.json", "tsconfig.json", "tsconfig.lib.json", "tsconfig.spec.json",
	"vitest-base.config.cjs", "vitest-base.config.cts", "vitest-base.config.js", "vitest-base.config.mjs",
	"vitest-base.config.mts", "vitest-base.config.ts"},
	toolchain.ViteConfigNames(), toolchain.VitestWorkspaceNames())

// angularSpecFile accepts the test files an Angular task names: name.spec.ts and name.test.ts.
func angularSpecFile(p string) bool {
	base := path.Base(p)
	spec, isSpec := strings.CutSuffix(base, ".spec.ts")
	test, isTest := strings.CutSuffix(base, ".test.ts")
	return isSpec && spec != "" || isTest && test != ""
}
