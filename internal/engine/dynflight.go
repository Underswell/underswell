package engine

import (
	"context"

	"underswell/internal/evidence"
)

// claim makes the caller the one that prepares for id (project/key): a caller that finds the id in progress waits for its
// end, or for ctx, and looks again. A cancelled context is read at every turn and again before the lead is given, so a
// caller that was cancelled never leads.
func (d *Dynamic) claim(ctx context.Context, id string) (*flight, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d.mu.Lock()
		w := d.flights[id]
		if w == nil {
			if err := ctx.Err(); err != nil {
				d.mu.Unlock()
				return nil, err
			}
			f := &flight{done: make(chan struct{})}
			if d.flights == nil {
				d.flights = map[string]*flight{}
			}
			d.flights[id] = f
			d.mu.Unlock()
			return f, nil
		}
		d.mu.Unlock()
		if d.onWait != nil {
			d.onWait()
		}
		select {
		case <-w.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// release ends the leader's flight, whatever way it ended: every waiter looks again.
func (d *Dynamic) release(f *flight, id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.flights, id)
	close(f.done)
}

// cached is this process's record of id, if it holds one.
func (d *Dynamic) cached(id string) (evidence.DependencyPreparation, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rec, ok := d.done[id]
	return rec, ok
}

// remember keeps the record of id for the next task, which checks it again before it uses it.
func (d *Dynamic) remember(id string, rec evidence.DependencyPreparation) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done == nil {
		d.done = map[string]evidence.DependencyPreparation{}
	}
	d.done[id] = rec
}

// forget drops the record of id: its volume failed the check.
func (d *Dynamic) forget(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.done, id)
}
