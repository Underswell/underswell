package api

// The machines that open projects can run on. The reads have the guard of the open projects; everything that enters
// a machine or changes a record is the browser session's only. A key's content never comes here: only its path.

import (
	"context"
	"net/http"
	"underswell/internal/did"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/machines"
	"underswell/internal/openimage"
)

// Machines is what the routes do with the machines (machines.Service).
type Machines interface {
	List(ctx context.Context) ([]machines.View, error)
	Row(ctx context.Context, m machines.Machine) machines.View
	Name(id string) string // "" when there is no such machine
	Look(ctx context.Context, address, key string) (openimage.Entered, error)
	Add(ctx context.Context, name, address, key, fingerprint string) (machines.Machine, error)
	Check(ctx context.Context, id string) (machines.Machine, error)
	Accept(ctx context.Context, id, was, fingerprint string) (machines.Machine, error)
	Remove(ctx context.Context, id string) ([]string, bool, error)
	Copies(ctx context.Context, m machines.Machine) ([]string, bool)
}

type machineHandler struct {
	*handler
	machines Machines // nil: this server has none
}

func machineRoutes(h *machineHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: "/api/machines", Auth: authweb.SessionOrAnyBearer, Handle: h.listMachines},
		{Method: http.MethodPost, Path: "/api/machines", Auth: authweb.BrowserSession, Act: did.MachineAdded, Handle: h.addMachine},
		{Method: http.MethodPost, Path: "/api/machines/look", Auth: authweb.BrowserSession, Act: did.MachineLookedFor, Handle: h.lookMachine},
		{Method: http.MethodPost, Path: "/api/machines/{id}/check", Auth: authweb.BrowserSession, Act: did.MachineChecked, Handle: h.checkMachine},
		{Method: http.MethodPost, Path: "/api/machines/{id}/remove", Auth: authweb.BrowserSession, Act: did.MachineRemoved, Handle: h.removeMachine},
		{Method: http.MethodPost, Path: "/api/machines/{id}/fingerprint", Auth: authweb.BrowserSession, Act: did.MachineAccepted, Handle: h.acceptMachine},
	}
}

// machineThing is a machine as a line names it.
func machineThing(id, name string) did.Thing {
	return did.Thing{Kind: did.MachineThing, ID: id, Name: name}
}

func (h *machineHandler) listMachines(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	rows := []machines.View{}
	if h.machines != nil {
		var err error
		if rows, err = h.machines.List(r.Context()); err != nil {
			h.machineFailed(w, "list the machines", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": rows})
}
