package sequencer

import (
	"context"

	"underswell/internal/storage"
)

// ownLandings are the landed tasks of this project's volume. A database keeps those of every project that the
// installation has served (one active project, switched); without this a plan of another project would be registered
// here, or its commit taken as this project's base.
func (s *Sequencer) ownLandings(ctx context.Context, all []storage.LandedTask) ([]storage.LandedTask, error) {
	volume := s.cfg.Project.ProjectVolume
	if volume == "" {
		return all, nil
	}
	var own []storage.LandedTask
	for _, task := range all {
		d, err := s.cfg.Reads.Decision(ctx, task.DecisionID)
		if err != nil {
			return nil, err
		}
		if d.Repository == "" || d.Repository == volume {
			own = append(own, task)
		}
	}
	return own, nil
}

// elsewhere says that the plan belongs to another project: it waits there until the installation is switched back.
func (s *Sequencer) elsewhere(p storage.StoredPlan) bool {
	return p.Project != "" && p.Project != s.cfg.Project.Project
}
