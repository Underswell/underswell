package tdd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// parseNg reads the last group of a command line, --step-ng=test:<n> <n words>: what a run in the Node root takes in
// place of the test step for a project of the Angular CLI. Its words name the report as --output-file.
func (a *ObserverArgs) parseNg(args []string) error {
	n, err := strconv.Atoi(strings.TrimPrefix(args[0], "--step-ng=test:"))
	if !a.NodeRun || err != nil || args[0] != "--step-ng=test:"+strconv.Itoa(n) || n < 1 || n != len(args)-1 ||
		!strings.HasPrefix(args[1], "/") || !slices.Contains(args[1:], "--output-file="+a.Report) {
		return fmt.Errorf("expected a last --step-ng=test:<n> with n words that name the report, got %q", args[0])
	}
	a.Ng = slices.Clone(args[1:])
	return nil
}
