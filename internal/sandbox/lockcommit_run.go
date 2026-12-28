package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LockCommitTimeout bounds one helper run, container creation to the last check; the removal runs on its own context.
const LockCommitTimeout = 2 * time.Minute

// lockRun is one run of the helper's commands. Each command's answer is read against a closed list: a command that fails, or
// answers anything else, refuses the commit naming its step, and no later command runs.
type lockRun struct {
	run  gitRunner
	p    lockPaths
	in   LockInput
	fail error
}

func (r *lockRun) do(step string, argv []string) string {
	if r.fail != nil {
		return ""
	}
	out, err := r.run(argv...)
	if err != nil {
		r.fail = fmt.Errorf("lock commit: %s: %w", step, err)
	}
	return out
}

func (r *lockRun) refuse(step, format string, a ...any) {
	if r.fail == nil {
		r.fail = fmt.Errorf("lock commit: %s: %s", step, fmt.Sprintf(format, a...))
	}
}

// empty is a command that answers nothing.
func (r *lockRun) empty(step string, argv []string) {
	if out := r.do(step, argv); r.fail == nil && out != "" {
		r.refuse(step, "unexpected answer %q", clip(out))
	}
}

// id is a command that answers one 40 character digest, which is want when want is not empty.
func (r *lockRun) id(step string, argv []string, want string) string {
	out := r.do(step, argv)
	l, ok := lockLine(out)
	if r.fail == nil && (!ok || !commitPattern.MatchString(l) || (want != "" && l != want)) {
		r.refuse(step, "got %q, want a 40 character digest %s", clip(out), want)
	}
	return l
}

// sum is a sha256sum of file that answers the lock's sha256.
func (r *lockRun) sum(step, file string) {
	out := r.do(step, r.p.sum(file))
	if r.fail != nil {
		return
	}
	if d, err := lockSum(out, file); err != nil || d != r.in.SHA256 {
		r.refuse(step, "got %q, want the lock's sha256 %s", clip(out), r.in.SHA256)
	}
}

// prepare reads the lock once into the helper's own /tmp, hashes that copy, and writes the lock commit's objects on a private
// index; it moves nothing in the worktree. It returns the tree and the commit.
func (r *lockRun) prepare() (string, string) {
	p, in := r.p, r.in
	r.id("head", p.head(), in.Head)
	if out := r.do("kind", p.kind()); r.fail == nil {
		l, ok := lockLine(out)
		size, found := strings.CutPrefix(l, "regular file ")
		if n, err := strconv.Atoi(size); !ok || !found || !lockSizeFormat.MatchString(size) || err != nil || n > LockMaxBytes {
			r.refuse("kind", "the lock source is not one regular file of 1 to %d bytes: %q", LockMaxBytes, clip(out))
		}
	}
	r.empty("take", p.take())
	r.sum("sum", p.Copy)
	r.id("blob", p.blob(), in.Blob)
	r.empty("seed", p.seed(in.Head))
	r.empty("put", p.put(in.Blob))
	tree := r.id("tree", p.tree(), "")
	commit := r.id("commit", p.commit(tree, in.Head, in.SHA256), "")
	if raw := r.do("cat", p.cat(commit)); r.fail == nil {
		if err := checkLockCommit(raw, tree, in.Head, in.SHA256); err != nil {
			r.refuse("cat", "%v", err)
		}
	}
	if raw := r.do("diff", p.diff(in.Head, commit)); r.fail == nil {
		if err := checkLockDiff(raw, in.Blob); err != nil {
			r.refuse("diff", "%v", err)
		}
	}
	return tree, commit
}

// lockCommit puts the lock at p.Source into the worktree and commits it on the agent's final commit in.Head. Before the step
// "move" nothing in the worktree has changed; a refusal after it leaves the head moved, and the attempt is failed by the caller.
func lockCommit(run gitRunner, p lockPaths, in LockInput) (LockResult, error) {
	if err := in.validate(); err != nil {
		return LockResult{}, err
	}
	r := &lockRun{run: run, p: p, in: in}
	tree, commit := r.prepare()
	r.empty("move", p.move(in.Head, commit))
	r.empty("write", p.write())
	r.sum("sum worktree", p.Work+"/"+LockFile)
	r.empty("index", p.index(commit))
	r.empty("clean", p.clean(commit))
	r.id("final", p.head(), commit)
	if r.fail != nil {
		return LockResult{}, r.fail
	}
	return LockResult{Commit: commit, Tree: tree}, nil
}

// LockCommit runs the lock-commit helper for attempt: it puts the lock held by volume lockVolume into the attempt's worktree
// and commits it on in.Head, as "Underswell prepare". It refuses a name already taken before any run, bounds the run by
// LockCommitTimeout, and removes the container through the one cleanup tool, checked, in every case: a result is never returned
// while the container is left, and a cancelled or timed-out run returns an error, never a result.
func (e *Engine) LockCommit(ctx context.Context, attempt, lockVolume, image string, in LockInput) (LockResult, error) {
	if err := in.validate(); err != nil {
		return LockResult{}, err
	}
	args, err := lockCommitArgv(attempt, lockVolume, image, in.Env, e.Checker)
	if err != nil {
		return LockResult{}, err
	}
	name := LockCommitContainer(attempt)
	ctx, cancel := context.WithTimeout(ctx, LockCommitTimeout)
	defer cancel()
	if taken, err := e.existing(ctx, "container", name); err != nil || len(taken) > 0 {
		return LockResult{}, stepErrorf("lock commit container", fmt.Errorf("the name %s is taken or unknown (%v)", name, err))
	}
	if _, err := e.docker(ctx, nil, args...); err != nil {
		found, unanswered := e.createdByThisStart(ctx, "container", name, attempt)
		if found {
			err = errors.Join(err, e.removeLockCommit(ctx, attempt, name))
		}
		return LockResult{}, stepErrorf("lock commit container", withUnanswered(err, unanswered))
	}
	res, err := lockCommit(e.runnerIn(ctx, &Sandbox{AttemptID: attempt, Container: name}), realLockPaths, in)
	rmErr := e.removeLockCommit(ctx, attempt, name)
	if err == nil && ctx.Err() != nil {
		err = fmt.Errorf("lock commit: the run ended with its context: %w", ctx.Err())
	}
	if err = errors.Join(err, rmErr); err != nil {
		return LockResult{}, err
	}
	return res, nil
}

// removeLockCommit removes the container outside a context that may have ended, and checks that it is gone.
func (e *Engine) removeLockCommit(ctx context.Context, attempt, name string) error {
	rctx, cancel := detached(ctx)
	defer cancel()
	if err := e.RemoveChecked(rctx, attempt, "rm", "--force", name); err != nil {
		return stepErrorf("lock commit container", fmt.Errorf("removing %s: %w", name, err))
	}
	if left, err := e.existing(rctx, "container", name); err != nil || len(left) > 0 {
		return stepErrorf("lock commit container", fmt.Errorf("%s is left or unknown after its removal (%v)", name, err))
	}
	return nil
}
