// Package pkgsource holds the company package sources of the dynamic sandbox.
package pkgsource

import (
	"errors"
	"slices"
)

// Source is one company package source as the owner defines it.
type Source struct {
	Name, Kind, URL, Mode string
	Patterns              []string
	Projects              []string
	CA                    string
	PrivateAddress        bool
	IPLiteral             bool
	Enabled               bool
}

// Check returns the first error in a source definition.
func (s Source) Check() error {
	if !nameForm.MatchString(s.Name) {
		return errors.New("name: invalid form")
	}
	if !slices.Contains(sourceKinds, s.Kind) {
		return errors.New("kind: unsupported selection")
	}
	if !slices.Contains(sourceModes, s.Mode) || (s.Kind == "image" && s.Mode != "mirror") {
		return errors.New("mode: unsupported selection")
	}
	if (s.Mode == "scoped") != (len(s.Patterns) > 0) {
		return errors.New("patterns: presence incompatible with mode")
	}
	if len(s.Patterns) > 64 || !distinct(s.Patterns) {
		return errors.New("patterns: invalid list")
	}
	for _, pattern := range s.Patterns {
		if !patternForm.MatchString(pattern) {
			return errors.New("patterns: invalid form")
		}
	}
	if len(s.Projects) > 64 || !distinct(s.Projects) {
		return errors.New("projects: invalid list")
	}
	for _, project := range s.Projects {
		if !projectForm.MatchString(project) {
			return errors.New("projects: invalid form")
		}
	}
	if err := checkURL(s.URL, s.IPLiteral); err != nil {
		return err
	}
	return checkCA(s.CA)
}
