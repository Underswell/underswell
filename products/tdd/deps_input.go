package tdd

import (
	"encoding/json"
	"slices"

	"underswell/internal/evidence"
	"underswell/internal/product"
)

// KindReactDependencies names the React lander's dependency-change input in its refusals (slice 5).
const KindReactDependencies = "tdd-react-dependencies"

// ReactDependencies is the React lander's dependency-change input: the language react and the package manifests the agent may
// edit, with no expected files (a task asks for a code change or for a dependency change, never both).
type ReactDependencies struct {
	Version      int
	Language     string
	Dependencies []string
}

// reactDepsLock is the React lander's dependency-change declaration: the one root manifest and the one lock file npm writes.
func reactDepsLock() *product.DepsLock {
	return &product.DepsLock{Manifests: []string{"package.json"}, Lock: evidence.DependencyLockPath}
}

func (d ReactDependencies) validate() error {
	var ps problems
	ps.version(d.Version)
	if d.Language != "react" {
		ps.add("language must be react")
	}
	if len(d.Dependencies) == 0 {
		ps.add("dependencies name no manifest")
	}
	for i, m := range d.Dependencies {
		if !evidence.ManifestPathOK(m) {
			ps.add("dependency manifest %q is no clean package.json path", m)
		}
		if !slices.Contains(reactDepsLock().Manifests, m) {
			ps.add("dependency manifest %q is not one this product changes", m)
		}
		if slices.Contains(d.Dependencies[:i], m) {
			ps.add("dependency manifest %q is listed twice", m)
		}
	}
	return ps.err()
}

// DecodeReactDependencies reads the input strictly (decode), then checks it. A key spelled twice is refused whatever its case.
func DecodeReactDependencies(raw []byte) (ReactDependencies, error) {
	if err := noFoldedRepeat(raw); err != nil {
		return ReactDependencies{}, err
	}
	return decode[ReactDependencies](KindReactDependencies, raw)
}

// reactDepsOf reads the React lander's input as a dependency change when it names the key dependencies: that input is judged by
// DecodeReactDependencies alone (an error then is its refusal). Any other input is not a dependency change: false and no error.
func reactDepsOf(raw []byte) (ReactDependencies, bool, error) {
	var probe struct{ Dependencies json.RawMessage }
	if json.Unmarshal(raw, &probe) != nil || probe.Dependencies == nil {
		return ReactDependencies{}, false, nil
	}
	d, err := DecodeReactDependencies(raw)
	return d, true, err
}

// decodeReactLander is the React lander's input check: a dependency change or the expected files of ReactExpectedFiles.
func decodeReactLander(raw []byte) error {
	if _, isDeps, err := reactDepsOf(raw); isDeps {
		return err
	}
	_, err := DecodeReactExpectedFiles(raw)
	return err
}
