package engine

import (
	"context"
	"fmt"
	"sync"

	"underswell/internal/storage"
)

// The engine has Config.Slots execution slots (0 is 1, at most storage.MaxSlots, the ceiling of
// migration 017); each workflow holds one from begin to its end, and its attempts open on that
// slot's number, so the database's per-slot index (017) holds the same rule. Each slot has its own
// signed-in CLI session per vendor.

// slotSet is the engine's execution slots: taken[i] is slot i+1. land is Land's own exclusion,
// outside the slots (beginLand).
type slotSet struct {
	mu    sync.Mutex
	taken [storage.MaxSlots]bool
	land  sync.Mutex
}

// ErrLandBusy: a land, or a submission between its target read and its create, holds Land's
// exclusion. It wraps storage.ErrAttemptOpen, so every caller answers it as a busy engine (refused
// before anything is asked).
var ErrLandBusy = fmt.Errorf("the project's target is being landed or read for a submission: %w", storage.ErrAttemptOpen)

// landHold is Land's hold: Land's own exclusion, no execution slot, and its place among the active
// work that Close waits for. release happens exactly once.
type landHold struct {
	e    *Engine
	once sync.Once
}

func (h *landHold) release() { h.once.Do(func() { h.e.busy.land.Unlock(); h.e.leave() }) }

// beginLand enters the engine for one land: one land at a time and never during a submission's
// target read (ErrLandBusy, before anything is asked), whatever the execution slots hold, and only
// after the start-up (lock, then recovery).
func (e *Engine) beginLand(ctx context.Context) (*landHold, error) {
	if err := e.enter(); err != nil {
		return nil, err
	}
	if !e.busy.land.TryLock() {
		e.leave()
		return nil, fmt.Errorf("engine: %w", ErrLandBusy)
	}
	h := &landHold{e: e}
	if err := e.start(ctx); err != nil {
		h.release()
		return nil, err
	}
	return h, nil
}

// holdTarget takes Land's exclusion for an S2 submission from its target read to its create, so no
// land moves the target in between (ErrLandBusy when a land holds it); the func it returns gives it
// back. A host submission has no target: nothing is taken.
func (e *Engine) holdTarget(s Submission) (func(), error) {
	if !s.fromVolume() {
		return func() {}, nil
	}
	if !e.busy.land.TryLock() {
		return nil, fmt.Errorf("engine: %w", ErrLandBusy)
	}
	return e.busy.land.Unlock, nil
}

// take takes the lowest free slot of the first n and returns its number, or 0 when all are taken.
func (s *slotSet) take(n int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < n && i < len(s.taken); i++ {
		if !s.taken[i] {
			s.taken[i] = true
			return i + 1
		}
	}
	return 0
}

// put frees slot n.
func (s *slotSet) put(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taken[n-1] = false
}

// held is the number of slots taken.
func (s *slotSet) held() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, t := range s.taken {
		if t {
			n++
		}
	}
	return n
}

// checkSlots refuses a Config.Slots outside 0..storage.MaxSlots.
func checkSlots(n int) error {
	if n < 0 || n > storage.MaxSlots {
		return fmt.Errorf("engine: Slots is %d; want 0 (one slot) to %d", n, storage.MaxSlots)
	}
	return nil
}

// slotCount is the number of execution slots: Config.Slots, or 1 when it is 0.
func (e *Engine) slotCount() int { return max(e.cfg.Slots, 1) }

// Result is how a background run ended: its settled Outcome, or the error Run would return.
type Result struct {
	Outcome Outcome
	Err     error
}

// Submitted carries the ids of the stored task and of its open attempt. Done receives the
// Result once, after the workflow's judgment and cleanup finish and its slot is free.
type Submitted struct {
	TaskID, AttemptID string
	Done              <-chan Result
}

// slot is one workflow's hold on the engine, from begin: its execution slot n (of e.busy) and its
// place among the active work that Close waits for. Each step happens exactly once, whatever
// calls it and however often.
type slot struct {
	e           *Engine
	n           int // the execution slot's number, from 1
	freed, left sync.Once
}

// free frees the execution slot: a new workflow may begin on it.
func (s *slot) free() { s.freed.Do(func() { s.e.busy.put(s.n) }) }

// release frees the slot, then leaves the engine's active work.
func (s *slot) release() {
	s.free()
	s.left.Do(s.e.leave)
}

// begin enters the engine for one workflow: one per execution slot (storage.ErrAttemptOpen when
// every slot is taken, before anything is asked), and only after the start-up (lock, then
// recovery). The slot it returns ends that.
func (e *Engine) begin(ctx context.Context) (*slot, error) {
	if err := e.enter(); err != nil {
		return nil, err
	}
	n := e.busy.take(e.slotCount())
	if n == 0 {
		e.leave()
		return nil, fmt.Errorf("engine: %w", storage.ErrAttemptOpen)
	}
	s := &slot{e: e, n: n}
	if err := e.start(ctx); err != nil {
		s.release()
		return nil, err
	}
	return s, nil
}

// background runs the workflow from its opened first attempt a with the context run; Done receives
// the Result once. The slot is freed before Done is sent, so a caller that receives Done can begin
// the next workflow at once; the verifier, its clean-up and the snapshot's destruction ran inside
// the workflow, so inside the slot. The engine's active work is left only after Done holds the
// Result, so Close still returns after it. The deferred release keeps a panic from leaving the slot
// taken.
func (e *Engine) background(run context.Context, a *attempt, s *slot) Submitted {
	done := make(chan Result, 1)
	go func() {
		defer s.release()
		out, err := e.workflow(run, a.task, a)
		s.free()
		e.work.Delete(a.task.ID)
		done <- Result{Outcome: out, Err: err}
		e.wake()
	}()
	return Submitted{TaskID: a.task.ID, AttemptID: a.id, Done: done}
}
