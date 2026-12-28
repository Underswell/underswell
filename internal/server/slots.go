package server

import (
	"fmt"

	"underswell/internal/storage"
)

// checkSlots bounds --slots (lanes delivery B): 1, the default, runs one attempt at a time as before B; 2 runs two,
// each on its own signed-in sessions, and is switched on later by its own owner answer. Another number stops the start:
// migration 017's CHECK allows slots 1 and 2 only (storage.MaxSlots).
func checkSlots(n int) error {
	if n < 1 || n > storage.MaxSlots {
		return fmt.Errorf("--slots must be between 1 and %d", storage.MaxSlots)
	}
	return nil
}
