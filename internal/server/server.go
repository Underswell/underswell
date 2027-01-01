// Package server composes the web side of the one process of step 1: the auth routes of C5, the thin API and the
// console of C7, in one route table behind one guard, over the engine and the read ports. The underswell binary
// (internal/server/cmd/underswell) wires it, through Run, to the real pools, the engine and the loopback listener.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/console"
	"underswell/internal/engine"
	"underswell/internal/models"
	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// Project is the one project of step 1: its name, its source and its base commit (data-flow
// contract row 2). The source is the checkout on the host (Dir) or, under S2, the project volume
// and its full target ref; then BaseCommit is only the bootstrap base.
type Project struct{ Name, Dir, BaseCommit, Volume, Ref string }

func (p Project) fromVolume() bool { return p.Volume != "" || p.Ref != "" }

// check requires a name, a base and exactly one complete source.
func (p Project) check() error {
	switch {
	case p.Name == "" || p.BaseCommit == "":
		return errors.New("server: incomplete project")
	case p.fromVolume() && (p.Volume == "" || p.Ref == "" || p.Dir != ""):
		return errors.New("server: an S2 project needs its volume and its ref, and no directory")
	case !p.fromVolume() && p.Dir == "":
		return errors.New("server: incomplete project")
	}
	return nil
}

// Submitter is the engine's create-and-run, its explicit run of an existing task, its explicit land
// request and its export of a landed decision (C17 71c). *engine.Engine is the real one.
type Submitter interface {
	runs
	LandEngine
	ExportEngine
}

// runs is the engine's create-and-run and explicit run: the starter's part of the engine.
type runs interface {
	Submit(ctx, run context.Context, s engine.Submission) (engine.Submitted, error)
	Continue(ctx, run context.Context, t engine.Task) (engine.Submitted, error)
	Again(ctx, run context.Context, failedID string, s engine.Submission) (engine.Submitted, error)
}

// Config is the composition of the web side. Every field is required.
type Config struct {
	Engine                       Submitter
	Auth                         *auth.Service
	Acts                         authweb.Acts        // who did what, on the pool of uw_auth
	Mail                         authweb.Mail        // how mail is sent; without it the mail routes say there is none
	Reads                        *storage.ReaderDB   // connected as uw_reader
	Decisions                    *storage.DecisionDB // connected as uw_ledger: the one decision write port
	Project                      Project
	AllowedHosts, AllowedOrigins []string
	Log                          *slog.Logger
	// RunContext is the context background runs live in: the process's, not a request's.
	RunContext context.Context
	// Wake is the Planner sequencer's wake after a stored flip to on.
	Wake func()
	// Keys: the set's assignment keys; Runtimes: what an entry may name; Model: --model.
	Keys               []models.Key
	Runtimes, SignedIn []string
	Model              string
	Facts              ConsoleFacts // What the console's reads show; optional
}

// Table is the whole route table: the auth routes, then the API's, then the console's.
func Table() []authweb.Route { return authweb.Table(append(api.Table(), withApp(console.Table())...)) }

// New builds the handler of the whole route table.
func New(c Config) (http.Handler, error) { return newHandler(c, nil) }

// newHandler is New with extra routes, for the planted fixture of the no-GET-write guard.
func newHandler(c Config, extra []authweb.Route) (http.Handler, error) {
	if c.Engine == nil || isNilPointer(c.Engine) {
		return nil, errors.New("server: nil engine")
	}
	switch {
	case c.Auth == nil:
		return nil, errors.New("server: nil auth service")
	case c.Reads == nil:
		return nil, errors.New("server: nil reader database")
	case c.Decisions == nil:
		return nil, errors.New("server: nil decision database")
	case c.RunContext == nil:
		return nil, errors.New("server: nil run context")
	case c.Log == nil:
		return nil, errors.New("server: nil log")
	case c.Wake == nil:
		return nil, errors.New("server: nil sequencer wake")
	}
	if err := c.Project.check(); err != nil {
		return nil, err
	}
	if err := product.CheckKeys(c.Keys); err != nil {
		return nil, fmt.Errorf("server: %w", err)
	}
	if len(c.Runtimes) == 0 || slices.Contains(c.Runtimes, "") {
		return nil, errors.New("server: no runtime for the model assignment")
	}
	routes, runs, err := api.Routes(api.Config{
		Starter:   newStarter(c.Engine, c.Project, c.RunContext, c.Log),
		Reads:     c.Reads,
		Decisions: c.Decisions,
		Landings:  landings{engine: c.Engine},
		Exports:   exports{engine: c.Engine},
		Project:   api.Project{Name: c.Project.Name, BaseCommit: c.Project.BaseCommit, FromVolume: c.Project.fromVolume()},
		Log:       c.Log,
		Wake:      c.Wake,
		Keys:      c.Keys, Runtimes: c.Runtimes, SignedIn: c.SignedIn, Default: modelDefault(c.Runtimes, c.Model), Installation: c.Facts.installation(c.Project.Ref).WithVolume(c.Project.Volume), SandboxSink: c.Facts.Scratch, OpenProjects: c.Facts.OpenProjects, Machines: c.Facts.Machines, Models: c.Facts.Models, // console v2 S1; 884
	})
	if err != nil {
		return nil, err
	}
	pages, err := console.Routes(console.Config{Sessions: c.Auth, Runs: runs, Log: c.Log})
	if err != nil {
		return nil, err
	}
	routes = c.Facts.Bosun.mount(append(append(routes, withApp(pages)...), extra...), runs, c.Project, c.Log)
	return authweb.NewHandler(authweb.Config{Service: c.Auth, Mail: c.Mail, AllowedHosts: c.AllowedHosts, AllowedOrigins: c.AllowedOrigins, Log: c.Log, Routes: routes, SignInPage: console.SignInPath, Acts: c.Acts, Project: c.Project.Name})
}

