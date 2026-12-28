package tdd

import "io"

// ObserverSystem is what uw-test-observer needs from the host: run a child in a directory, read and remove a file, say
// whether a path exists, list a tree's files (relative, "/"-separated, .git left out) and copy a tree (modes and
// symlinks kept, .git left out), make a folder with its parents and write a file, and say whether a path is a regular
// file.
type ObserverSystem interface {
	Run(dir string, argv []string, stdout, stderr io.Writer) (exitCode int, err error)
	ReadFile(path string) ([]byte, error)
	Remove(path string) error
	Exists(path string) bool
	Files(dir string) ([]string, error)
	Copy(from, to string) error
	MkdirAll(path string) error
	WriteFile(path string, data []byte) error
	Regular(path string) (bool, error) // a regular file, no link; an error is never "no"
}

// observerReport is what the decoder gets right after the runner step: Root the directory the steps run in, Tree
// the scan's listing from before any step (relative paths, the same in copy mode), Stdout the runner's stdout
// (libtest), Exit its exit code, Stderr the driver's stderr for the children the decoder runs.
type observerReport struct {
	Root   string
	Tree   []string
	Stdout []byte
	Exit   int
	Stderr io.Writer
	// Expected maps each expected TRX output (lower-cased dll path) to its .csproj; taken between build and test.
	Expected map[string]string

	Sources map[string]jvmSource // Surefire test files before any step
}

// observerDecode turns the runner's report into the run's files and the depth of their names: the report is read from
// the system (--report, --reports-glob under Root) or is the runner's stdout (libtest).
type observerDecode func(a ObserverArgs, sys ObserverSystem, r observerReport) (files []VitestFile, minDepth int, err error)

// observerPackage is the package of a driver error, never a test file path.
const observerPackage = "uw-test-observer"

// No Go import path holds a space: no package of a task.
const observerSignalPackage = observerPackage + " signal"

// The exit code of a driver that cannot write its refusal (125, as docker has it): no Red, no pass.
const observerFailedExit = 125
