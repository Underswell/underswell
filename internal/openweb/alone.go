package openweb

import (
	"context"
	"errors"
)

// ErrTaken: another one has the project alone.
var ErrTaken = errors.New("the project is already taken")

// Alone runs do while no job of the project's agent starts, for what must not work beside it: it is given only at
// rest (rest). The user's words that come meanwhile are kept, and are started when do has ended, however it ended.
func (s *Service) Alone(ctx context.Context, name string, do func(context.Context) error) error {
	if err := s.take(ctx, name); err != nil {
		return err
	}
	defer s.giveBack(context.WithoutCancel(ctx), name)
	return do(ctx)
}

// take sets the mark under s.mu, the lock of every start of a job.
func (s *Service) take(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.alone[name] {
		return ErrTaken
	}
	if err := s.rest(ctx, name); err != nil {
		return err
	}
	if s.alone == nil {
		s.alone = map[string]bool{}
	}
	s.alone[name] = true
	return nil
}

// giveBack starts what waits, once. A start that fails leaves the words stored: the next message starts them, and
// so will the next look of the clock (PO4 of B13, not made yet).
func (s *Service) giveBack(ctx context.Context, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.alone, name)
	s.goOn(ctx, name)
}
