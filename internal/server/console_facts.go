package server

import (
	"context"
	"time"
	"underswell/internal/api"
	"underswell/internal/engine"
	"underswell/internal/product"
	"underswell/internal/sequencer"
	"underswell/internal/storage"
)

// ConsoleFacts are what the console's reads show of this server: the product set the engine selects from, the sandbox
// image of its create check, and its slots. Optional: the zero value shows no product and one slot. (A field of Config,
// so that server.go keeps the lines that findings cite.) Scratch is the /tmp size of a tool container in force, which a
// stored sandbox settings revision replaces; nil keeps no value.
type ConsoleFacts struct {
	Products     product.Set
	SandboxImage string
	Slots        int
	// Dynamic is the engine's dynamic sandbox: a profile it composes an image for needs no approved server image.
	Dynamic *engine.Dynamic
	Scratch *ScratchSetting
	// OpenProjects is what the open projects' routes act on; optional.
	OpenProjects api.OpenProjects
	// Machines is what the machines' routes act on; optional.
	Machines api.Machines
	// Models is what the routes of the list of models need beside the database.
	Models api.ModelPorts
	// LookedAt is the time of Bosun's last look; optional.
	LookedAt func() (time.Time, bool)
	// ListensTo is the name of the account Bosun listens to; optional.
	ListensTo func(context.Context) (string, error)
	Bosun     *bosun // nil: no Bosun; the message route then says that it is not ready
}

// installation is the API's view of f for a project whose target ref is ref; its image check is the create's own.
func (f ConsoleFacts) installation(ref string) api.Installation {
	return api.Installation{TargetRef: ref, Slots: f.Slots, Products: f.Products,
		Runnable:    func(p product.Product) error { return engine.TaskImageRefusal(f.Dynamic, p, f.SandboxImage) },
		PlanEntries: planEntries, // The lanes as the sequencer reads them
		LookedAt:    f.LookedAt, ListensTo: f.ListensTo}
}

// planEntries is the sequencer's own decoder of a plan (sequencer.Source): each entry's label, the plan's lane and the
// entries it comes after.
func planEntries(art storage.StoredReviewArtifact, approved, planID string) ([]api.PlanEntry, error) {
	entries, err := sequencer.Source(art, approved, planID)
	if err != nil {
		return nil, err
	}
	out := make([]api.PlanEntry, len(entries))
	for i, e := range entries {
		out[i] = api.PlanEntry{Label: e.Label, Lane: e.Lane, After: e.After}
	}
	return out, nil
}
