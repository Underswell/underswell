package tdd

import "underswell/internal/toolchain"

// keptIndex is not a file name: a table that holds it refuses the removal of the index.html beside a package.json
// (a Vite build that finds no index.html is recorded as not checked, not as failed).
const keptIndex = "-index.html"

// The React task input (rules 7 and 8): the same task-fixed input as DecodeInput, with the language "react"; every
// named test's package is a TypeScript Vitest test file (name.test.ts or .tsx, or .spec. likewise: the Vitest report's
// file; JavaScript test files are refused because tsc does not check them); every test path is such a file; and G5's
// rules with the React control files: Vite's env files, Vitest's mocks and snapshots directories at any depth, the
// package manifest and lock file, Vite, Vitest and PostCSS configurations (each module form Vite loads), TypeScript and
// JavaScript project files, test setup files, and node_modules at any depth (Node and Vite resolve upward from the
// importing file, so a nested node_modules/vitest would shadow /node_modules).
var reactControl = controlTable([]string{
	keptIndex,
	".env", ".env.local", ".env.production", ".env.production.local", ".env.test", ".env.test.local", "__mocks__/",
	"__snapshots__/", "jsconfig.json", "node_modules/", "npm-shrinkwrap.json", "package-lock.json", "package.json",
	"postcss.config.cjs", "postcss.config.js", "postcss.config.mjs", "postcss.config.ts", "setupTests.js",
	"setupTests.jsx", "setupTests.ts", "setupTests.tsx", "tsconfig.app.json", "tsconfig.base.json", "tsconfig.build.json",
	"tsconfig.json", "tsconfig.node.json", "tsconfig.test.json"},
	toolchain.ViteConfigNames(), toolchain.VitestWorkspaceNames())
