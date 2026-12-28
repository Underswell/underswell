package api

import "errors"

// RefusedInput is ErrBadInput with its reason (console v2 S1g): why the product set takes no product for the sent
// input, or why this server cannot run the product it selects. It names only what the sent input holds and the server's
// image check, and goes back only to the account that sent the input.
type RefusedInput struct{ Detail string }

func (e *RefusedInput) Error() string { return ErrBadInput.Error() + ": " + e.Detail }

// Is makes every RefusedInput an ErrBadInput.
func (e *RefusedInput) Is(target error) bool { return target == ErrBadInput }

// refusedDetail is the reason of a refused input, or empty when the refusal carries none.
func refusedDetail(err error) string {
	var r *RefusedInput
	if errors.As(err, &r) {
		return r.Detail
	}
	return ""
}
