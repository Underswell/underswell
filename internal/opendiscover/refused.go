package opendiscover

import (
	"fmt"

	"underswell/internal/openimage"
)

// Refusal ends a job whose agent's turn does not count: what the turn did was set apart, not kept.
type Refusal struct {
	Why       error  // of the turn
	Container string // the name the turn's container had
	Apart     openimage.Apart
	Failed    error // why it was not set apart, nil: it was
}

func (r Refusal) Unwrap() error { return r.Why }

func (r Refusal) Error() string {
	id := r.Apart.ID[:min(12, len(r.Apart.ID))]
	said := fmt.Sprintf("this turn was refused: %v.", r.Why)
	if r.Failed != nil {
		said += fmt.Sprintf(" The turn's work is in the container %s (ID %s), which "+openimage.NotApart+": %v; nothing was removed. A later job may take it for unfinished work and keep it, so settle this before you open the project again: look with docker inspect %s, copy what you want with docker cp %s:%s <folder>, then remove it with docker rm --force --volumes %s.",
			r.Container, id, r.Failed, id, id, openimage.ProjectDir, id)
	} else {
		said += fmt.Sprintf(" Its changes are in no image of the project and not in Git; what was kept before it stays, and opening the project again goes on from there. The turn's work is kept in the container %s (ID %s); to look at it: docker cp %s:%s <folder>.",
			r.Apart.Name, id, id, openimage.ProjectDir)
	}
	if r.Apart.Running != nil {
		said += fmt.Sprintf(" It is not known to have stopped: %v.", r.Apart.Running)
	}
	return said
}
