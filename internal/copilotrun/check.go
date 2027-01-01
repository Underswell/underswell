package copilotrun

import (
	"errors"
	"slices"
)

// CheckArgv refuses every command line that is not the launch's own.
func CheckArgv(launch, model string, v []string) error {
	want, err := Argv(launch, model)
	if err == nil && !slices.Equal(v, want) {
		err = errors.New("the command line is not the fixed launch")
	}
	return err
}
