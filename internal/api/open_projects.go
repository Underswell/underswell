package api

// The open projects: the console's page talks with the agent that gets a project running. The reads have a task
// create's guard; the words become commands in the project's container, so they and the stop are the browser
// session's only.

import (
	"context"
	"errors"
	"io"
	"net/http"

	"underswell/internal/auth"
	"underswell/internal/authweb"
	"underswell/internal/openimage"
	"underswell/internal/openweb"
)

// OpenProjects is what the routes do with the open projects (openweb.Service).
type OpenProjects interface {
	List(ctx context.Context) ([]openweb.Project, error)
	Get(ctx context.Context, name string) (openweb.Conversation, error)
	Say(ctx context.Context, name, words string) error
	Stop(ctx context.Context, name string) error
}

type openHandler struct {
	*handler
	open OpenProjects // nil: this server has none
}

func openRoutes(h *openHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: "/api/open-projects", Auth: authweb.SessionOrAnyBearer, Handle: h.projects},
		{Method: http.MethodGet, Path: "/api/open-projects/{name}", Auth: authweb.SessionOrAnyBearer, Handle: h.conversation},
		{Method: http.MethodPost, Path: "/api/open-projects/{name}/say", Auth: authweb.BrowserSession, Handle: h.say},
		{Method: http.MethodPost, Path: "/api/open-projects/{name}/stop", Auth: authweb.BrowserSession, Handle: h.stop},
	}
}

// failed answers what OpenProjects refused or could not do.
func (h *openHandler) failed(w http.ResponseWriter, what string, err error) {
	var no *openimage.Refused
	switch {
	case errors.As(err, &no):
		h.log.Info("open projects: refused", "what", what, "error", err.Error())
		refuse(w, http.StatusConflict, no.Sentence)
	case errors.Is(err, openweb.ErrNoProject):
		refuse(w, http.StatusNotFound, openweb.ErrNoProject.Error())
	default:
		h.internal(w, what, err)
	}
}

func (h *openHandler) projects(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	list := []openweb.Project{}
	if h.open != nil {
		var err error
		if list, err = h.open.List(r.Context()); err != nil {
			h.failed(w, "list the open projects", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": list})
}

func (h *openHandler) conversation(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if h.open == nil {
		refuse(w, http.StatusNotFound, openweb.ErrNoProject.Error())
		return
	}
	c, err := h.open.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		h.failed(w, "read an open project", err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *openHandler) say(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	var body struct {
		Words string `json:"words"`
	}
	if err := decode(r, &body); err != nil {
		refuseBody(w, err, "body must be {words}")
		return
	}
	// What can be an instruction can be said.
	if validInstruction(body.Words) != "" {
		refuse(w, http.StatusBadRequest, "the words are empty, too long or not text")
		return
	}
	if h.open == nil {
		refuse(w, http.StatusNotFound, openweb.ErrNoProject.Error())
		return
	}
	if err := h.open.Say(r.Context(), r.PathValue("name"), body.Words); err != nil {
		h.failed(w, "say to an open project", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{})
}

func (h *openHandler) stop(w http.ResponseWriter, r *http.Request, _ auth.Principal) {
	if b, err := io.ReadAll(r.Body); err != nil || len(b) > 0 {
		refuse(w, http.StatusBadRequest, "a stop takes no body")
		return
	}
	if h.open == nil {
		refuse(w, http.StatusNotFound, openweb.ErrNoProject.Error())
		return
	}
	if err := h.open.Stop(r.Context(), r.PathValue("name")); err != nil {
		h.failed(w, "stop an open project", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{})
}
