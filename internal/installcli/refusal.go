package installcli

import "errors"

// refusalError is a registration the installer refused, typed for the setup wizard: the message and the chain are the
// original error's.
type refusalError struct {
	kind string
	err  error
}

func (e refusalError) Error() string { return e.err.Error() }

func (e refusalError) Unwrap() error { return e.err }

// typedRefusal types err with a code of wizard.Refusals; nil stays nil.
func typedRefusal(kind string, err error) error {
	if err == nil {
		return nil
	}
	return refusalError{kind, err}
}

// RefusalKind is the code of err: other for anything untyped.
func RefusalKind(err error) string {
	var r refusalError
	if errors.As(err, &r) {
		return r.kind
	}
	return "other"
}

// seedRefused types an error of the recipe that has no code of its own as seed_failed.
func seedRefused(err error) error {
	if RefusalKind(err) != "other" {
		return err
	}
	return typedRefusal("seed_failed", err)
}
