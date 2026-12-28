package tdd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The React typecheck. "tsc --noEmit -p ." on a solution-style tsconfig.json ("files": [] and "references") reads
// nothing and exits 0. So a tsconfig.json with references is built with "tsc -b" in a copy of the tree, and a
// typecheck that read no source file of the project never passes.

// typecheckCopy takes what "tsc -b" writes, so that no later step sees it.
const typecheckCopy = "/tmp/uw-tsc"

// observerTypecheck runs step i, the typecheck. It returns why the step fails, "" for a pass. An error says that the
// check could not be made.
func observerTypecheck(a ObserverArgs, sys ObserverSystem, root string, i int, errOut io.Writer) (failure string, err error) {
	step := a.Steps[i]
	node, dir := step.Argv[0], a.stepDir(root, i)
	var code int
	var out bytes.Buffer
	run := func(argv []string) error {
		out.Reset()
		code, err = sys.Run(dir, argv, &out, &out)
		return err
	}
	references, shown, err := typecheckReferences(sys, node, dir, errOut)
	if err != nil {
		return "", err
	}
	note := ""
	if !references {
		err = run(append(slices.Clone(step.Argv), "--listFiles"))
	} else {
		if sys.Exists(typecheckCopy) {
			return "", fmt.Errorf("the copy directory %s exists", typecheckCopy)
		}
		if err := sys.Copy(root, typecheckCopy); err != nil {
			return "", fmt.Errorf("cannot copy the tree: %w", err)
		}
		dir, note = a.stepDir(typecheckCopy, i), referencesNote
		build := []string{node, tscProgram, "-b", "--force", "--listFiles"}
		err = run(append(build, "--noEmit"))
		if err == nil && mustEmit(code, out.Bytes()) { // the build emits, into the copy
			err = run(build)
		}
	}
	read := false
	for _, line := range strings.SplitAfter(out.String(), string(rune(10))) {
		read = read || typecheckSource(strings.TrimRight(line, string([]rune{13, 10})))
		if !strings.HasPrefix(line, "/") || strings.Contains(line, ": error TS") {
			_, _ = io.WriteString(errOut, line)
		}
	}
	switch {
	case err != nil:
		return "", err
	case code < 0:
		return "", errors.New("tsc was killed or timed out")
	case code != 0:
		return fmt.Sprintf("step %s exited with code %d%s", step.Name, code, note), nil
	case shown != 0:
		return "", fmt.Errorf("tsc --showConfig exited with code %d, so the project references are not known", shown)
	case !read:
		return fmt.Sprintf("step %s: tsc read no source file of the project, so no type was checked", step.Name), nil
	}
	return "", nil
}
