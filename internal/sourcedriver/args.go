// Package sourcedriver is uw-source, the trusted source-preparation driver. It runs in a one-shot
// container of the sandbox image with the project volume read-only at /source and the attempt's
// fresh work volume at /work, and materializes the pinned base there, detached, with its own
// complete history, before any agent, identity or verifier container starts.
package sourcedriver

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Args are the driver's two validated flags (it refuses every other argument).
type Args struct {
	Base      string // the pinned base: a full lower-case commit id
	TargetRef string // the configured full branch, refs/heads/<branch>
}

var (
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// branchPattern is the branch shape the review storage accepts (migration 005), with
	// git's own ref-name rules on top (ValidTargetRef).
	branchPattern = regexp.MustCompile(`^refs/heads/[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
)

const (
	baseFlag = "--base="
	refFlag  = "--target-ref="
)

// ParseArgs accepts exactly --base=<commit> and --target-ref=refs/heads/<branch>, each once,
// in either order. An error never quotes a value.
func ParseArgs(args []string) (Args, error) {
	var a Args
	var seenBase, seenRef bool
	for _, arg := range args {
		switch {
		case strings.HasPrefix(arg, baseFlag) && !seenBase:
			a.Base, seenBase = strings.TrimPrefix(arg, baseFlag), true
		case strings.HasPrefix(arg, refFlag) && !seenRef:
			a.TargetRef, seenRef = strings.TrimPrefix(arg, refFlag), true
		default:
			return Args{}, errors.New("uw-source accepts only --base=<commit> and --target-ref=<ref>, each once")
		}
	}
	switch {
	case !seenBase || !seenRef:
		return Args{}, errors.New("uw-source needs both --base and --target-ref")
	case !commitPattern.MatchString(a.Base):
		return Args{}, errors.New("--base is not a full lower-case commit id")
	case !ValidTargetRef(a.TargetRef):
		return Args{}, fmt.Errorf("--target-ref is not a full refs/heads/<branch> ref")
	}
	return a, nil
}

// ValidTargetRef says whether ref is a full refs/heads/<branch> ref that the driver, the review
// storage and git all accept. The server checks --project-ref with it.
func ValidTargetRef(ref string) bool {
	if !branchPattern.MatchString(ref) || strings.Contains(ref, "..") || strings.HasSuffix(ref, ".lock") {
		return false
	}
	for _, part := range strings.Split(strings.TrimPrefix(ref, "refs/heads/"), "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "-") {
			return false
		}
	}
	return true
}
