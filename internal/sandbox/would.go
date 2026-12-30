package sandbox

import (
	"context"
	"fmt"
)

// ReadWould reads what a landing of the candidate would bring. It writes nothing and judges nothing. Every failure is
// ErrWouldNotRead.
func (e *Engine) ReadWould(ctx context.Context, req ReviewRequest) (WouldRead, error) {
	out, err := e.readWould(ctx, req)
	if err != nil {
		return WouldRead{}, err
	}
	s, ok := ParseWould(out)
	if !ok {
		return WouldRead{}, fmt.Errorf("%w: the reader's answer is not whole", ErrWouldNotRead)
	}
	return s, nil
}
