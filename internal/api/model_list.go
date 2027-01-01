package api

// The list of models that the person keeps: for her browser session only, since a proof costs a turn of her
// account and holds the provider's words.

import (
	"context"
	"net/http"

	"underswell/internal/authweb"
	"underswell/internal/did"
	"underswell/internal/storage"
)

const (
	modelsPath = "/api/models"
	proofsPath = modelsPath + "/proofs"
)

// ModelProver starts a proof and answers at once (modelproof.Prover).
type ModelProver interface {
	Start(ctx context.Context, asked storage.ModelProof, nickname, trains string) (storage.ModelProof, error)
}

// ModelPorts is what the list's routes need beside the database. Prover is nil while nothing can be proved.
type ModelPorts struct {
	Prover ModelProver
	Unit   string        // this installation's own model, "" for none
	Steps  storage.Steps // of the tasks that still hold a model
}

type modelReads interface {
	ModelRows(context.Context) ([]storage.ModelRow, error)
	ChoosableModels(context.Context) ([]storage.ModelRow, error)
	ModelProofs(context.Context) ([]storage.ModelPast, error)
}

type modelWrites interface {
	Proof(ctx context.Context, id string) (storage.ModelProof, error)
	Rename(ctx context.Context, name, nickname string) (storage.ModelRow, error)
	Remove(ctx context.Context, name, accountID, unit string, steps storage.Steps) (storage.ModelRow, error)
}

type modelHandler struct {
	*handler
	ModelPorts
	reads  modelReads
	writes modelWrites
}

func modelRoutes(h *modelHandler) []authweb.Route {
	return []authweb.Route{
		{Method: http.MethodGet, Path: modelsPath, Auth: authweb.BrowserSession, Handle: h.listModels},
		{Method: http.MethodGet, Path: proofsPath + "/{id}", Auth: authweb.BrowserSession, Handle: h.proof},
		{Method: http.MethodPost, Path: proofsPath, Auth: authweb.BrowserSession, Act: did.ModelAsked, Handle: h.prove},
		{Method: http.MethodPost, Path: modelsPath + "/nickname", Auth: authweb.BrowserSession, Act: did.ModelRenamed, Handle: h.rename},
		{Method: http.MethodPost, Path: modelsPath + "/remove", Auth: authweb.BrowserSession, Act: did.ModelRemoved, Handle: h.removeModel},
	}
}
