package storage

import "errors"

// Lanes delivery B (migration 017): an attempt opens on one of MaxSlots execution slots, each with
// its own signed-in CLI session per vendor. 017's partial unique index
// attempt_runs_one_open_per_slot keeps one open attempt per slot, and its CHECK
// attempt_runs_slot_range bounds the slot, so the database holds the ceiling whatever a caller asks.

// MaxSlots is 017's ceiling (CHECK attempt_runs_slot_range: slot BETWEEN 1 AND 2).
const MaxSlots = 2

// ErrNoSlot: the slot asked for is outside 1..MaxSlots; nothing was stored.
var ErrNoSlot = errors.New("no such execution slot")

// slotOf is the slot column's value for a slot asked for: 0 means slot 1, as 017's DEFAULT does. A
// slot outside 0..MaxSlots becomes -1, which 017's CHECK refuses (ErrNoSlot): the database decides.
func slotOf(slot int) int {
	switch {
	case slot == 0:
		return 1
	case slot < 0 || slot > MaxSlots:
		return -1
	}
	return slot
}

// slotRefused is true when 017's CHECK refused the slot of an open.
func slotRefused(err error) bool {
	code, constraint := pgErrorCode(err)
	return code == "23514" && constraint == "attempt_runs_slot_range"
}
