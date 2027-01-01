package copilotrun

import (
	"io"

	"underswell/internal/streamwatch"
)

// OpenWatch judges an open turn, LoginWatch the question of a login.
func OpenWatch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, "open", model, kill)
}

func LoginWatch(r io.Reader, model string, kill func(streamwatch.Violation)) (streamwatch.Verdict, error) {
	return watch(r, "login", model, kill)
}
