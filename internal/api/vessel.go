package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"underswell/internal/storage"
	"underswell/internal/vessel/vesselstate"
	"underswell/internal/vessel/wire"
)

// VesselJobs is the Core API's port to UW Vessel jobs, the service of internal/vessel/jobs; nil is
// off and its write routes answer 503.
type VesselJobs interface {
	Create(ctx context.Context, j vesselstate.NewJob, createdBy string) (vesselstate.Created, error)
	// CancelJob and AbandonJob also give the execution's job, "" when it was not read.
	CancelJob(ctx context.Context, executionID string) (state, job string, err error)
	AbandonJob(ctx context.Context, executionID, reason string) (job string, err error)
	Interpret(v storage.VesselJobView) any
}

// VesselReads is the jobs' read port on uw_reader (storage.VesselReader).
type VesselReads interface {
	Job(ctx context.Context, jobID string) (storage.VesselJobView, bool, error)
	TaskJobs(ctx context.Context, taskID string) ([]storage.VesselJobView, error)
}

// VesselAdminReads is the runner and execution reads on uw_reader (storage.VesselReader): a token is its
// public id and dates, never its secret or digest.
type VesselAdminReads interface {
	ServerInstance(ctx context.Context) (string, error)
	Runners(ctx context.Context, at time.Time) ([]storage.VesselRunnerView, error)
	Runner(ctx context.Context, id string, at time.Time) (storage.VesselRunnerView, []storage.VesselTokenView, bool, error)
	Executions(ctx context.Context, q storage.VesselExecutionQuery) ([]storage.VesselExecutionView, error)
}

type vesselHandler struct {
	*handler
	jobs     VesselJobs
	reads    VesselReads
	admin    VesselAdminReads
	contacts VesselContacts
	now      func() time.Time
}

// answer maps a vessel refusal to its status: 400 invalid, 404 unknown, 409 settled or mismatched.
func (v *vesselHandler) answer(w http.ResponseWriter, what string, err error, ok any) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, ok)
	case errors.Is(err, vesselstate.ErrInvalid):
		refuse(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, vesselstate.ErrNotFound):
		refuse(w, http.StatusNotFound, "not found")
	case errors.Is(err, vesselstate.ErrAlready): // what a person reads stays; only the record tells the two apart
		refuse(w, http.StatusConflict, vesselstate.ErrConflict.Error())
	case errors.Is(err, vesselstate.ErrConflict):
		refuse(w, http.StatusConflict, err.Error())
	default:
		v.internal(w, what, err)
	}
}

func (v *vesselHandler) on(w http.ResponseWriter, r *http.Request) bool {
	if v.jobs == nil {
		refuse(w, http.StatusServiceUnavailable, "UW Vessel is off")
		return false
	}
	if id := r.PathValue("id"); id != "" && !wire.IsUUID(id) {
		refuse(w, http.StatusNotFound, "not found")
		return false
	}
	return true
}
