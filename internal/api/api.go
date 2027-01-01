// Package api is the thin API of step 1 (it is what the console of C7 calls). Its routes live in
// the one route table of internal/authweb, behind the same guard, and every one needs a session or
// a bearer token.
//
//	POST /api/tasks create a task on the fixture and start its attempt GET /api/tasks/{id} read a
//	task GET /api/runs/{id} the run view of an attempt (data-flow contract row 14) POST
//	/api/tasks/{id}/runs the explicit run of an existing task GET /api/tasks/{id}/candidate, POST
//	/api/tasks/{id}/decisions, GET /api/decisions/{id}
//	                      the review and the owner's decision of step 5 (review.go)
//	POST /api/decisions/{id}/land the explicit land request (land.go) POST /api/decisions/{id}/export the owner's
//	export of a landed decision (export.go)
//
// Writes go through the narrow Starter port only: this package never holds a database handle of the
// engine (guard: internal/guards/api_port.go). Reads go through the uw_reader pool. It is the one
// package the progress port is allowed in, because the run view shows "running" while an attempt is
// open; a result is read only through storage.SettledReader.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"

	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/exclusions"
	"underswell/internal/models"
	"underswell/internal/position"
	"underswell/internal/storage"
)

// Project is the one project a task may name in step 1: the fixture, at its base commit (data-flow
// contract row 2). Under S2 (FromVolume) BaseCommit is only the bootstrap base: a create names its
// own base, which the engine compares with the project's target ref at task start.
type Project struct {
	Name, BaseCommit string
	FromVolume       bool
}

// ErrStaleTarget is an S2 create whose base is not the commit of the project's target ref; no
// attempt opened. The starter wraps the engine's refusal with it.
var ErrStaleTarget = errors.New("the project's target ref is not at the submitted base commit")

// ErrUnexpectedMetadata is an S2 create on a project repository whose raw metadata the target read
// refused; no attempt opened. The answer never names the refused path: the engine log does. The
// starter wraps the engine's refusal with it.
var ErrUnexpectedMetadata = errors.New("the project repository holds unexpected metadata")

// ErrBadInput is a create whose product input the product refuses; nothing was created. The starter
// wraps the engine's refusal with it.
var ErrBadInput = errors.New("the product refuses the task's product input")

// NewTask is what a create asks the engine to store and run.
type NewTask struct {
	Project, BaseCommit, Instruction, CreatedBy string
	ProductInput                                []byte // the product input as sent, nil for none
}

// Created holds the ids of the stored task and of its open attempt.
type Created struct{ TaskID, AttemptID string }

// ErrNotRunnable is an explicit run of a task that has no step to start (it failed, it is
// complete, or its last phase waits for its verdict); no attempt opened. The starter wraps the
// engine's refusal with it.
var ErrNotRunnable = errors.New("the task has no step to start")

// NotRunnableAs is ErrNotRunnable said with the state of the task, in a user's words.
type NotRunnableAs string

func (s NotRunnableAs) Error() string { return "the task is " + string(s) }

// Is makes it an ErrNotRunnable.
func (s NotRunnableAs) Is(target error) bool { return target == ErrNotRunnable }

// ContinueTask is what an explicit run asks the engine to continue: the stored task's id,
// instruction and product input, and the account that asks.
type ContinueTask struct {
	TaskID, Instruction, RunBy string
	ProductInput               []byte // the stored task's product input, nil for none
	Landing                    bool   // the stored task has a landing target
	BaseCommit                 string // the stored task's base: where a failed task's run again reads the target from
}

// Starter is the narrow write port: create a task and start its attempt, or run an existing task's
// next phase. A refusal because an attempt is open wraps storage.ErrAttemptOpen.
type Starter interface {
	CreateAndStart(ctx context.Context, t NewTask) (Created, error)
	Continue(ctx context.Context, t ContinueTask) (Created, error)
}

// Config is what the composition gives the API. Every field is required.
type Config struct {
	Starter Starter
	Reads   *storage.ReaderDB // connected as uw_reader
	// Decisions is the uw_ledger pool of the one decision write port.
	Decisions *storage.DecisionDB
	// Landings is the engine's explicit land request.
	Landings Landings
	// Exports is the engine's export request.
	Exports Exports
	Project Project
	Log     *slog.Logger
	// Wake is the Planner sequencer's wake after a stored flip to on.
	Wake func()
	// Keys are the unit's model assignment keys and Runtimes the runtimes an entry may name.
	Keys     []models.Key
	Runtimes []string

	// SignedIn are the providers with a sign-in record; nil: the catalog does not tell it.
	SignedIn []string

	// Installation is what the console's reads show of this server; optional.
	Installation Installation
	// SandboxSink takes the sandbox settings' value after a stored revision, and SandboxFacts is the engine's last
	// measure; both optional: nil is no sink and nothing measured.
	SandboxSink  SandboxSink
	SandboxFacts SandboxFacts
	// OpenProjects is what the open projects' routes act on; optional: nil is none.
	OpenProjects OpenProjects
	// Machines is what the machines' routes act on; optional: nil is none.
	Machines Machines
	// Default is what a job with no stored model entry runs on; nil for none.
	Default *ModelDefault
	// Models is what the routes of the list of models need beside the database.
	Models ModelPorts
}

