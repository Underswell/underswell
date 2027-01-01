package openimage

import (
	"context"
	"errors"
	"fmt"
)

// Apart is the container of a refused turn: it is kept for the person, under a name that no job looks at.
type Apart struct {
	ID      string // as its creation gave it
	Name    string // its new name, "" when it is not known to have been renamed
	Running error  // why it is not known to have stopped
}

// RefusedName begins, after the prefix, the name of every container that was set apart.
const RefusedName = "refused-"

// NotApart is in what the person reads when a refused turn's container could not be set apart.
const NotApart = "could not be set apart"

// SetApart stops the project's container and renames it, both by the ID that its creation gave: another container
// may have its name meanwhile. Its role and project are checked first. Nothing is removed, whatever fails, and the
// former ones stay.
func (d Docker) SetApart(ctx context.Context, id, project string) (Apart, error) {
	a := Apart{ID: id}
	has, err := labels(ctx, d.Output, "container", "inspect", "--format", "{{json .Config.Labels}}", id)
	if err != nil {
		return a, unread("container", id, err)
	}
	if !OpenRole(has["uw.role"]) || has[LabelProject] != "" && has[LabelProject] != project {
		return a, errors.New("it is not this project's container")
	}
	a.Running = d.Halt(ctx, id)
	name := d.name(RefusedName + project + "-" + id[:min(12, len(id))])
	if _, err := d.run(ctx, nil, "rename", id, name); err != nil {
		return a, fmt.Errorf("renaming it: %w", err)
	}
	a.Name = name
	return a, nil
}

// OpenRole says whether role is one that a project's container carries.
func OpenRole(role string) bool { return role == "open" || role == "open-job" }
