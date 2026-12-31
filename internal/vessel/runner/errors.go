package runner

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnauthorized is a 401: the token expired or was revoked (awaiting_credential).
var ErrUnauthorized = errors.New("runner: the server refused the runner token")

// ErrStopped is a request after the client was stopped by a pinned instance mismatch: the token
// is never sent to that connection again.
var ErrStopped = errors.New("runner: this connection is stopped after a server instance mismatch")

// HTTPError is an answer other than 2xx, 401 and 5xx: final for the request that got it.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("runner: server answered %d: %s", e.Status, e.Body)
}

// Retryable reports an error that a retry with the same ids may cure: not a 401, not a refusal of the pin, not a final answer.
func Retryable(err error) bool {
	var h *HTTPError
	return err != nil && !errors.Is(err, ErrUnauthorized) && !errors.Is(err, ErrStopped) && !errors.Is(err, ErrPinMismatch) && !errors.Is(err, ErrPinMissing) && !errors.Is(err, ErrPinUnread) && !errors.Is(err, ErrPinChanged) && !errors.As(err, &h) && !errors.Is(err, context.Canceled)
}