type tasks interface {
	Task(ctx context.Context, id string) (storage.Task, error)
	RecentTasks(ctx context.Context, project string, limit int) ([]storage.RecentTask, error)
}

type settled interface {
	Attempt(ctx context.Context, id string) (storage.SettledAttempt, error)
	Ledger(ctx context.Context, id string) ([]storage.LedgerRecord, error)
	Verdict(ctx context.Context, id string) (storage.StoredVerdict, error)
	FinalAttempt(ctx context.Context, taskID string) (storage.SettledAttempt, error)
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
	ReviewArtifact(ctx context.Context, attemptID string) (storage.StoredReviewArtifact, error)
	Decision(ctx context.Context, id string) (storage.StoredDecision, error)
	TaskDecision(ctx context.Context, taskID string) (storage.StoredDecision, error)
	LandingResult(ctx context.Context, decisionID string) (storage.StoredLandingResult, error)
	NewestLandedCommit(ctx context.Context, project string) (string, error)
	RebuildOf(ctx context.Context, taskID string) (storage.Rebuild, error)           // lanes B: a rebuilt candidate's provenance
	TaskPlanEntry(ctx context.Context, taskID string) (storage.TaskPlanEntry, error) // console v2 S3c
	// RebuildsFrom: a source task's rebuilds, for its rebuilt_as.
	RebuildsFrom(ctx context.Context, sourceTaskID string) ([]storage.Rebuild, error)
}

type progress interface {
	Progress(ctx context.Context, id string) (storage.Progress, error)
	TaskOpen(ctx context.Context, taskID string) (bool, error)
	OpenAttempt(ctx context.Context, taskID string) (storage.Progress, error) // console v2 S3c
}

// decisions is the one decision write port (data-flow contract row 36).
type decisions interface {
	Write(ctx context.Context, d storage.Decision) (string, error)
}

type ports struct {
	starter   Starter
	tasks     tasks
	settled   settled
	progress  progress
	decisions decisions
	landings  Landings
	exports   Exports
}

// Routes builds the API's routes, and the console's port to the same handlers, over the real read
// ports of c.Reads.
func Routes(c Config) ([]authweb.Route, *Console, error) {
	if c.Reads == nil {
		return nil, nil, errors.New("api: nil reader database")
	}
	if c.Decisions == nil {
		return nil, nil, errors.New("api: nil decision database")
	}
	if c.Wake == nil {
		return nil, nil, errors.New("api: nil sequencer wake")
	}
	if len(c.Keys) == 0 || len(c.Runtimes) == 0 {
		return nil, nil, errors.New("api: no model assignment keys or runtimes")
	}
	p := ports{starter: c.Starter, tasks: c.Reads.TaskReader(), settled: c.Reads.SettledReader(), progress: storage.NewProgressReaderOf(c.Reads),
		decisions: storage.NewDecisionWriterOf(c.Decisions), landings: c.Landings, exports: c.Exports}
	h, err := newAPI(p, c.Project, c.Log)
	if err != nil {
		return nil, nil, err
	}
	h.inst, h.runtimes, h.signedIn, h.keys = c.Installation, c.Runtimes, c.SignedIn, c.Keys
	sw := &switchHandler{handler: h, reads: c.Reads.SettledReader(), writes: storage.NewSwitchWriterOf(c.Decisions), wake: c.Wake}
	as := &assignmentHandler{handler: h, reads: c.Reads.SettledReader(), writes: storage.NewAssignmentWriterOf(c.Decisions), keys: c.Keys, runtimes: c.Runtimes, def: c.Default}
	sb := &sandboxHandler{handler: h, reads: c.Reads.SettledReader(), writes: storage.NewSandboxSettingsWriterOf(c.Decisions), sink: c.SandboxSink, facts: c.SandboxFacts}
	rd := (&readsHandler{handler: h}).find(c.Reads.SettledReader(), storage.NewProgressReaderOf(c.Reads))
	routes := append(append(append(append(routeTable(h), switchRoutes(sw)...), assignmentRoutes(as)...), sandboxRoutes(sb)...), consoleReadRoutes(rd)...)
	ex := &exclusionsHandler{handler: h, svc: exclusions.Service{Reads: c.Reads.SettledReader(), Writes: storage.NewExclusionWriterOf(c.Decisions)}}
	routes = append(routes, exclusionsRoutes(ex)...)
	routes = append(routes, modelRoutes(&modelHandler{handler: h, ModelPorts: c.Models, reads: c.Reads.SettledReader(), writes: storage.NewModelListWriterOf(c.Decisions)})...)
	routes = append(routes, openRoutes(&openHandler{handler: h, open: c.OpenProjects})...)
	routes = append(routes, machineRoutes(&machineHandler{handler: h, machines: c.Machines})...)
	return routes, &Console{h: h, sw: sw, as: as}, nil
}

