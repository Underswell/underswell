package exclusions

import (
	"context"
	"fmt"
	"slices"

	"underswell/internal/storage"
)

// Add leaves the named packages out of the project's preparation, besides the ones already out.
func (s Service) Add(ctx context.Context, project string, names []string, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, by.reasonOr("owner command: exclude", "excluded in the console"), by, func(_ int64, have []string) ([]string, error) {
		if len(names) == 0 {
			return nil, ErrNoName
		}
		return storage.NormalExclusions(append(slices.Clone(have), names...))
	})
}

// Remove puts the named packages back; a name that is not excluded is refused and nothing is stored.
func (s Service) Remove(ctx context.Context, project string, names []string, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, by.reasonOr("owner command: remove exclusion", "exclusion removed in the console"), by, func(_ int64, have []string) ([]string, error) {
		if len(names) == 0 {
			return nil, ErrNoName
		}
		gone, err := storage.NormalExclusions(names)
		if err != nil {
			return nil, err
		}
		absent := slices.DeleteFunc(slices.Clone(gone), func(n string) bool { return slices.Contains(have, n) })
		switch {
		case len(absent) == len(gone):
			return nil, noneExcluded{fmt.Errorf("%w: %s", ErrNotExcluded, absent[0])}
		case len(absent) > 0:
			return nil, fmt.Errorf("%w: %s", ErrNotExcluded, absent[0])
		}
		return slices.DeleteFunc(slices.Clone(have), func(n string) bool { return slices.Contains(gone, n) }), nil
	})
}

// ClearSeen is Clear for a page: it changes nothing unless the project's revision is still the one the page showed (0 for none).
func (s Service) ClearSeen(ctx context.Context, project string, seen int64, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, by.reasonOr("owner command: clear exclusions", "exclusions cleared in the console"), by,
		func(cur int64, _ []string) ([]string, error) {
			if cur != seen {
				return nil, storage.ErrExclusionsMoved
			}
			return []string{}, nil
		})
}

// reasonOr is the reason stored when none was given: a browser's change names no command.
func (by Actor) reasonOr(host, console string) string {
	if by.Via == "session" {
		return console
	}
	return host
}

// Clear puts every package back.
func (s Service) Clear(ctx context.Context, project, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, by.reasonOr("owner command: clear exclusions", "exclusions cleared in the console"), by, func(int64, []string) ([]string, error) { return []string{}, nil })
}
