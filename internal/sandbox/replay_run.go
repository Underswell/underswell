package sandbox

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// replay replays oldBase..final from the landing repository onto the worktree's HEAD, which must be head (lanes B). It
// refuses before any change when the worktree is not at head, the landing repository does not hold final, or final does
// not descend from oldBase. A conflict is aborted (the worktree is back at head) and reported by its paths. The source
// ref is deleted in every case.
func replay(run gitRunner, landingRepo, head, oldBase, final string) (ReplayResult, error) {
	for _, c := range []string{head, oldBase, final} {
		if !commitPattern.MatchString(c) {
			return ReplayResult{}, fmt.Errorf("replay: %q is not a 40-character commit digest", c)
		}
	}
	if oldBase == head {
		return ReplayResult{}, errors.New("replay: the head is the source's base: nothing to rebuild")
	}
	rev := func(r string) (string, error) {
		out, err := run(replayRevArgv(r)...)
		return strings.TrimSpace(out), err
	}
	if at, err := rev("HEAD"); err != nil || at != head {
		return ReplayResult{}, fmt.Errorf("replay: the worktree is at %q, not at the head %s (%v)", at, head, err)
	}
	if _, err := run(replayFetchArgv(landingRepo)...); err != nil {
		return ReplayResult{}, fmt.Errorf("replay: fetch the source candidate: %w", err)
	}
	defer run(replayDropRefArgv()...)
	if got, err := rev(ReplayRef); err != nil || got != final {
		return ReplayResult{}, fmt.Errorf("replay: the landing repository holds %q, not the source's final commit %s (%v)", got, final, err)
	}
	if _, err := run(replayAncestorArgv(oldBase, final)...); err != nil {
		return ReplayResult{}, fmt.Errorf("replay: %s does not descend from the source's base %s: %w", final, oldBase, err)
	}
	count := func(from, to string) (int, error) {
		out, err := run(replayCountArgv(from, to)...)
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(strings.TrimSpace(out))
	}
	n, err := count(oldBase, final)
	if err != nil || n == 0 {
		return ReplayResult{}, fmt.Errorf("replay: the source has %d commits to replay (%v)", n, err)
	}
	if _, pickErr := run(replayPickArgv(oldBase, final)...); pickErr != nil {
		out, err := run(replayConflictsArgv()...)
		if _, abortErr := run(replayAbortArgv()...); abortErr != nil || err != nil {
			return ReplayResult{}, fmt.Errorf("replay: %w (conflicts: %v, abort: %v)", pickErr, err, abortErr)
		}
		paths := strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
		if len(paths) == 0 {
			return ReplayResult{}, fmt.Errorf("replay: %w", pickErr)
		}
		return ReplayResult{Conflicts: paths}, nil
	}
	if got, err := count(head, "HEAD"); err != nil || got != n {
		return ReplayResult{}, fmt.Errorf("replay: %d commits on the head, want %d (%v)", got, n, err)
	}
	commit, err := rev("HEAD")
	if err != nil {
		return ReplayResult{}, fmt.Errorf("replay: %w", err)
	}
	return ReplayResult{Commit: commit}, nil
}
