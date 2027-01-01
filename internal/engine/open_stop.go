package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// stopper stops the CLI of one turn whose stream is being read, once. One limit, restLimit, holds the stop,
// the reading of the rest and the kill.
type stopper struct {
	e       *Engine
	own     context.Context // the follower's: no cut ends it
	name    string          // the identity's container
	rd      io.Closer       // the follower
	cut     atomic.Bool
	once    sync.Once
	all     context.Context // ends with the limit
	end     context.CancelFunc
	timer   *time.Timer // gives up with time left for the kill
	expired chan struct{}
	mu      sync.Mutex
	over    error // why the rest was not read
	killing sync.Once
	killed  error
}

func (s *stopper) docker(ctx context.Context, args ...string) (string, error) {
	res, err := s.e.docker(ctx, args...)
	return strings.TrimSpace(res.Stdout), err
}

// kill kills the identity, once.
func (s *stopper) kill() error {
	s.killing.Do(func() { _, s.killed = s.docker(s.all, "kill", s.name) })
	return s.killed
}

func (s *stopper) giveUp(why error) {
	_ = s.rd.Close() // at once
	killed := s.kill()
	s.mu.Lock()
	if s.over == nil {
		s.over = errors.Join(why, killed)
	}
	s.mu.Unlock()
}

func (s *stopper) stop() {
	s.once.Do(func() {
		s.cut.Store(true)
		limit, most := restLimit, restLimit-restLimit/6
		s.all, s.end = context.WithTimeout(s.own, limit)
		work, done := context.WithTimeout(s.all, most)
		defer done()
		s.expired = make(chan struct{})
		s.timer = time.AfterFunc(most, func() {
			defer close(s.expired)
			s.giveUp(fmt.Errorf("the rest of the stream was not read in %v", limit))
		})
		out, err := s.docker(work, "exec", s.name, "sh", "-c", stopScript)
		switch {
		case err != nil: // an identity that has ended by itself takes no command, and needs none
			if running, unknown := s.docker(work, "inspect", "--format", "{{.State.Running}}", s.name); unknown != nil || running == "true" {
				s.giveUp(fmt.Errorf("the model's CLI could not be stopped: %w", err))
			}
		case out == notStarted:
			_ = s.kill()
		}
	})
}

// after is what is not known of the stream once the watch has returned.
func (s *stopper) after() error {
	s.once.Do(func() {}) // waits for a stop that is under way, and lets no other begin
	if !s.cut.Load() {
		return nil
	}
	defer s.end()
	if !s.timer.Stop() {
		<-s.expired
	}
	s.mu.Lock()
	unread := s.over
	s.mu.Unlock()
	if unread != nil {
		return unread
	}
	// A follower that ends while the CLI runs has not given the rest.
	if running, unknown := s.docker(s.all, "inspect", "--format", "{{.State.Running}}", s.name); unknown != nil || running == "true" {
		return errors.Join(errors.New("the stream ended before the identity did"), unknown, s.kill())
	}
	return nil
}
