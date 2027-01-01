package openimage

import (
	"context"
	"slices"
	"strings"
)

// labelRefused names, on the hold of a refused turn, the container that could not be set apart.
const labelRefused = "uw.open.refused"

// HoldRefused holds what waits while that container is there under its name: no message and no start of the user
// takes this hold away before the container is gone or renamed. It is a volume of its own, so that a Stop neither
// replaces it nor is replaced by it.
func HoldRefused(ctx context.Context, do Command, job, container string) error {
	if _, err := refusedThere(ctx, do, job); err != nil {
		return err
	}
	_, err := do(ctx, "volume", "create", "--label="+labelHold+"="+job, "--label="+labelRefused+"="+container, job+".refused")
	return err
}

// refusedThere says whether that volume is there. Another's of the name is an error: it stays.
func refusedThere(ctx context.Context, do Command, job string) (bool, error) {
	out, err := do(ctx, "volume", "ls", "--quiet", "--filter", "name="+job+".refused")
	if err != nil {
		return false, unread("volume", job+".refused", err)
	}
	if !slices.Contains(strings.Fields(out), job+".refused") {
		return false, nil
	}
	return true, Volume(ctx, do, job+".refused", labelHold, job)
}

// ReleaseRefused is releaseRefused for a caller that leaves the hold of a Stop as it is.
func ReleaseRefused(ctx context.Context, do Command, job string) error {
	return releaseRefused(ctx, do, job)
}

// releaseRefused takes that hold away once its container is no longer there, and refuses while it is.
func releaseRefused(ctx context.Context, do Command, job string) error {
	there, err := refusedThere(ctx, do, job)
	if err != nil || !there {
		return err
	}
	has, err := labels(ctx, do, "volume", "inspect", "--format", "{{json .Labels}}", job+".refused")
	if err != nil {
		return unread("volume", job+".refused", err)
	}
	name := has[labelRefused]
	id, err := Container(ctx, do, name)
	if err != nil {
		return err
	}
	if id != "" {
		return &Refused{Sentence: "the container " + name + " of a refused turn is still there, and nothing goes on while it is: " +
			"look with docker inspect " + name + ", copy what you want with docker cp " + name + ":" + ProjectDir +
			" <folder>, then remove it with docker rm --force --volumes " + name + " (or keep it with docker rename " + name +
			" <another name>) and say it or open the project again; " + unchanged}
	}
	_, err = do(ctx, "volume", "rm", "--force", job+".refused")
	return err
}
