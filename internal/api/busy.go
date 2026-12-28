package api

import "errors"

// ErrLandBusy: the project's target is being landed, or read for another submission, under Land's own exclusion
// (lanes delivery B): a land or an S2 create is refused before anything is read. It is told apart from a busy
// execution slot ("an attempt is already open"), with the same status.
var ErrLandBusy = errors.New("a land is in progress")
