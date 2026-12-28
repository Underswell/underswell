package storage

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	nameRuns    = regexp.MustCompile("[-_.]+")
	packageForm = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$")
)

// The errors of the exclusions write port, defined where they are first used.
var (
	// ErrExclusionsMoved: the revision does not replace the project's latest revision, or the account is not the
	// owner's; nothing was stored.
	ErrExclusionsMoved = errors.New("the project exclusions moved: the revision does not replace the latest revision")
	// ErrExclusionsRefused: a name or the project breaks a check; nothing was stored.
	ErrExclusionsRefused = errors.New("project exclusions revision refused")
)

// NormalExclusions are the names in PEP 503 form (lower case, runs of - _ . one dash), sorted, without repeats; a name
// that is not a distribution name is refused.
func NormalExclusions(names []string) ([]string, error) {
	out := []string{}
	for _, n := range names {
		v := nameRuns.ReplaceAllString(strings.ToLower(strings.TrimSpace(n)), "-")
		if !packageForm.MatchString(v) {
			return nil, fmt.Errorf("%w: %q is not a package name", ErrExclusionsRefused, n)
		}
		out = append(out, v)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// exclusionError maps the insert's error: UW011 by its raise text.
func exclusionError(err error) error {
	if err == nil {
		return nil
	}
	switch sqlState, constraint := pgErrorCode(err); {
	case sqlState == "UW011" && (pgMessage(err) == notOwnerText || pgMessage(err) == notLatestText),
		sqlState == "23505" && strings.HasPrefix(constraint, "project_exclusions_"):
		return fmt.Errorf("%w: %v", ErrExclusionsMoved, pgMessage(err))
	case sqlState == "UW011" || sqlState == "23514" || sqlState == "23503" || sqlState == "22P02":
		return fmt.Errorf("%w: %v", ErrExclusionsRefused, pgMessage(err))
	}
	return fmt.Errorf("store project exclusions: %w", err)
}
