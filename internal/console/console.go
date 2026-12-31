// Package console is the web console of step 1: HTML rendered with html/template and the one
// vendored htmx file, both embedded in the binary, and no Node. Through it a person signs in,
// creates a task on the project, follows the run until it is settled, and signs out.
//
// Its routes live in the one route table of internal/authweb, behind the same guard, each with
// its own auth decision. Every page is a GET that writes nothing. The form routes take
// form-encoded bodies only and are as strict as the JSON routes (48f). The console holds no
// database handle: it creates tasks and reads runs through the API's Console port (the same
// validation, starter and run view as the JSON routes) and signs in, out and renews activity
// through the auth service.
package console

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"reflect"

	"underswell/internal/api"
	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/storage"
)

// The console's paths. The names are the PM's proposal; HTMXPath and ActivityPath are the routes.
const (
	HTMXPath     = "/console/assets/htmx.min.js"
	SignInPath   = "/console/sign-in"
	TasksPath    = "/console/tasks"
	RunPath      = "/console/runs/{id}"
	FragmentPath = "/console/runs/{id}/fragment"
	ActivityPath = "/console/activity"
	SignOutPath  = "/console/sign-out"
	// The review page of a task and its decision form.
	ReviewPath    = "/console/tasks/{id}/review"
	DecisionsPath = "/console/tasks/{id}/decisions"
	// P5a: the Planner switch's page and its form.
	PlannerPath       = "/console/planner"
	PlannerSwitchPath = "/console/planner/switch"
	// The model assignment's page and its form.
	AssignmentPath          = "/console/model-assignment"
	AssignmentRevisionsPath = "/console/model-assignment/revisions"
)

// HTMXSHA256 is the digest of the vendored htmx 2.0.11 release file, checked against the GitHub
// release and the npm registry (the sources are in the C7 finding).
const HTMXSHA256 = "d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717"

//go:embed assets/htmx.min.js
var htmxJS []byte

// Sessions is the auth service the console calls: *auth.Service is the real one.
type Sessions interface {
	SignIn(ctx context.Context, username string, password []byte, code, source string) (auth.SignedIn, error)
	SignOut(ctx context.Context, token string) error
	Activity(ctx context.Context, token string) error
}

// Runs is the API's Console port: *api.Console is the real one.
type Runs interface {
	Create(ctx context.Context, accountID, instruction, baseCommit, productInput string) (api.Created, error)
	Run(ctx context.Context, id string) (api.RunView, error)
	Task(ctx context.Context, id string) (api.TaskView, error)
	Candidate(ctx context.Context, id string) (api.CandidateView, error)
	Decide(ctx context.Context, accountID, id string, req api.DecisionRequest) (string, error)
	Land(ctx context.Context, accountID, decisionID string) (api.LandingView, error)
	RecentTasks(ctx context.Context) ([]api.TaskRow, error)
	// P5a: the Planner switch, through the POST route's one flip.
	Switch(ctx context.Context) (api.SwitchView, error)
	FlipSwitch(ctx context.Context, p auth.Principal, req api.SwitchRequest) (api.SwitchView, error)
	// The model assignment, through the POST route's one store.
	Assignment(ctx context.Context) (api.AssignmentView, error)
	StoreAssignment(ctx context.Context, p auth.Principal, req api.AssignmentRequest) (api.AssignmentView, error)
}

// Config is what the composition gives the console. Every field is required.
type Config struct {
	Sessions Sessions
	Runs     Runs
	Log      *slog.Logger
}

type handler struct {
	sessions Sessions
	runs     Runs
	log      *slog.Logger
}

// Table is the console's part of the route table, for the route-table tests; nothing is served
// from it.
func Table() []authweb.Route { return routeTable(nil) }

// Routes builds the console's routes.
func Routes(c Config) ([]authweb.Route, error) {
	switch {
	case isNil(c.Sessions):
		return nil, errors.New("console: nil auth service")
	case isNil(c.Runs):
		return nil, errors.New("console: nil API port")
	case c.Log == nil:
		return nil, errors.New("console: nil log")
	}
	return routeTable(&handler{sessions: c.Sessions, runs: c.Runs, log: c.Log}), nil
}

func isNil(v any) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}

