package openweb

import (
	"context"
	"errors"
	"slices"

	"underswell/internal/openimage"
)

// Why the project is not given alone: the first of these that holds.
var (
	ErrWorks    = errors.New("the project's agent works")
	ErrUnkept   = errors.New("an earlier job left work that no image holds yet")
	ErrWords    = errors.New("words wait for the project's agent")
	ErrAsks     = errors.New("the project's agent asks the user something")
	ErrNotKnown = errors.New("it is not known whether the project's agent asks something")
)

// ended: it works no more.
func (j job) ended() bool { return j.status == "exited" || j.status == "dead" }

// rest is nil when the project's agent is at rest: no job runs or is followed, no work of one is left out of the
// images, no words wait and the newest image says that the agent asks nothing. s.mu is held.
func (s *Service) rest(ctx context.Context, name string) error {
	if s.follows[name] != nil {
		return ErrWorks
	}
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	// The job and its container first: a job that ended has its image, which is then the newest one read.
	j, err := s.job(ctx, name)
	if err != nil {
		return err
	}
	if j.id != "" && !j.ended() {
		return ErrWorks
	}
	// A turn's container outlives only a job that could not keep it, or runs one that a terminal started.
	prefix := s.Docker.Prefix
	if prefix == "" {
		prefix = "uw-open-"
	}
	left, err := openimage.Container(ctx, s.Docker.Output, prefix+"attempt-"+name)
	if err != nil {
		return err
	} else if left != "" {
		return ErrUnkept
	}
	images, err := s.images(ctx, name)
	if err != nil {
		return err
	}
	waiting, err := s.pending(ctx, name)
	if err != nil {
		return err
	} else if slices.ContainsFunc(waiting, func(m openimage.Message) bool { return !m.Noticed }) { // no agent gets a noticed one
		return ErrWords
	}
	// The job once more: one that came or changed meanwhile may have made a newer image.
	if now, err := s.job(ctx, name); err != nil {
		return err
	} else if now.id != j.id || now.status != j.status {
		return ErrWorks
	}
	switch images[len(images)-1].Asks {
	case openimage.AsksNo:
		return nil
	case openimage.AsksYes:
		return ErrAsks
	}
	return ErrNotKnown
}
