package deliver

import "fmt"

// forward decides what becomes of the branch ref in the folder once tip is there. Only a
// strict fast-forward moves it. A branch that is not checked out is moved by move, the ref
// alone. The checked-out branch is moved when no tracked file is changed or staged and no
// filter program is configured: the work tree first, by a two-way read-tree that refuses to
// overwrite anything, then the branch with its old commit checked. Everything else leaves
// the branch and the files as they are.
func (d driver) forward(ref, tip string) (Result, error) {
	res := Result{Commit: tip}
	cur, err := commitAt(d.folder, "the folder", ref)
	switch {
	case err != nil:
		return res, err
	case cur == "":
		res.State = Unborn
	case cur == tip:
		res.State = Current
	case d.ancestor(tip, cur):
		res.State = Ahead
	case !d.ancestor(cur, tip):
		res.State = Diverged
	}
	if res.State != "" {
		return res, nil
	}
	head, err := d.folder.run("", "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return res, err
	}
	if head.exit != 0 || head.out != ref {
		return d.move(ref, tip, cur)
	}
	if res.State, err = d.obstacle(); err != nil || res.State != "" {
		return res, err
	}
	tree, err := d.folder.run("", "read-tree", "-m", "-u", cur, tip)
	if err != nil {
		return res, err
	}
	if tree.exit != 0 {
		res.State, res.Detail = Blocked, tree.said
		return res, nil
	}
	if _, err := step(d.folder, "move the branch", "update-ref", "-m", "underswell: fast-forward to "+tip, "HEAD", tip, cur); err != nil {
		return res, fmt.Errorf("%w; the files are at %s and the branch is not: git status shows it", err, tip)
	}
	res.State, res.Detail = Forwarded, cur
	return res, nil
}
