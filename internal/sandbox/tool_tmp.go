package sandbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// A product may give its sandbox and verifier containers a larger /tmp than the installation's (the Go observer's build
// cache and build directories outgrew 768 MiB). Only the /tmp flag changes: every other flag is the one RunArgs and
// VerifierArgs build, and the memory bound stays the installation's.

// ToolTmpfsFor is the /tmp in bytes of a tool container whose product asks for size: the installation's for "", else
// the larger of the installation's and size. size is "<n>m" or "<n>g", at least 768 MiB, and with the data tmpfs it
// stays under the installation's memory (CheckLimits).
func ToolTmpfsFor(size string) (int, error) {
	l := ToolLimits()
	if size == "" {
		return l.TmpfsBytes, nil
	}
	b := SizeBytes(size)
	if b < ToolTmpfsBytes {
		return 0, fmt.Errorf("tool /tmp %q: <n>m or <n>g, at least 768m", size)
	}
	l.TmpfsBytes = max(l.TmpfsBytes, int(b))
	if err := CheckLimits(l); err != nil {
		return 0, fmt.Errorf("tool /tmp %q: %w", size, err)
	}
	return l.TmpfsBytes, nil
}

// withToolTmp is args with its one /tmp flag of the installation's size given the size of toolTmp.
func withToolTmp(args []string, toolTmp string) ([]string, error) {
	tmpfs, err := ToolTmpfsFor(toolTmp)
	if err != nil {
		return nil, err
	}
	old := tmpfsFlag(ToolLimits().TmpfsBytes)
	i := slices.Index(args, old)
	if i < 0 || slices.Contains(args[i+1:], old) {
		return nil, errors.New("tool container: not exactly one /tmp flag of the installation's size")
	}
	out := slices.Clone(args)
	out[i] = tmpfsFlag(tmpfs)
	return out, nil
}

// runArgsFor is RunArgs with the /tmp of toolTmp.
func runArgsFor(s Spec, toolTmp string, check MountChecker) ([]string, error) {
	args, err := RunArgs(s, check)
	if err != nil {
		return nil, err
	}
	return withToolTmp(args, toolTmp)
}

// VerifierArgsFor is VerifierArgs with the /tmp of toolTmp.
func VerifierArgsFor(attemptID, image, toolTmp string, check MountChecker) ([]string, error) {
	args, err := VerifierArgs(attemptID, image, check)
	if err != nil {
		return nil, err
	}
	return withToolTmp(args, toolTmp)
}

// StartVerifier is StartVerifierFor with the installation's /tmp.
func (e *Engine) StartVerifier(ctx context.Context, attemptID, image string) (*Sandbox, error) {
	return e.StartVerifierFor(ctx, attemptID, image, "")
}
