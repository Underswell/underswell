package tdd

// redRule is what a phase's agent is told of its language: the one form of a required test that always counts as a Red
// (the Analyst), what a passing run needs beyond the tests, and examples of the control files no phase may create or
// change under a directory of the implementation paths (the Developer and the Refactorer). Each row states what the
// language's decoder does (an agent was refused by a rule it was never told).
type redRule struct{ analyst, green, protected string }

const vitestRed = "Put every it() and test() of the file, the required one included, inside a describe block, fail the required test by a failed expect, and give every test and describe block a different title: " +
	"an error outside a test (an import of a file that does not exist), a skip, only or todo is not counted."

// scriptRed are the rows of the languages that run without a build of the tests: Python (pytest rule 10) and the two
// Vitest profiles, whose suites must sit in describe blocks.
var scriptRed = map[string]redRule{
	"python": {"Make the required test fail by a plain assert or a pytest.raises that does not raise: pytest.fail, any other exception and an import error are not counted. " +
		"For what does not exist yet, import it inside the test in try/except ImportError, set the name to None there, then assert it is not None; for a missing method, assert hasattr on the class.", "",
		"conftest.py, pyproject.toml or uv.lock"},
	"react": {vitestRed + " tsc --noEmit and the Vite build also run now and must pass, so read a missing export from a namespace import cast to any.",
		"tsc --noEmit and the Vite build must also pass.",
		"package-lock.json, tsconfig.json or postcss.config.js"},
	"angular": {vitestRed + " ng test compiles every spec file first, so a type error stops all tests and is not counted: read what does not exist yet through a namespace import cast to any.", "",
		"package-lock.json, angular.json or .npmrc"},
}
