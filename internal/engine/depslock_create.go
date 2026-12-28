package engine

import "fmt"

// depsNoPorts is the reason a server that holds no lock ports gives for a dependency change.
const depsNoPorts = "this server cannot regenerate locks"

// depsAtCreate refuses by name, before anything is stored or run, a submission that asks for a dependency change when the engine holds
// no whole set of lock ports (a server without the dynamic sandbox sets none). A task that does not ask is not touched; an ask the
// engine itself refuses (a wrong list) still gets that refusal from the judge when the ports are whole.
func (e *Engine) depsAtCreate(s Submission) error {
	p, err := e.products().Select(s.ProductInput)
	if err != nil {
		return nil
	}
	if on, _ := depsMode(&attempt{prod: p, task: Task{ProductInput: s.ProductInput}}); !on || e.cfg.DepsLock.complete() {
		return nil
	}
	return fmt.Errorf("engine: %w: %s", ErrBadInput, depsNoPorts)
}
