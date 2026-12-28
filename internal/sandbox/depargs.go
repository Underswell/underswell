package sandbox

import (
	"errors"
	"slices"
)

// withDeps is args with the flags of deps just before the one word before (a sandbox's image, a verifier's entry point).
func withDeps(args []string, before string, deps []DepMount, check MountChecker) ([]string, error) {
	flags, err := DepFlags(deps, check)
	if err != nil {
		return nil, err
	}
	i := slices.Index(args, before)
	if i < 0 || slices.Contains(args[i+1:], before) {
		return nil, errors.New("sandbox: not exactly one " + before + " in the arguments")
	}
	return slices.Concat(args[:i], flags, args[i:]), nil
}

// RunArgsDeps is RunArgs with the attempt's dependency mounts, named by the engine alone.
func RunArgsDeps(s Spec, deps []DepMount, check MountChecker) ([]string, error) {
	args, err := RunArgs(s, check)
	if err != nil {
		return nil, err
	}
	return withDeps(args, s.Image, deps, check)
}

// VerifierArgsDeps is VerifierArgs with the attempt's dependency mounts, before the entry point.
func VerifierArgsDeps(attemptID, image string, deps []DepMount, check MountChecker) ([]string, error) {
	args, err := VerifierArgs(attemptID, image, check)
	if err != nil {
		return nil, err
	}
	return withDeps(args, "--entrypoint=sleep", deps, check)
}

// VerifierArgsForDeps is VerifierArgsFor with the dependency mounts: VerifierArgsDeps with the /tmp of toolTmp.
func VerifierArgsForDeps(attemptID, image, toolTmp string, deps []DepMount, check MountChecker) ([]string, error) {
	args, err := VerifierArgsDeps(attemptID, image, deps, check)
	if err != nil {
		return nil, err
	}
	return withToolTmp(args, toolTmp)
}

// runArgsForDeps is RunArgsDeps with the /tmp of toolTmp.
func runArgsForDeps(s Spec, toolTmp string, deps []DepMount, check MountChecker) ([]string, error) {
	args, err := RunArgsDeps(s, deps, check)
	if err != nil {
		return nil, err
	}
	return withToolTmp(args, toolTmp)
}
