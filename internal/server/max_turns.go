package server

import (
	"fmt"

	"underswell/internal/engine"
)

// checkMaxTurns refuses a turn count the engine would refuse at an attempt's launch, at the server's start
// instead.
func checkMaxTurns(n int) error {
	if n < 1 || n > engine.MaxTurnsCap() {
		return fmt.Errorf("--max-turns must be between 1 and %d", engine.MaxTurnsCap())
	}
	return nil
}