func routeTable(h *handler) []authweb.Route {
	route := func(method, path string, d authweb.Decision, handle func(http.ResponseWriter, *http.Request, auth.Principal)) authweb.Route {
		return authweb.Route{Method: method, Path: path, Auth: d, Console: true, Handle: handle}
	}
	// The new-task form takes the task-create body limit.
	newTask := route(http.MethodPost, TasksPath, authweb.BrowserSession, h.create)
	newTask.BodyLimit = authweb.TaskCreateBodyLimit
	newTask.Act = did.Asked
	// acted is a POST that the guard writes a line for.
	acted := func(path string, act did.Act, handle func(http.ResponseWriter, *http.Request, auth.Principal)) authweb.Route {
		r := route(http.MethodPost, path, authweb.BrowserSession, handle)
		r.Act = act
		return r
	}
	signIn := route(http.MethodPost, SignInPath, authweb.Public, h.signIn)
	signIn.ByWork = true
	activity := route(http.MethodPost, ActivityPath, authweb.BrowserSession, h.activity)
	activity.NotAct = true
	return []authweb.Route{
		route(http.MethodGet, HTMXPath, authweb.PublicAsset, h.htmx),
		route(http.MethodGet, SignInPath, authweb.Public, h.signInPage),
		signIn,
		route(http.MethodGet, TasksPath, authweb.BrowserSession, h.newTaskPage),
		newTask,
		route(http.MethodGet, RunPath, authweb.BrowserSession, h.runPage),
		route(http.MethodGet, FragmentPath, authweb.BrowserSession, h.fragment),
		activity,
		acted(SignOutPath, did.SignedOut, h.signOut),
		route(http.MethodGet, ReviewPath, authweb.BrowserSession, h.reviewPage),
		acted(DecisionsPath, did.Decided, h.decide),
		route(http.MethodGet, PlannerPath, authweb.BrowserSession, h.plannerPage),
		acted(PlannerSwitchPath, did.PlannerSwitchSet, h.flipSwitch),
		route(http.MethodGet, AssignmentPath, authweb.BrowserSession, h.assignmentPage),
		acted(AssignmentRevisionsPath, did.ModelsSet, h.storeAssignment),
	}
}

// ---- the public routes ----

// htmx serves the embedded file. It reads no cookie and calls no port.
func (h *handler) htmx(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(htmxJS)
}

func (h *handler) signInPage(w http.ResponseWriter, _ *http.Request, _ auth.Principal) {
	h.render(w, http.StatusOK, "sign-in", nil)
}

func (h *handler) signIn(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	f, ok := h.form(w, r, "username", "password", "code")
	if !ok {
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h.message(w, http.StatusBadRequest, "Unknown source.")
		return
	}
	s, err := h.sessions.SignIn(r.Context(), f["username"], []byte(f["password"]), f["code"], source)
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		h.message(w, http.StatusUnauthorized, "Sign-in failed.")
	case errors.Is(err, auth.ErrRateLimited):
		h.message(w, http.StatusTooManyRequests, "Too many sign-in attempts; wait 5 minutes.")
	case err != nil:
		h.internal(w, "sign in", err)
	default:
		http.SetCookie(w, authweb.SessionCookie(r, s.Token))
		w.Header().Set("HX-Redirect", TasksPath)
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- the pages of a session ----

// newTaskData is the new-task page: the form and the recent tasks.
type newTaskData struct {
	page
	Tasks []api.TaskRow
}

func (h *handler) newTaskPage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	rows, err := h.runs.RecentTasks(r.Context())
	if err != nil {
		// Recorded limit 40: the form stays usable; the list error goes to the log only.
		h.log.Error("console list tasks", "error", err.Error())
		rows = nil
	}
	h.render(w, http.StatusOK, "new-task", newTaskData{page: newPage(p), Tasks: rows})
}

func (h *handler) runPage(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	v, ok := h.run(w, r, "run-unknown")
	if !ok {
		return
	}
	data := newPage(p)
	data.Run = v
	t, err := h.runs.Task(r.Context(), v.TaskID)
	if err != nil {
		h.internal(w, "read task", err)
		return
	}
	data.Task = t
	h.render(w, http.StatusOK, "run-page", data)
}

// fragment is the polled part of the run page: it asks to be polled again only while the attempt is
// open.
func (h *handler) fragment(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if v, ok := h.run(w, r, "message"); ok {
		h.render(w, http.StatusOK, "run", v)
	}
}

