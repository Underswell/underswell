package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// sandboxExec is the program that applies the confinement profile to a step.
const sandboxExec = "/usr/bin/sandbox-exec"

// confineValue judges the value of one profile parameter or the program: an absolute path that is
// already clean, on one line, so that it can never be read as an option.
func confineValue(value string) error {
	line := func(r rune) bool { return r == 0 || r == 10 || r == 13 }
	if !filepath.IsAbs(value) || filepath.Clean(value) != value || strings.ContainsFunc(value, line) {
		return fmt.Errorf("%q is not an absolute clean path on one line", value)
	}
	return nil
}

// confineArgv is the argument list of a confined run: sandbox-exec with the embedded profile text,
// one -D for each parameter of confineParams in that order, then the program and its arguments.
// It takes no other profile, no other program to apply it and no way to run without it.
func confineArgv(values map[string]string, prog []string) ([]string, error) {
	if len(values) != len(confineParams) {
		return nil, fmt.Errorf("confinement takes exactly the parameters %v, got %d values", confineParams, len(values))
	}
	argv := []string{sandboxExec, "-p", confineProfile}
	for _, name := range confineParams {
		value, ok := values[name]
		if !ok {
			return nil, fmt.Errorf("confinement parameter %s is missing", name)
		}
		if err := confineValue(value); err != nil {
			return nil, fmt.Errorf("confinement parameter %s: %w", name, err)
		}
		argv = append(argv, "-D", name+"="+value)
	}
	if len(prog) == 0 {
		return nil, errors.New("there is no program to confine")
	}
	if err := confineValue(prog[0]); err != nil {
		return nil, fmt.Errorf("program: %w", err)
	}
	return append(argv, prog...), nil
}
