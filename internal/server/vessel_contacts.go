package server

import (
	"time"

	"underswell/internal/api"
	"underswell/internal/vessel/listener"
)

// vesselContacts is the runner listener's contact board when --vessel-listen is set, else nil: the
// listener writes it, the Core API reads it, both in memory.
func vesselContacts(o Options) *listener.Contacts {
	if o.VesselListen == "" {
		return nil
	}
	return listener.NewContacts(time.Now)
}

// vesselBoard is the board as the Core API reads it: a nil interface, never a nil pointer, while the listener is off.
func vesselBoard(contacts *listener.Contacts) api.VesselContacts {
	if contacts == nil {
		return nil
	}
	return contacts
}
