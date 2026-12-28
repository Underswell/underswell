package tdd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
)

const tscProgram = "/node_modules/typescript/bin/tsc"

const referencesNote = " (tsconfig.json has project references: every referenced project is type checked, so errors the " +
	"start commit already has show here)"

// emitRefusal is a diagnostic line of tsc that refuses a build because it must emit: TypeScript before 5.6 has no
// "-b --noEmit" (TS5094), and a composite project that another one references may not disable emit (TS6310). A listed
// file name starts with "/", so it is never such a line.
var emitRefusal = regexp.MustCompile("(?m)^([^/ ].*[(][0-9]+,[0-9]+[)]: )?error TS(5094: Compiler option '--noEmit' " +
	"may not be used with '--build'|6310: Referenced project '.*' may not disable emit)[.][[:cntrl:]]?$")

// mustEmit reports whether the build without emit failed with such a diagnostic. A killed or timed out build did not.
func mustEmit(code int, out []byte) bool {
	return (code == 1 || code == 2) && emitRefusal.Match(out)
}

// Recorded limits; none of these was checked at all before. One project's build info can overwrite another's input.
// An application that imports a sibling's generated files by path sees the committed ones, or none. noCheck in
// another configuration file, or @ts-nocheck, is only visible in the approved diff, also in the three-phase workflow.

// isReactTypecheck reports whether step is the React command's typecheck.
func isReactTypecheck(step ObserverStep) bool {
	return len(step.Argv) == 5 && slices.Equal(step.Argv[1:], []string{tscProgram, "--noEmit", "-p", "."})
}

// typecheckReferences asks tsc whether dir's tsconfig.json has project references. shown is the exit code of a
// configuration tsc refuses, whose text goes to errOut. An error says that the answer could not be had.
func typecheckReferences(sys ObserverSystem, node, dir string, errOut io.Writer) (references bool, shown int, err error) {
	var out bytes.Buffer
	shown, err = sys.Run(dir, []string{node, tscProgram, "--showConfig", "-p", "."}, &out, &out)
	var config struct{ References []struct{ Path string } }
	switch {
	case err != nil:
		return false, shown, err
	case shown < 0:
		return false, shown, errors.New("tsc --showConfig was killed")
	case shown > 0: // the compile that follows shows the same refusal
		_, _ = errOut.Write(out.Bytes())
	case json.Unmarshal(out.Bytes(), &config) != nil:
		return false, shown, errors.New("the output of tsc --showConfig is not readable")
	}
	return len(config.References) > 0, shown, nil
}
