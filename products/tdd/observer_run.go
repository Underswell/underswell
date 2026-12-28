package tdd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"

	"underswell/internal/toolchain"
)

// observerRun runs the steps and gives the run's files. Before any step: the fail-closed scan, the removal of an old
// --report, the refusal of an existing --copy-to and the copy. A step before the runner that fails stops the run as a
// failed package named after it; the runner's report is decoded right after the runner (a failed libtest build is not:
// the compiler's error text in its report goes into the package error); a step after the runner always runs and is a
// package of its name. A driver error, a failed libtest build, a runner exit non-zero with no reported failure, or zero
// cases in the whole run is a package error with no test.
func observerRun(a ObserverArgs, sys ObserverSystem, decode observerDecode, stderr io.Writer) ([]VitestFile, int) {
	root, tree, failed := observerPrepare(a, sys)
	if failed != nil {
		return failed, 1
	}
	if a.NodeRun {
		dir, err := toolchain.NodeFolder(tree, a.RunDir)
		if err != nil {
			return []VitestFile{{Path: observerPackage, Error: err.Error()}}, 1
		}
		a.RunDir = dir
	}
	sources := jvmSources(a, sys, tree) // before any step, which may rewrite them
	ng, failed := observerChooseNg(&a, sys, root, tree)
	if failed != nil {
		return failed, 1
	}
	decode = ng.decode(decode)
	vite := newViteBuild(a, sys) // before any step, which may change the run folder
	var after, files []VitestFile
	var report bytes.Buffer
	said := observerTail{to: stderr}
	vitest := a.Format == "vitest"
	jvm := strings.HasPrefix(a.Format, "surefire-") // The build tool's output is read too
	build := &observerBuildLog{to: stderr, gradle: strings.HasPrefix(a.ReportsGlob, "build/")}
	several := jvm && !build.gradle && observerModules(a, sys) // before any step, which may rewrite the pom
	var decodeErr error
	var buildErrors string
	before, err := observerDllsBefore(a, sys, root)
	if err != nil {
		return []VitestFile{{Path: observerPackage, Error: fmt.Sprintf("cannot list the tree before the build: %v", err)}}, 1
	}
	var expected map[string]string
	depth, exit := 1, 0
	for i, step := range a.Steps {
		out, errOut := stderr, stderr
		switch {
		case i == a.Runner && a.Format == "libtest":
			out = &report
		case i == a.Runner && jvm:
			out, errOut = build, build // one writer for both, so no two goroutines write it
		case i == a.Runner && vitest:
			out, errOut = &said, &said
		}
		if i == a.Runner {
			out, errOut = ng.tee(out, errOut)
		}
		if i == a.Runner && a.Format == "trx" && a.ReportsGlob != "" {
			// the list is fixed here: the build has ended and no project code has run as a test
			if expected, err = observerExpected(sys, root, tree, before); err != nil {
				return []VitestFile{{Path: observerPackage, Error: fmt.Sprintf("cannot list the built test assemblies: %v", err)}}, 1
			}
		}
		errOut = vite.tee(i, errOut)
		var code int
		var failure string // why the typecheck fails
		var err error
		argv := step.Argv
		// The -node runs bundle the config with Vite's default loader, which writes into the nearest node_modules: an
		// empty one in the run dir keeps it off the read-only /node_modules (the scan refuses a tree that brings one).
		if i == a.Runner && vitest && a.NodeRun {
			if ng == nil { // "ng test" has no such word: its run is held to the mode Vitest records
				argv = observerUpdateWords(sys, argv)
			}
			err = sys.MkdirAll(path.Join(a.stepDir(root, i), "node_modules"))
		}
		if err == nil && i == a.Runner && vitest && a.CopyTo != "" { // after the git steps: the links are in no commit
			err = observerLinkPackages(sys, a.stepDir(root, i))
		}
		if err == nil && i == a.Runner && vitest {
			argv, err = ng.words(a, sys, argv)
		}
		plugin := ""
		if err == nil && i == a.Runner && a.Format == "pytest" {
			argv, plugin, err = pytestPlugin(sys, argv)
		}
		switch {
		case err != nil:
		case i > a.Runner && isReactTypecheck(step):
			failure, err = observerTypecheck(a, sys, root, i, errOut)
		default:
			code, err = sys.Run(a.stepDir(root, i), argv, out, errOut)
		}
		if plugin != "" {
			pytestPluginRemove(sys, plugin)
		}
		// The vitest and JVM runners' output goes through a pipe, to be read. A runner that succeeded and left a process
		// holding it did run: its report is a file.
		if i == a.Runner && (vitest || jvm) && errors.Is(err, exec.ErrWaitDelay) {
			err = nil
		}
		err = vite.waited(i, err)
		switch {
		case err != nil:
			return []VitestFile{{Path: observerPackage, Error: fmt.Sprintf("step %s did not run: %v", step.Name, err)}}, 1
		case i < a.Runner && code != 0:
			return []VitestFile{{Path: step.Name, Error: fmt.Sprintf("step %s exited with code %d", step.Name, code)}}, 1
		case i == a.Runner:
			exit = code
			if jvm {
				buildErrors = build.failure(code, several)
			}
			if a.Format != "libtest" || code == 0 {
				files, depth, decodeErr = decode(a, sys, observerReport{root, tree, report.Bytes(), code, stderr, expected, sources})
			} else {
				buildErrors = libtestBuildErrors(report.Bytes())
			}
		case i > a.Runner && vite.unbuilt(i, code):
			after = append(after, VitestFile{Unchecked: NoViteBuild})
		case i > a.Runner && failure != "":
			after = append(after, VitestFile{Path: step.Name, Error: failure})
		case i > a.Runner && code != 0:
			after = append(after, VitestFile{Path: step.Name, Error: fmt.Sprintf("step %s exited with code %d", step.Name, code)})
		case i > a.Runner:
			after = append(after, VitestFile{Path: step.Name})
		}
	}
	done, status := observerFinish(a, files, depth, decodeErr, exit, after, buildErrors)
	if len(done) > 0 && done[0].Path == observerPackage {
		done[0].Error = observerSaid(a.Format, done[0].Error, tree, said.last)
	}
	return done, status
}

