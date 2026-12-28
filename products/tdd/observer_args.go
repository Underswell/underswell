package tdd

import (
	"path"
	"strings"
)

// G2: the argument grammar of the trusted driver uw-test-observer, one form for every new profile: <format> -C <dir>
// [--copy-to=<dir>] [--report=<path> | --reports-glob=<pattern>] [--run-env=<K>=<V>]... [--run-dir=<dir>|@node[,<dir>]]
// --step=<name>:<n> <n words> [--step=...]... Each child argv is exactly its n words, so a literal "--" or "--step"
// inside a child is never ambiguous. Exactly one step is the runner: "build" for libtest, whose stdout is the report,
// "test" for every other format, whose report is read from --report or --reports-glob. The runner's own output word
// must name the same report.

// observerFormats are the report formats, one decoder each: libtest JSON, pytest JUnit XML, Surefire JUnit XML for Java
// (src/test/java/, .java) and Kotlin (src/test/kotlin/, .kt), TRX, Vitest JSON; and gotest, whose test step already
// writes the go test -json stream, which the driver passes on as it is.
var observerFormats = []string{"gotest", "libtest", "pytest", "surefire-java", "surefire-kotlin", "trx", "vitest"}

// ObserverStep is one child command of the driver.
type ObserverStep struct {
	Name string
	Argv []string
}

// ObserverArgs is a parsed driver command line.
type ObserverArgs struct {
	Format, Dir, CopyTo, Report, ReportsGlob string
	RunDir                                   string // Where the runner and later steps run
	// NodeRun (--run-dir=@node) takes RunDir from the tree's Node root (toolchain.NodeRoot); RunDir holds what runs
	// when no folder of the tree has package.json and a lock file.
	NodeRun bool
	RunEnv  []string
	Ng      []string // the last group --step-ng: what an Angular CLI project runs in place of the test step
	Steps   []ObserverStep
	Runner  int
}

// observerAbsolute reports whether p is a clean absolute path other than the root.
func observerAbsolute(p string) bool {
	return strings.HasPrefix(p, "/") && p != "/" && path.Clean(p) == p
}

// observerWord reports whether s is a step name or an environment key: a letter or "_", then letters, digits or "_".
func observerWord(s string, upper bool) bool {
	for i, r := range s {
		ok := r == '_' || (upper && r >= 'A' && r <= 'Z') || (!upper && r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return s != ""
}

// stepDir is where step i runs: the steps before the runner at the root (the -C directory or its copy), the runner and
// the steps after it in --run-dir under the root when it is given. The report root stays the root.
func (a ObserverArgs) stepDir(root string, i int) string {
	if a.RunDir == "" || i < a.Runner {
		return root
	}
	return path.Join(root, a.RunDir)
}

// observerRelative reports whether p is a clean relative directory below the tree: not ".", not above it.
func observerRelative(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}
