package openweb

import (
	"context"
	"errors"
)

// AtRest says whether the project's agent is at rest, by the one predicate (rest.go): nothing runs, nothing
// is followed, no words wait and it asks nothing. Not known is not at rest; a read that failed is an error.
func (s *Service) AtRest(ctx context.Context, name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.rest(ctx, name)
	for _, why := range []error{ErrWorks, ErrUnkept, ErrWords, ErrAsks, ErrNotKnown} {
		if errors.Is(err, why) {
			return false, nil
		}
	}
	return err == nil, err
}
