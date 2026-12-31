package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"

	"underswell/internal/vessel/record"
	"underswell/internal/vessel/wire"
)

// The one rule of the server instance pin: before any hello a turn (the start, the startup preflight,
// the preflight on its own, a resolve, a server-lost) reads the slot and the connection file once,
// with readPin, and keeps that value. Every reply is compared with it (ask), and the file is not read
// again to decide; a file that changed since refuses a delivery or a new pin (unchanged).

// ErrPinMismatch is a hello answered by another server instance than the pinned one: discovery
// stops and the token is not sent to that connection again.
var ErrPinMismatch = errors.New("runner: the server instance id differs from the pinned one")

// ErrPinMissing is a held slot whose saved pin is gone: no server can be told from the pinned one,
// so nothing is sent and the slot stays.
var ErrPinMissing = errors.New("runner: the slot is held and no server instance is pinned; restore the connection's config.json")

// ErrPinUnread is a connection file that is there and does not read: nothing is sent.
var ErrPinUnread = errors.New("runner: the connection file does not read; restore the connection's config.json")

// ErrPinChanged is a connection file that changed during a turn: nothing is delivered or pinned.
var ErrPinChanged = errors.New("runner: the connection file changed since it was read; nothing is delivered or pinned")

// ErrIncompleteReply is a hello reply without a server instance id: neither another instance nor a
// pin to save.
var ErrIncompleteReply = errors.New("runner: the hello reply is incomplete: it names no server instance")

// pin is what one turn trusts: the pinned instance, empty when the runner may enroll (an empty slot
// and no pin), and the connection file's bytes as they were read.
type pin struct {
	instance string
	file     []byte
}

// readPin gives the turn's pin or a refusal for the slot the caller has read (the zero State: an
// empty slot).
func (r *Runner) readPin(ctx context.Context, st record.State) (pin, error) {
	file, k, err := r.rereadConn(ctx)
	if err != nil {
		return pin{}, fmt.Errorf("%w: %w", ErrPinUnread, err)
	}
	if st.Phase != "" && k.ServerInstanceID == "" {
		return pin{}, ErrPinMissing
	}
	return pin{k.ServerInstanceID, file}, nil
}

// passing reports a failure of the file system that a later read may not meet. A file that reads
// and is malformed, missing or changed is none.
func passing(err error) bool {
	var e syscall.Errno
	if !errors.As(err, &e) {
		return false
	}
	switch e {
	case syscall.EIO, syscall.EMFILE, syscall.ENFILE, syscall.ENOMEM, syscall.EAGAIN, syscall.EINTR, syscall.EBUSY, syscall.ESTALE, syscall.ETIMEDOUT:
		return true
	}
	return false
}

// reread repeats a local read while its failure is passing, with the pause of the ordinary loop
// (retry). Nothing is sent meanwhile.
func (r *Runner) reread(ctx context.Context, read func() error) error {
	wait, said := time.Second, false
	for {
		err := read()
		if !passing(err) {
			return err
		}
		if !said {
			said = true
			r.logf("a local read failed, it is tried again: %v", err)
		}
		pause(ctx, wait)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if wait *= 2; wait > time.Duration(r.Cfg.BackoffCapSeconds)*time.Second {
			wait = time.Duration(r.Cfg.BackoffCapSeconds) * time.Second
		}
	}
}

func (r *Runner) readSlot(ctx context.Context) (st record.State, ok bool, err error) {
	err = r.reread(ctx, func() error {
		st, ok, err = r.Store.Load()
		return err
	})
	return st, ok, err
}

func (r *Runner) rereadConn(ctx context.Context) (file []byte, k Conn, err error) {
	err = r.reread(ctx, func() error {
		file, k, err = r.Cfg.readConn()
		return err
	})
	return file, k, err
}

// ask says hello once and compares the reply with p. Another instance stops the client.
func (r *Runner) ask(ctx context.Context, p pin, msg wire.Hello) (wire.HelloReply, error) {
	h, err := r.Client.Hello(ctx, msg)
	switch {
	case err != nil:
		return h, err
	case h.ServerInstanceID == "":
		return h, ErrIncompleteReply
	case p.instance != "" && p.instance != h.ServerInstanceID:
		r.Client.Stop()
		r.logf("PINNED SERVER INSTANCE MISMATCH: pinned %s, answered %s; the token is not sent again", p.instance, h.ServerInstanceID)
		return h, ErrPinMismatch
	}
	return h, nil
}

// unchanged refuses when the connection file is no longer what p was read from.
func (r *Runner) unchanged(ctx context.Context, p pin) error {
	file, _, err := r.rereadConn(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || !bytes.Equal(file, p.file) {
		return ErrPinChanged
	}
	return nil
}