// Table is the API's part of the route table, for the route-table tests; nothing is served
// from it.
func Table() []authweb.Route {
	t := append(append(append(append(append(routeTable(nil), switchRoutes(nil)...), assignmentRoutes(nil)...), sandboxRoutes(nil)...), vesselRoutes(nil)...), consoleReadRoutes(nil)...)
	t = append(append(t, exclusionsRoutes(nil)...), append(openRoutes(nil), machineRoutes(nil)...)...)
	t = append(t, modelRoutes(nil)...)
	t = append(t, BosunSayRoutes(nil, storage.BosunPlace{}, nil, nil)...)                                                                      // the server mounts it (server.newHandler)
	return append(append(append(t, sourceRoutes(nil)...), SourceCheckRoutes(nil, nil)...), append(trustRoutes(nil), historyRoutes(nil)...)...) // SW1, CK2 and the history: the server mounts them (server.newServed)
}

type handler struct {
	ports
	project  Project
	log      *slog.Logger
	inst     Installation
	runtimes []string
	keys     []models.Key

	signedIn []string
}

func routeTable(h *handler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodPost, Path: "/api/tasks", Auth: authweb.SessionOrAnyBearer, Act: did.Asked, Handle: h.create, BodyLimit: authweb.TaskCreateBodyLimit},
		{Method: http.MethodGet, Path: "/api/tasks/context", Auth: authweb.SessionOrAnyBearer, Handle: h.taskContext},
		{Method: http.MethodGet, Path: "/api/tasks/{id}", Auth: authweb.SessionOrAnyBearer, Handle: h.task},
		{Method: http.MethodGet, Path: "/api/runs/{id}", Auth: authweb.SessionOrAnyBearer, Handle: h.run},
		{Method: http.MethodGet, Path: "/api/tasks/{id}/candidate", Auth: authweb.SessionOrAnyBearer, Handle: h.candidate},
		{Method: http.MethodPost, Path: "/api/tasks/{id}/decisions", Auth: authweb.SessionOrBearer, Act: did.Decided, Handle: h.decide},
		{Method: http.MethodGet, Path: "/api/decisions/{id}", Auth: authweb.SessionOrBearer, Handle: h.decision},
		{Method: http.MethodPost, Path: "/api/decisions/{id}/land", Auth: authweb.SessionOrBearer, Act: did.Landed, Handle: h.land},
		{Method: http.MethodPost, Path: "/api/decisions/{id}/export", Auth: authweb.SessionOrBearer, Act: did.Exported, Handle: h.export},
		{Method: http.MethodPost, Path: "/api/tasks/{id}/runs", Auth: authweb.SessionOrBearer, Act: did.RanAgain, Handle: h.runTask},
		{Method: http.MethodPost, Path: "/api/tasks/{id}/rebuild", Auth: authweb.SessionOrBearer, Act: did.Rebuilt, Handle: h.rebuild}, // lanes B: the decide route's guard
		{Method: http.MethodGet, Path: "/api/tasks", Auth: authweb.SessionOrAnyBearer, Handle: h.list},
		{Method: http.MethodGet, Path: "/api/tasks/{id}/phases", Auth: authweb.SessionOrAnyBearer, Handle: h.phases},
		{Method: http.MethodGet, Path: "/api/status", Auth: authweb.BrowserSession, Handle: h.status},
		{Method: http.MethodGet, Path: "/api/newer", Auth: authweb.BrowserSession, Handle: h.newer},
	}
}

func newRoutes(p ports, project Project, log *slog.Logger) ([]authweb.Route, error) {
	h, err := newAPI(p, project, log)
	if err != nil {
		return nil, err
	}
	return routeTable(h), nil
}

func newAPI(p ports, project Project, log *slog.Logger) (*handler, error) {
	for _, port := range []struct {
		name string
		nil  bool
	}{
		{"engine starter", nilPort(p.starter)}, {"task reader", nilPort(p.tasks)},
		{"settled reader", nilPort(p.settled)}, {"progress reader", nilPort(p.progress)}, {"decision writer", nilPort(p.decisions)}, {"land port", nilPort(p.landings)}, {"export port", nilPort(p.exports)},
		{"log", log == nil},
	} {
		if port.nil {
			return nil, fmt.Errorf("api: nil %s", port.name)
		}
	}
	if project.Name == "" || project.BaseCommit == "" {
		return nil, errors.New("api: no project")
	}
	return &handler{ports: p, project: project, log: log}, nil
}

func nilPort(v any) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}