// observerPrepare does what comes before any step: the fail-closed scan, the removal of an old --report, the refusal of
// an existing --copy-to and the copy. It gives the directory the steps run in and the scan's listing, or the failure.
func observerPrepare(a ObserverArgs, sys ObserverSystem) (root string, tree []string, failed []VitestFile) {
	fail := func(format string, args ...any) (string, []string, []VitestFile) {
		return "", nil, []VitestFile{{Path: observerPackage, Error: fmt.Sprintf(format, args...)}}
	}
	tree, err := sys.Files(a.Dir)
	if err != nil {
		return fail("cannot list the tree: %v", err)
	}
	if reasons := observerScan(a, tree); len(reasons) != 0 {
		return fail("%s", strings.Join(reasons, "; "))
	}
	if a.Report != "" {
		if err := sys.Remove(a.Report); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fail("cannot remove the old report: %v", err)
		}
	}
	if a.Format == "trx" && a.ReportsGlob != "" {
		old, err := observerReportNames(a, sys)
		if err != nil {
			return fail("cannot list the old reports: %v", err)
		}
		for _, name := range old {
			if err := sys.Remove(name); err != nil {
				return fail("cannot remove the old report: %v", err)
			}
		}
	}
	root = a.Dir
	if a.CopyTo != "" {
		if sys.Exists(a.CopyTo) {
			return fail("the copy directory %s exists", a.CopyTo)
		}
		if err := sys.Copy(a.Dir, a.CopyTo); err != nil {
			return fail("cannot copy the tree: %v", err)
		}
		root = a.CopyTo
	}
	return root, tree, nil
}
