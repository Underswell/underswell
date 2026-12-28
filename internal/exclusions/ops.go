package exclusions

import (
	"context"
	"fmt"
	"slices"

	"underswell/internal/storage"
)

// Add leaves the named packages out of the project's preparation, besides the ones already out.
func (s Service) Add(ctx context.Context, project string, names []string, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, "owner command: exclude", by, func(have []string) ([]string, error) {
		if len(names) == 0 {
			return nil, ErrNoName
		}
		return storage.NormalExclusions(append(slices.Clone(have), names...))
	})
}

// Remove puts the named packages back; a name that is not excluded is refused and nothing is stored.
func (s Service) Remove(ctx context.Context, project string, names []string, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, "owner command: remove exclusion", by, func(have []string) ([]string, error) {
		if len(names) == 0 {
			return nil, ErrNoName
		}
		gone, err := storage.NormalExclusions(names)
		if err != nil {
			return nil, err
		}
		for _, n := range gone {
			if !slices.Contains(have, n) {
				return nil, fmt.Errorf("%w: %s", ErrNotExcluded, n)
			}
		}
		return slices.DeleteFunc(slices.Clone(have), func(n string) bool { return slices.Contains(gone, n) }), nil
	})
}

// Clear puts every package back.
func (s Service) Clear(ctx context.Context, project, reason string, by Actor) (Setting, error) {
	return s.change(ctx, project, reason, "owner command: clear exclusions", by, func([]string) ([]string, error) { return []string{}, nil })
}
