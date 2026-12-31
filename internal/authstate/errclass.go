package authstate

import (
	"errors"
	"fmt"
)

// ErrClass is the type of an error's innermost cause: all that is logged of an error that may hold a name, an address
// or a row.
func ErrClass(err error) string {
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return fmt.Sprintf("%T", err)
}
