package api

import (
	"context"
	"time"

	"underswell/internal/product"
	"underswell/internal/storage"
)

// Installation is what the console's reads show of this server: the project's target ref, the engine's slots, the
// product set the engine selects a task's product from, and the create's image check of a product (nil: every product
// runs). Its zero value shows one slot and no product.
type Installation struct {
	TargetRef string
	Volume    string // the project's volume, which with its name and TargetRef is the registration
	Slots     int
	Products  product.Set
	Runnable  func(product.Product) error
	// PlanEntries decodes a plan's entries from its approved review artifact with the sequencer's own decoder (console
	// v2 S4, the operations lanes); nil shows every open plan as unreadable.
	// LookedAt is the time of the loop's last look; nil, or false, is none.
	LookedAt func() (time.Time, bool)
	// ListensTo is the name of the one account Bosun listens to, the first; "" is none. The others' page says it.
	ListensTo   func(context.Context) (string, error)
	PlanEntries func(art storage.StoredReviewArtifact, approved, planID string) ([]PlanEntry, error)
}

// WithVolume names the project's volume.
func (i Installation) WithVolume(volume string) Installation {
	i.Volume = volume
	return i
}

// slots is the engine's number of slots: 1 unless the server says more.
func (i Installation) slots() int {
	if i.Slots < 1 {
		return 1
	}
	return i.Slots
}