// run reads the run view of the path's id from the API, answering 404 or 500 itself.
func (h *handler) run(w http.ResponseWriter, r *http.Request, unknown string) (api.RunView, bool) {
	v, err := h.runs.Run(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, api.ErrUnknown):
		h.render(w, http.StatusNotFound, unknown, "Unknown run.")
		return api.RunView{}, false
	case err != nil:
		h.internal(w, "read run", err)
		return api.RunView{}, false
	}
	return v, true
}

// ---- the form routes of a session ----

func (h *handler) create(w http.ResponseWriter, r *http.Request, p auth.Principal) {
	say(w, did.Refused, "", "") // until the part that does the work says otherwise
	f, ok := h.formWith(w, r, []string{"instruction"}, "base_commit", "product_input")
	if !ok {
		return
	}
	created, err := h.runs.Create(r.Context(), p.AccountID, f["instruction"], f["base_commit"], f["product_input"])
	var invalid *api.InvalidTask
	switch {
	case errors.As(err, &invalid):
		h.message(w, http.StatusBadRequest, invalid.Reason)
	case errors.Is(err, api.ErrBadInput):
		// A fixed text: neither the input nor the decoder's words are shown or logged.
		h.message(w, http.StatusBadRequest, "The product refuses the product input; no task was created.")
	case errors.Is(err, api.ErrLandBusy):
		h.message(w, http.StatusConflict, "A land is in progress; no task was created.")
	case errors.Is(err, storage.ErrAttemptOpen):
		h.message(w, http.StatusConflict, "An attempt is already open.")
	case errors.Is(err, api.ErrStaleTarget):
		h.message(w, http.StatusConflict, "The target ref is not at the base commit; no attempt was opened.")
	// The JSON route's answer; the refused path stays in the engine log.
	case errors.Is(err, api.ErrUnexpectedMetadata):
		h.message(w, http.StatusConflict, "The project repository holds unexpected metadata; the engine log names it.")
	case err != nil:
		h.internal(w, "create task", err)
	default:
		say(w, did.Done, did.TaskThing, created.TaskID)
		w.Header().Set("HX-Redirect", "/console/runs/"+created.AttemptID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// activity renews the session's idle deadline.
func (h *handler) activity(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if _, ok := h.form(w, r); !ok {
		return
	}
	if err := h.sessions.Activity(r.Context(), sessionToken(r)); err != nil {
		h.sessionFailed(w, "renew activity", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) signOut(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	say(w, did.Refused, "", "")
	if _, ok := h.form(w, r); !ok {
		return
	}
	if err := h.sessions.SignOut(r.Context(), sessionToken(r)); err != nil {
		h.sessionFailed(w, "sign out", err)
		return
	}
	say(w, did.Done, "", "")
	http.SetCookie(w, authweb.ClearedSessionCookie(r))
	w.Header().Set("HX-Redirect", SignInPath)
	w.WriteHeader(http.StatusNoContent)
}

// sessionFailed answers a session write the auth service refused: a session that ended between
// the guard and the write sends the browser to sign in.
func (h *handler) sessionFailed(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, auth.ErrUnauthenticated) {
		w.Header().Set("HX-Redirect", SignInPath)
		h.message(w, http.StatusUnauthorized, "Not signed in.")
		return
	}
	h.internal(w, what, err)
}

// sessionToken is the session cookie's value. The guard let the request through with exactly
// one session cookie.
func sessionToken(r *http.Request) string {
	if c := r.CookiesNamed(authweb.CookieName); len(c) == 1 {
		return c[0].Value
	}
	return ""
}

// form reads the request's form with exactly the named fields, answering a refusal itself.
func (h *handler) form(w http.ResponseWriter, r *http.Request, fields ...string) (map[string]string, bool) {
	return h.formWith(w, r, fields)
}

// formWith reads a form with the required fields and the optional ones (refusing as form does).
func (h *handler) formWith(w http.ResponseWriter, r *http.Request, required []string, optional ...string) (map[string]string, bool) {
	f, err := readFormWith(r, required, optional)
	switch {
	case errors.Is(err, errTooLarge):
		h.message(w, http.StatusRequestEntityTooLarge, "The form is too large.")
		return nil, false
	case err != nil:
		h.message(w, http.StatusBadRequest, "The form is not the one this page sends.")
		return nil, false
	}
	return f, true
}
