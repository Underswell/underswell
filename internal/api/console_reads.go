package api

import (
	"context"
	"net/http"
	"time"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/storage"
)

// Console v2 S2 and S4: the reads of the model catalog, the model assignment's history and the operations lanes.
// They write nothing. The storage reads come with the owner import CR-IMPORT, which may land after these routes:
// find takes them from the readers by a type assertion, and until then the routes that need them answer 503.

// revisionReads is the settled read of the model assignment's history, as uw_reader (*storage.SettledReader).
type revisionReads interface {
	AssignmentRevisions(ctx context.Context, before int64, limit int, each func(a storage.StoredAssignment, prevID int64, accountID string)) error
}

// lanesReads are the settled reads of the operations lanes, as uw_reader (*storage.SettledReader).
type lanesReads interface {
	ConsolePlans(ctx context.Context) ([]storage.StoredPlan, error)
	ConsoleEntryTasks(ctx context.Context, planID string) ([]storage.PlanEntryTask, error)
	RebuildsFrom(ctx context.Context, sourceTaskID string) ([]storage.Rebuild, error)
	SwitchFlips(ctx context.Context, project string, limit int) ([]storage.StoredSwitchFlip, error)
}

// openAttempts is the progress port's read of the attempts open on each slot (*storage.ProgressReader).
type openAttempts interface {
	OpenAttempts(ctx context.Context) ([]storage.Progress, error)
}

// reportReads are the settled reads of the reports, as uw_reader (*storage.SettledReader): one project's records whose
// event time is in [from, to).
type reportReads interface {
	ReportTasks(ctx context.Context, project string, from, to time.Time) ([]storage.Task, error)
	ReportAttempts(ctx context.Context, project string, from, to time.Time) ([]storage.SettledAttempt, error)
	ReportVerdicts(ctx context.Context, project string, from, to time.Time, ofSettled bool) ([]storage.StoredVerdict, error)
	ReportDecisions(ctx context.Context, project string, from, to time.Time) ([]storage.StoredDecision, error)
	ReportLandings(ctx context.Context, project string, from, to time.Time) ([]storage.StoredLandingResult, error)
}

type readsHandler struct {
	*handler
	revs revisionReads // each nil until its reader has the read
	ops  lanesReads
	open openAttempts
	reps reportReads
	bos  bosunReads
}

// find takes the reads the settled reader and the progress reader have.
func (h *readsHandler) find(settled, progress any) *readsHandler {
	h.revs, _ = settled.(revisionReads)
	h.ops, _ = settled.(lanesReads)
	h.open, _ = progress.(openAttempts)
	h.reps, _ = settled.(reportReads)
	h.bos, _ = settled.(bosunReads)
	return h
}

// unavailable answers a console read whose storage read is not on this main yet.
func unavailable(w http.ResponseWriter) {
	refuse(w, http.StatusServiceUnavailable, "this read is not available on this installation yet")
}

// Paths of the console reads.
const (
	CatalogPath   = "/api/models/catalog"
	RevisionsPath = "/api/model-assignment/revisions"
	LanesPath     = "/api/operations/lanes"
	SummaryPath   = "/api/reports/summary"
	RecordsPath   = "/api/reports/records"
	PhasesPath    = "/api/reports/phases"
)

func consoleReadRoutes(h *readsHandler) []authweb.Route {
	return append([]authweb.Route{
		{Method: http.MethodGet, Path: CatalogPath, Auth: authweb.SessionOrAnyBearer, Handle: h.catalog},
		{Method: http.MethodGet, Path: RevisionsPath, Auth: authweb.SessionOrBearer, Handle: h.revisions},
		{Method: http.MethodGet, Path: LanesPath, Auth: authweb.SessionOrAnyBearer, Handle: h.lanes},
		{Method: http.MethodGet, Path: SummaryPath, Auth: authweb.SessionOrBearer, Handle: h.reportSummary},
		{Method: http.MethodGet, Path: RecordsPath, Auth: authweb.SessionOrBearer, Handle: h.reportRecords},
		{Method: http.MethodGet, Path: PhasesPath, Auth: authweb.SessionOrBearer, Handle: h.reportPhases},
	}, bosunRoutes(h)...)
}

func (h *readsHandler) catalog(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	writeJSON(w, http.StatusOK, catalogJSON(h.runtimes))
}
