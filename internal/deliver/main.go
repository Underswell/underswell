package deliver

import (
	"context"
	"errors"
	"strings"

	"underswell/internal/sourcedriver"
)

const (
	refFlag   = "--ref="
	watchFlag = "--watch" // deliver, then again at every change of the volume's branch
	tipFlag   = "--tip"   // only print the volume's landed commit; the folder is not needed
)

// ParseArgs accepts --ref=refs/heads/<branch>, alone or after --watch or --tip, and answers
// the mode (empty for one delivery) and the ref. An error never quotes a value.
func ParseArgs(args []string) (mode, ref string, err error) {
	if len(args) == 2 && (args[0] == watchFlag || args[0] == tipFlag) {
		mode, args = args[0], args[1:]
	}
	if len(args) != 1 || !strings.HasPrefix(args[0], refFlag) {
		return "", "", errors.New("uw-deliver takes [--watch | --tip] --ref=refs/heads/<branch>")
	}
	ref = strings.TrimPrefix(args[0], refFlag)
	if !sourcedriver.ValidTargetRef(ref) {
		return "", "", errors.New("--ref is not a full refs/heads/<branch> ref")
	}
	return mode, ref, nil
}

// Deliver brings the landed commit of ref from the volume to the folder: the objects, then
// refs/underswell/<branch> with its old value checked, then the branch when forward allows it.
func Deliver(ctx context.Context, ps Paths, ref string, env []string) (Result, error) {
	d := newDriver(ctx, ps, env)
	tip, err := d.sourceTip(ref)
	if err != nil {
		return Result{}, err
	}
	if err := d.checkFolder(); err != nil {
		return Result{}, err
	}
	tracking := Tracking(ref)
	old, err := commitAt(d.folder, "the folder", tracking)
	if err != nil {
		return Result{}, err
	}
	branch, err := commitAt(d.folder, "the folder", ref)
	if err != nil {
		return Result{}, err
	}
	if err := d.bring(tip, old, branch); err != nil {
		return Result{}, err
	}
	if old != tip {
		if _, err := step(d.folder, "name the commit", "update-ref", "--no-deref", tracking, tip, old); err != nil {
			return Result{}, err
		}
	}
	return d.forward(ref, tip)
}
