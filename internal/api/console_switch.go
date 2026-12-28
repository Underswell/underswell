package api

import (
	"context"
	"time"

	"underswell/internal/auth"
	"underswell/internal/storage"
)

// The console's switch reads the switch through the GET route's read port and flips it through the
// POST route's one flip (switchHandler.apply): the same checks and the same write port.

// SwitchView is the switch as the console shows it: the state the flips give, the latest flip's id
// (0 for none) and the last flips, newest first.
type SwitchView struct {
	State    string
	LatestID int64
	Flips    []SwitchFlipView
}

// SwitchFlipView is one flip as the console shows it.
type SwitchFlipView struct {
	ID, PrevID               int64
	State, AccountID, Reason string
	FlippedAt                time.Time
}

func switchView(flips []storage.StoredSwitchFlip) SwitchView {
	v := SwitchView{State: storage.SwitchState(flips, nil)}
	for _, f := range flips {
		v.Flips = append(v.Flips, SwitchFlipView{ID: f.ID, PrevID: f.PrevID, State: f.State, AccountID: f.AccountID, Reason: f.Reason, FlippedAt: f.FlippedAt})
	}
	if len(flips) > 0 {
		v.LatestID = flips[0].ID
	}
	return v
}

// Switch reads the switch and its last flips.
func (c *Console) Switch(ctx context.Context) (SwitchView, error) {
	flips, err := c.sw.reads.SwitchFlips(ctx, c.h.project.Name, switchHistory)
	if err != nil {
		return SwitchView{}, err
	}
	return switchView(flips), nil
}

// FlipSwitch flips the switch as p and reads it again. A refusal is a *SwitchRefusal; any other
// error is a failure whose text must not be shown.
func (c *Console) FlipSwitch(ctx context.Context, p auth.Principal, req SwitchRequest) (SwitchView, error) {
	flips, err := c.sw.apply(ctx, req, p)
	if err != nil {
		return SwitchView{}, err
	}
	return switchView(flips), nil
}
