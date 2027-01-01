package server

// The check of a model's name runs on a turn of Bosun, whose code is not in this repository.

import (
	"context"
	"log/slog"

	"underswell/internal/api"
	"underswell/internal/authweb"
	"underswell/internal/engine"
	"underswell/internal/modelproof"
)

func startProofs(context.Context, context.Context, modelproof.Store, engine.DeskAgent, authweb.Acts, *slog.Logger) (*modelproof.Prover, func()) {
	return nil, func() {}
}

func proofsOf(string, *modelproof.Prover) api.ModelProver { return nil }
