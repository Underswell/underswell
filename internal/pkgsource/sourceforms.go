package pkgsource

import (
	"regexp"
	"slices"
)

var (
	sourceKinds = []string{"maven", "gradle-plugins", "nuget", "pypi", "npm", "cargo", "go", "image"}
	sourceModes = []string{"mirror", "additional", "scoped"}

	// Kinds lists the supported package source kinds.
	Kinds = slices.Clone(sourceKinds)
	// Modes lists the supported package source modes.
	Modes = slices.Clone(sourceModes)

	nameForm    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	projectForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	patternForm = regexp.MustCompile(`^[!-~]{1,200}$`)
)

func distinct(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

// ValidName reports whether name has the form of a source's name.
func ValidName(name string) bool { return nameForm.MatchString(name) }
