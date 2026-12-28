package engine

// The engine wakes the Planner sequencer at three of its four events: after a start (after
// recovery), after a workflow's Done frees the slot, and after a Land settles a landed result. The
// fourth, a flip to on, is the API's.

// wake tells the sequencer of an event; it must not block.
func (e *Engine) wake() {
	if e.cfg.Sequencer.Wake != nil {
		e.cfg.Sequencer.Wake()
	}
}

// wakeAfter wakes the sequencer after a start that returned no error, and returns err.
func (e *Engine) wakeAfter(err error) error {
	if err == nil {
		e.wake()
	}
	return err
}
