package tdd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ObserverMain is the driver uw-test-observer: it parses its arguments, makes -C absolute, runs the steps, writes the
// go test -json stream of the run's files on stdout and returns 1 when the stream fails, else
// 0. A usage error is a package error with no test.
func ObserverMain(args []string, sys ObserverSystem, stdout, stderr io.Writer) int {
	files, depth := []VitestFile(nil), 1
	a, err := ParseObserverArgs(args)
	if err == nil {
		a.Dir, err = filepath.Abs(a.Dir)
	}
	if err == nil {
		err = observerDirs(a)
	}
	if err != nil {
		files = []VitestFile{{Path: observerPackage, Error: "usage: " + err.Error()}}
	} else if a.Format == "gotest" {
		return observerGoTest(a, sys, stdout, stderr) // the stream as the test step writes it
	} else {
		files, depth = observerRun(a, sys, observerDecodeFormat, stderr)
	}
	stream, failed := ProfileStream(files, depth)
	_, _ = stdout.Write(stream)
	if failed {
		return 1
	}
	return 0
}

// observerDirs refuses a -C that is not a directory itself (a symbolic link would hide the tree from the scan and make
// the copy a link to it) and a --copy-to inside -C.
func observerDirs(a ObserverArgs) error {
	if info, err := os.Lstat(a.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("-C %s is not a directory (a symbolic link is refused)", a.Dir)
	}
	dir, to := observerResolved(a.Dir), observerResolved(a.CopyTo)
	if a.CopyTo != "" && (to == dir || strings.HasPrefix(to, strings.TrimSuffix(dir, "/")+"/")) {
		return fmt.Errorf("--copy-to %s is inside -C %s", a.CopyTo, a.Dir)
	}
	return nil
}

// observerResolved is p made absolute with every symbolic link of the part that exists followed; the part that does
// not exist yet is kept as written, so a --copy-to that reaches -C through a linked parent is seen inside it.
func observerResolved(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	rest := ""
	for {
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return filepath.Join(abs, rest)
		}
		rest, abs = filepath.Join(filepath.Base(abs), rest), parent
	}
}
