package pkgsource

import (
	"errors"
	"fmt"
)

// ErrFileBehind: the revision was committed and the credential file could not be brought to match it; the next change
// of the credential replaces it (the digest check of the readers is still to come).
var ErrFileBehind = errors.New("the revision was recorded but the credential file does not match it")

// ErrSourceID: the source id is not a canonical lowercase UUID; nothing was locked, recorded or written. The lock key
// is the id's text, so one source must have one text (review of 2026-12-17, B2).
var ErrSourceID = fmt.Errorf("%w: the source id is not a canonical lowercase UUID", ErrRefused)

// ErrStaleStage: a refused change could not remove its staged credential file (the file in place is untouched).
var ErrStaleStage = errors.New("the staged credential file could not be removed")

func checkID(id string) error {
	if !idForm.MatchString(id) {
		return ErrSourceID
	}
	return nil
}

// behind names the source and the revision when the file step after a commit failed; the cause holds no value.
func behind(id string, got Stored, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: source %s revision %d: %v", ErrFileBehind, id, got.Revision, err)
}
