package wizard

import (
	"errors"
	"slices"
	"strings"
)

// Providers is the closed set of the provider names GET /wizard/state may say.
var Providers = []string{"claude", "codex", "opencode", "copilot"}

var errProviders = errors.New("the providers are not distinct names of claude, codex, opencode and copilot, separated by commas")

// ParseProviders reads the comma-separated names of the connected providers; "" is none. Anything else than distinct
// names of Providers is refused.
func ParseProviders(list string) ([]string, error) {
	names := []string{}
	if list == "" {
		return names, nil
	}
	for _, name := range strings.Split(list, ",") {
		if !slices.Contains(Providers, name) || slices.Contains(names, name) {
			return nil, errProviders
		}
		names = append(names, name)
	}
	return names, nil
}

// Connected sets the connected providers, before the server serves.
func (s *State) Connected(names []string) { s.providers = names }
