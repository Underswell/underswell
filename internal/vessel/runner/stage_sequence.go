package runner

import (
	"errors"
	"fmt"
)

// checkedJobStage closes the grants, chooses the stage, closes them again and
// validates the chosen path only after the final closure succeeded. Every failure
// returns an empty path.
func (r *Runner) checkedJobStage(closeAll func() error, choose func() (string, error), check func(string) error) (string, error) {
	if err := closeAll(); err != nil {
		return "", err
	}
	path, err := choose()
	if err = errors.Join(err, closeAll()); err != nil {
		return "", err
	}
	if err := check(path); err != nil {
		return "", err
	}
	return path, nil
}

// onlyJobStage reports whether the incoming listing names holds the stage of id.
// An empty listing is absent; only the single exact id is present. Any other
// listing is refused.
func (r *Runner) onlyJobStage(id string, names []string) (bool, error) {
	switch {
	case len(names) == 0:
		return false, nil
	case len(names) == 1 && names[0] == id:
		return true, nil
	}
	return false, fmt.Errorf("runner: the incoming directory holds %d unexpected entries", len(names))
}
