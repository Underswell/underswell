package prep

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// forKind checks every source and gives those of the kinds, by name; two sources of one name are refused.
func forKind(src []Source, kinds ...string) ([]Source, error) {
	var out []Source
	seen := map[string]bool{}
	for _, s := range src {
		if err := s.check(); err != nil {
			return nil, err
		}
		if seen[s.Name] {
			return nil, errors.New("prep: two sources are named " + s.Name)
		}
		seen[s.Name] = true
		if slices.Contains(kinds, s.Kind) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Source) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// secretsOf are the credential values to redact: a pair for a user and password, the value alone for a token.
func secretsOf(src []Source) (secrets []string, pairs [][2]string) {
	for _, s := range src {
		switch {
		case s.Secret == "":
		case s.User != "":
			pairs = append(pairs, [2]string{s.User, s.Secret})
		default:
			secrets = append(secrets, s.Secret)
		}
	}
	return secrets, pairs
}

// SourcesRevision is what the key records of the sources: each name and revision, by name; empty without sources.
func SourcesRevision(src []Source) string {
	var parts []string
	for _, s := range src {
		parts = append(parts, s.Name+"@"+strconv.FormatInt(s.Revision, 10))
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

// withHosts gives the recipe's hosts with the sources' added; a mirror drops the public ones.
func withHosts(public []string, src []Source) []string {
	var out []string
	for _, s := range src {
		if s.Mode == "mirror" {
			public = nil
		}
	}
	out = append(out, public...)
	for _, s := range src {
		if h := s.Entry(); !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}