func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// starter is the API's narrow write port over the engine: it adds the project's source and runs the
// attempt in the process's context, and logs how it ended.
type starter struct {
	engine  runs
	project Project
	run     context.Context
	log     *slog.Logger
}

func newStarter(e runs, p Project, run context.Context, log *slog.Logger) *starter {
	return &starter{engine: e, project: p, run: run, log: log}
}

func (s *starter) CreateAndStart(ctx context.Context, t api.NewTask) (api.Created, error) {
	sub, err := s.engine.Submit(ctx, s.run, engine.Submission{Project: t.Project, ProjectDir: s.project.Dir, ProjectVolume: s.project.Volume, TargetRef: s.project.Ref, BaseCommit: t.BaseCommit, Instruction: t.Instruction, CreatedBy: t.CreatedBy, ProductInput: t.ProductInput})
	err = landBusy(err) // lanes B: Land's own exclusion refused the create (busy.go)
	if errors.Is(err, engine.ErrStaleTarget) {
		return api.Created{}, fmt.Errorf("server: %w: %w", api.ErrStaleTarget, err)
	}
	if errors.Is(err, engine.ErrUnexpectedMetadata) {
		return api.Created{}, fmt.Errorf("server: %w: %w", api.ErrUnexpectedMetadata, err)
	}
	if errors.Is(err, engine.ErrBadInput) {
		return api.Created{}, refusedInput(err) // console v2 S1g: with the engine's reason
	}
	if err != nil {
		return api.Created{}, fmt.Errorf("server: %w", err)
	}
	s.watch(sub)
	return api.Created{TaskID: sub.TaskID, AttemptID: sub.AttemptID}, nil
}

// Continue is the explicit run of an existing task. The engine gets the stored task's id,
// instruction and product input only (the engine derives the phase's write paths from it): a
// successor's source is its predecessor's transfer, never the project's.
func (s *starter) Continue(ctx context.Context, t api.ContinueTask) (api.Created, error) {
	sub, err := s.engine.Continue(ctx, s.run, engine.Task{ID: t.TaskID, Instruction: t.Instruction, ProductInput: t.ProductInput, Landing: t.Landing})
	var at *engine.StateRefusal
	if errors.As(err, &at) {
		switch {
		case at.State == position.Failed && at.Open: // a new task, from the project as it is configured now
			base := s.project.BaseCommit
			if s.project.fromVolume() {
				base = t.BaseCommit
			}
			sub, err = s.engine.Again(ctx, s.run, t.TaskID, engine.Submission{Project: s.project.Name, ProjectDir: s.project.Dir, ProjectVolume: s.project.Volume, TargetRef: s.project.Ref, BaseCommit: base, Instruction: t.Instruction, CreatedBy: t.RunBy, ProductInput: t.ProductInput})
		case at.State == position.Complete && at.Open:
			err = fmt.Errorf("%w: %w", api.NotRunnableAs("complete"), err)
		case at.State == position.Unverified && at.Open:
			err = fmt.Errorf("%w: %w", api.NotRunnableAs("waiting for a verdict"), err)
		}
	}
	err = landBusy(err)
	if errors.Is(err, engine.ErrStaleTarget) {
		return api.Created{}, fmt.Errorf("server: %w: %w", api.ErrStaleTarget, err)
	}
	if errors.Is(err, engine.ErrUnexpectedMetadata) {
		return api.Created{}, fmt.Errorf("server: %w: %w", api.ErrUnexpectedMetadata, err)
	}
	if errors.Is(err, engine.ErrNotRunnable) {
		return api.Created{}, fmt.Errorf("server: %w: %w", api.ErrNotRunnable, err)
	}
	if err != nil {
		return api.Created{}, fmt.Errorf("server: %w", err)
	}
	s.log.Info("task run", "task", sub.TaskID, "attempt", sub.AttemptID, "by", t.RunBy)
	s.watch(sub)
	return api.Created{TaskID: sub.TaskID, AttemptID: sub.AttemptID}, nil
}

// watch logs how the background workflow of sub ended. It waits for Done even after the runs' context
// is cancelled at shutdown: the engine sends Done exactly once, and Close returns only after Done
// holds the Result, so an attempt that ends during the shutdown is still logged.
func (s *starter) watch(sub engine.Submitted) {
	go func() {
		res := <-sub.Done
		if res.Err != nil {
			s.log.Error("attempt not settled", "attempt", sub.AttemptID, "error", res.Err.Error())
			return
		}
		s.log.Info("attempt settled", "attempt", sub.AttemptID, "task", sub.TaskID, "status", res.Outcome.Status, "final_commit", res.Outcome.FinalCommit)
	}()
}
