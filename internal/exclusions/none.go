package exclusions

import "errors"

// ErrNoneExcluded: a removal that names only packages that are not excluded; it is also ErrNotExcluded.
var ErrNoneExcluded = errors.New("none of the named packages is excluded")

// noneExcluded keeps the words of the refusal it wraps.
type noneExcluded struct{ error }

func (e noneExcluded) Unwrap() error      { return e.error }
func (noneExcluded) Is(target error) bool { return target == ErrNoneExcluded }
