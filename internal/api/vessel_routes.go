package api

import (
	"log/slog"
	"net/http"

	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/storage"
	"underswell/internal/vessel/wire"
)

// VesselJobBodyLimit is the body limit of POST /api/vessel/jobs: one inline file at its cap,
// wire.MaxFileInputBytes, as JSON base64 (4 bytes for every 3, the last 3 padded), plus
// VesselSpecBytes for the rest of the request. 2,446,680 bytes.
const VesselJobBodyLimit = (wire.MaxFileInputBytes+2)/3*4 + VesselSpecBytes

// VesselSpecBytes is the cap of a stored job's execution (migration 015: octet_length(spec) <=
// 1048576). A request without its file bytes encodes to no more than the execution it becomes.
const VesselSpecBytes = 1 << 20

// VesselRoutes are the UW Vessel routes of the Core API, which the server adds to the table: jobs is
// the job service (nil answers 503 on the writes), reads the uw_reader pool.
func VesselRoutes(jobs VesselJobs, reads *storage.ReaderDB, log *slog.Logger) []authweb.Route {
	return VesselRoutesOver(jobs, reads, nil, log)
}

// VesselRoutesOver is VesselRoutes with the runner listener's contact board, nil while the listener is off.
func VesselRoutesOver(jobs VesselJobs, reads *storage.ReaderDB, contacts VesselContacts, log *slog.Logger) []authweb.Route {
	r := storage.VesselReaderOf(reads)
	return vesselRoutes(&vesselHandler{handler: &handler{log: log}, jobs: jobs, reads: r, admin: r, contacts: contacts})
}

// vesselRoutes: a job is arbitrary command execution on the runner machine, so creating, cancelling and abandoning are
// a person's only (session or cli bearer; pm and agent get 403); reads accept any bearer, the runner and execution
// reads too.
func vesselRoutes(v *vesselHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: "/api/vessel/jobs", Auth: authweb.SessionOrBearer, Act: did.VesselJobMade, Handle: v.create, BodyLimit: VesselJobBodyLimit},
		{Method: http.MethodPost, Path: "/api/vessel/executions/{id}/cancel", Auth: authweb.SessionOrBearer, Act: did.VesselJobCancelled, Handle: v.cancel},
		{Method: http.MethodPost, Path: "/api/vessel/executions/{id}/abandon", Auth: authweb.SessionOrBearer, Act: did.VesselJobAbandoned, Handle: v.abandon},
		{Method: http.MethodGet, Path: "/api/vessel/runners", Auth: authweb.SessionOrAnyBearer, Handle: v.runners},
		{Method: http.MethodGet, Path: "/api/vessel/runners/{id}", Auth: authweb.SessionOrAnyBearer, Handle: v.runner},
		{Method: http.MethodGet, Path: "/api/vessel/executions", Auth: authweb.SessionOrAnyBearer, Handle: v.executions},
		{Method: http.MethodGet, Path: "/api/vessel/jobs/{id}", Auth: authweb.SessionOrAnyBearer, Handle: v.job},
		{Method: http.MethodGet, Path: "/api/tasks/{id}/vessel", Auth: authweb.SessionOrAnyBearer, Handle: v.taskJobs},
	}
}
