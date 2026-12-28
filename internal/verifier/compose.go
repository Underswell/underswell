package verifier

import (
	"context"
	"errors"
	"io"
	"reflect"

	"underswell/internal/product"
	"underswell/internal/sandbox"
	"underswell/internal/storage"
)

// ComposeConfig is what the real composition of the verifier needs. The databases come checked:
// Reads is the uw_reader login, Verdicts the uw_ledger login; the verifier holds no pool of its
// own.
type ComposeConfig struct {
	Reads      *storage.ReaderDB
	Verdicts   *storage.VerdictDB
	Containers Containers // the sandbox engine, as the verifier container only
	Product    product.Product
	Products   product.Set // nil is {Product}
	Stored     product.Set // Config.Stored
	CoreKinds  []string
	Log        io.Writer
	// BinaryDigest is the engine binary's digest as the engine read it once at its start.
	BinaryDigest func() string
	// Deps is the dynamic sandbox's check and mounts for a recorded preparation; nil when the installation has none.
	Deps DepsChecker
	// StartOpen starts the verifier of an open product's attempt; nil on a server without an open project.
	StartOpen func(ctx context.Context, attemptID, image string) (*sandbox.Sandbox, error)
}

// Compose builds the real verifier: the settled read port on uw_reader and the one verdict write
// port on uw_ledger. A nil database or port is an error here, never a TODO.
func Compose(c ComposeConfig) (*Verifier, error) {
	switch {
	case c.Reads == nil:
		return nil, errors.New("verifier: Reads is not set")
	case c.Verdicts == nil:
		return nil, errors.New("verifier: the verdict database is not set")
	case c.Containers == nil || reflect.ValueOf(c.Containers).Kind() == reflect.Pointer && reflect.ValueOf(c.Containers).IsNil():
		return nil, errors.New("verifier: Containers is not set")
	}
	return New(Config{
		Settled: c.Reads.SettledReader(), Verdicts: storage.NewVerdictWriterOf(c.Verdicts), Containers: c.Containers,
		Product: c.Product, Products: c.Products, Stored: c.Stored, CoreKinds: c.CoreKinds, Log: c.Log, BinaryDigest: c.BinaryDigest, Deps: c.Deps, StartOpen: c.StartOpen, Projects: c.Reads.SettledReader(),
	})
}
