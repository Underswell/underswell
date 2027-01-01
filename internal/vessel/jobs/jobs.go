// Package jobs is the UW Vessel job service behind the Core API: it builds a job's frozen execution
// from a person's request and stores it with its inputs. It knows no product framework; a product's
// remote adapter is wired by the composition root.
package jobs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"underswell/internal/position"
	"underswell/internal/product"
	"underswell/internal/storage"
)

// Store is the service's port on uw_engine (storage.VesselStore).
type Store interface {
	CreateJob(ctx context.Context, j storage.VesselJob) error
	CancelJob(ctx context.Context, executionID string) (state, job string, err error)
	AbandonJob(ctx context.Context, executionID, reason string) (job string, err error)
}

// Phases reads a task's settled phases (storage.SettledReader, on uw_reader).
type Phases interface {
	Phases(ctx context.Context, taskID string) ([]position.Phase, error)
}

// Archiver makes a settled phase commit's archive (sandbox.CandidateArchiver).
type Archiver interface {
	Archive(ctx context.Context, attemptID, commit string) ([]byte, error)
}

// Config is the service's ports; the composition root fills them.
type Config struct {
	Store Store
	// Phases and Archiver make candidate inputs; nil refuses a candidate.
	Phases   Phases
	Archiver Archiver
	// Remotes are the products' remote jobs by product name (product.Product.Remote).
	Remotes map[string]*product.Remote
}

// Service creates, cancels and abandons jobs.
type Service struct{ Config }

// New is the service over its ports.
func New(c Config) (*Service, error) {
	if c.Store == nil {
		return nil, errors.New("vessel jobs: nil store")
	}
	return &Service{Config: c}, nil
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CancelJob is a person's cancel of an execution; it also gives the execution's job.
func (s *Service) CancelJob(ctx context.Context, executionID string) (string, string, error) {
	return s.Store.CancelJob(ctx, executionID)
}

// AbandonJob is a person's abandon of an execution, with its reason; it also gives the execution's job.
func (s *Service) AbandonJob(ctx context.Context, executionID, reason string) (string, error) {
	return s.Store.AbandonJob(ctx, executionID, reason)
}

// Interpret is a settled job's product reading, or nil when its product has none.
func (s *Service) Interpret(v storage.VesselJobView) any {
	r := s.Remotes[v.Product]
	if r == nil || v.Result == nil {
		return nil
	}
	artifacts := map[string][]byte{}
	for _, a := range v.Artifacts {
		artifacts[a.Path] = a.Bytes
	}
	return r.Read(v.Result.Outcome, v.Result.Reason, v.Result.EvidenceComplete, v.Result.Result, artifacts)
}
