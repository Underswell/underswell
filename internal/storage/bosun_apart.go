package storage

// Bosun is free and closed, and its code is not in this repository. This file holds the names that the public code
// uses from it. Built from here, nothing of Bosun runs: every call below refuses.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// BosunPlace is the registration that a work item belongs to.
type BosunPlace struct{ Project, Volume, Branch string }

// BosunSeen is what a caller saw before it asked for a write.
type BosunSeen struct{ Hold, Practice int64 }

var (
	ErrBosunHeld           = errors.New("bosun is not in this build")
	ErrBosunItemTried      = errors.New("bosun: item tried")
	ErrBosunItemEnded      = errors.New("bosun: item ended")
	ErrBosunNoItem         = errors.New("bosun: no item")
	ErrBosunChanged        = errors.New("bosun: changed")
	ErrBosunStartUnsettled = errors.New("bosun: start not settled")
	ErrBosunStartClosed    = errors.New("bosun: start closed")
)

// unchanged fails closed: no policy can approve a decision in this build.
func unchanged(context.Context, pgx.Tx, BosunSeen, string, ...any) error { return ErrBosunChanged }

// CreateBosunTaskSeen stores nothing in this build.
func (*EngineStore) CreateBosunTaskSeen(context.Context, BosunPlace, int64, NewTask, string, BosunSeen) (string, string, error) {
	return "", "", ErrBosunHeld
}

// RetryBosunTaskSeen stores nothing in this build.
func (*EngineStore) RetryBosunTaskSeen(context.Context, BosunPlace, int64, NewTask, string, string, BosunSeen) (string, string, error) {
	return "", "", ErrBosunHeld
}

// BosunTied finds no work item in this build.
func (*EngineStore) BosunTied(context.Context, BosunPlace, int64, string) (string, string, bool, error) {
	return "", "", false, ErrBosunNoItem
}
