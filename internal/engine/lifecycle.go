package engine

import (
	"context"
	"errors"
	"fmt"
)

var errClosing = errors.New("engine: closed or closing")

// enter counts one operation (Start or Run) as active, or refuses it once closing began.
func (e *Engine) enter() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closing {
		return errClosing
	}
	e.active++
	return nil
}

func (e *Engine) leave() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.active--
	e.signalIdle()
}

// signalIdle, with e.mu held, wakes Close once closing began and nothing is active.
func (e *Engine) signalIdle() {
	if e.closing && e.active == 0 && !e.idleDone {
		e.idleDone = true
		close(e.idle)
	}
}

// ErrCloseRetained is returned by Close when it ran out of time while work was alive. The lock is
// then kept until the process ends and its dedicated connection drops.
var ErrCloseRetained = errors.New("engine: close ran out of time with work alive; the exclusion is kept until the process ends")

// Close ends the engine. New Start and Run calls are refused from the moment it begins. It waits
// for a start-up or an attempt in flight, including its teardown and settlement, and only then
// releases the exclusion, exactly once. If ctx ends first it returns an error wrapping
// ErrCloseRetained and the context's error, and the lock is never released by this engine
// afterwards: only the end of the process releases it. Calling it again after that returns the same
// error. Calling it again after a clean Close returns nil.
func (e *Engine) Close(ctx context.Context) error {
	e.mu.Lock()
	if e.retained {
		e.mu.Unlock()
		return ErrCloseRetained
	}
	e.closing = true
	e.signalIdle()
	idle := e.idle
	e.mu.Unlock()

	select {
	case <-idle:
	case <-ctx.Done():
		e.mu.Lock()
		if e.active > 0 { // work still alive: the lock stays with the process
			e.retained = true
			e.mu.Unlock()
			return fmt.Errorf("%w: %w", ErrCloseRetained, ctx.Err())
		}
		e.mu.Unlock()
	}

	e.mu.Lock()
	if e.retained {
		e.mu.Unlock()
		return ErrCloseRetained
	}
	release := !e.released && e.locked.Load()
	e.released = true
	e.mu.Unlock()
	if release {
		rctx, cancel := detached(ctx) // nothing is alive: an expired ctx must not leave the lock behind
		defer cancel()
		e.cfg.Exclusion.Release(rctx)
	}
	return nil
}
