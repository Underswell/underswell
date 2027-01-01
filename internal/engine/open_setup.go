package engine

import (
	"context"
	"io"
	"sync"
)

// setupStreamer takes the setup's record as the turn's stream begins, when the log still has its own beginning.
type setupStreamer struct {
	Streamer
	take func()
}

func (s setupStreamer) Follow(ctx context.Context, container string) (io.ReadCloser, error) {
	rd, err := s.Streamer.Follow(ctx, container)
	if err != nil {
		return nil, err
	}
	return &setupStream{ReadCloser: rd, take: s.take}, nil
}

type setupStream struct {
	io.ReadCloser
	take func()
	once sync.Once
}

func (s *setupStream) End() error { return endOf(s.ReadCloser) }

func (s *setupStream) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	if n > 0 {
		s.once.Do(s.take)
	}
	return n, err
}

// liveSetup is the setup's record as it reads now, nil when it was not read or the setup has not written it.
func (e *Engine) liveSetup(ctx context.Context, a *attempt) *SetupRecord {
	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), setupLimit)
	defer cancel()
	var unread error
	var stderr string
	rec := setupOf(a.runtime(), a.sel.model, func() string {
		logs, err := e.cfg.Docker.Run(own, nil, "logs", IdentityName(a.id))
		unread, stderr = err, logs.Stderr
		return stderr
	})
	if rec == nil || unread != nil || rec.Problem != "" && !setupEnded(a.runtime().Name(), stderr) {
		return nil
	}
	return rec
}
