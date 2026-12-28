package sequencer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"underswell/internal/storage"
)

// One Step per wake, in one goroutine; correctness rests on the engine's one slot and the unique
// constraints, never on it.

// Sequencer is the Planner sequencer of one engine process.
type Sequencer struct {
	cfg  Config
	wake chan struct{}
	last string        // the lane of the last create (lanes A); in memory: after a restart the oldest lane goes first
	rb   *rebuildPorts // lanes B (rebuild_ports.go): nil keeps lanes A
}

// New refuses a missing port.
func New(c Config) (*Sequencer, error) {
	if c.Store == nil || c.Reads == nil || c.Engine == nil || c.PlanOf == nil || c.Log == nil || c.Project.Project == "" {
		return nil, errors.New("sequencer: incomplete configuration")
	}
	c.Store = boundedStore{loggedStore{c.Store, c.Log}} // Every reason is bounded before the insert
	return &Sequencer{cfg: c, wake: make(chan struct{}, 1), rb: rebuildPortsOf(c)}, nil
}

// Wake tells the sequencer of an event without blocking; wakes during a Step make one more Step.
func (s *Sequencer) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run makes one Step per wake until ctx ends; the entries' runs live in ctx.
func (s *Sequencer) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			if err := s.Step(ctx); err != nil {
				fmt.Fprintf(s.cfg.Log, "sequencer: %v\n", err)
			}
		}
	}
}

// Step registers each landed plan, then takes the next action of the open plans, oldest first. SQ6b: one create per
// step, the oldest open plan first. (checked) Lanes A: the oldest open plan of each lane, the lanes in turn; an
// entry in flight in any lane holds every lane until its Land (A-strict); an entry waits for each entry it comes
// after.
func (s *Sequencer) Step(ctx context.Context) error {
	plans, err := s.cfg.Store.Plans(ctx)
	if err != nil {
		return err
	}
	registered := make(map[string]bool, len(plans))
	for _, p := range plans {
		registered[p.DecisionID] = true
	}
	landed, err := s.cfg.Reads.LandedTasks(ctx)
	if err != nil {
		return err
	}
	if landed, err = s.ownLandings(ctx, landed); err != nil {
		return err
	}
	readPlan := func(decisionID string) (storage.StoredDecision, storage.StoredLandingResult, storage.StoredReviewArtifact, error) {
		d, err := s.cfg.Reads.Decision(ctx, decisionID)
		if err != nil {
			return d, storage.StoredLandingResult{}, storage.StoredReviewArtifact{}, err
		}
		landing, err := s.cfg.Reads.LandingResult(ctx, decisionID)
		if err != nil {
			return d, landing, storage.StoredReviewArtifact{}, err
		}
		art, err := s.cfg.Reads.ReviewArtifact(ctx, d.AttemptID)
		if errors.Is(err, storage.ErrNoReviewArtifact) {
			art, err = storage.StoredReviewArtifact{}, nil
		}
		return d, landing, art, err
	}
	for _, task := range landed {
		if registered[task.DecisionID] {
			continue
		}
		input, err := s.cfg.Reads.TaskInput(ctx, task.TaskID)
		if err != nil {
			return err
		}
		planID, ok := s.cfg.PlanOf(input)
		if !ok {
			continue
		}
		d, landing, art, err := readPlan(task.DecisionID)
		if err != nil {
			return err
		}
		entries, sourceErr := Source(art, d.ReviewDigest, planID)
		if errors.Is(sourceErr, ErrNotApproved) {
			fmt.Fprintf(s.cfg.Log, "sequencer: %s: %v\n", task.DecisionID, sourceErr)
			continue
		}
		entryCount := len(entries)
		if sourceErr != nil {
			entryCount = 0
		}
		id, err := s.cfg.Store.RegisterPlan(ctx, storage.NewPlan{
			Project: s.cfg.Project.Project, DecisionID: task.DecisionID,
			FinalCommit: landing.FinalCommit, ReviewDigest: d.ReviewDigest,
			Path: "plans/" + planID + "/", Entries: entryCount,
		})
		if errors.Is(err, storage.ErrPlanExists) {
			registered[task.DecisionID] = true
			continue
		}
		if err != nil {
			return err
		}
		registered[task.DecisionID] = true
		if sourceErr != nil {
			if err := s.cfg.Store.EndPlan(ctx, id, "stopped", sourceErr.Error()); err != nil {
				return err
			}
		}
	}
	plans, err = s.cfg.Store.Plans(ctx)
	if err != nil {
		return err
	}
	heads, order, inFlight := map[string]*candidate{}, []string(nil), 0
	for i, p := range plans {
		if p.Ended || s.elsewhere(p) {
			continue
		}
		_, _, art, err := readPlan(p.DecisionID)
		if err != nil {
			return err
		}
		planID := strings.TrimSuffix(strings.TrimPrefix(p.Path, "plans/"), "/")
		entries, err := Source(art, p.ReviewDigest, planID)
		if err != nil {
			if err := s.cfg.Store.EndPlan(ctx, p.ID, "stopped", err.Error()); err != nil {
				return err
			}
			plans[i].Ended = true
			continue
		}
		tasks, err := s.cfg.Store.EntryTasks(ctx, p.ID)
		if err != nil {
			return err
		}
		states := make([]EntryState, len(entries))
		for i, entry := range entries {
			states[i].Label = entry.Label
			for _, task := range tasks {
				if task.Entry != entry.Label {
					continue
				}
				entryTry, err := s.follow(ctx, Try{Try: task.Try, TaskID: task.TaskID}) // lanes B: the try's newest rebuild
				if err != nil {
					return err
				}
				attempt, err := s.cfg.Reads.FinalAttempt(ctx, entryTry.TaskID)
				if err != nil && !errors.Is(err, storage.ErrNotSettled) {
					return err
				}
				if err == nil {
					entryTry.Attempt, entryTry.Conflict = attempt.Status, conflictOf(entryTry, attempt)
					v, err := s.cfg.Reads.Verdict(ctx, attempt.ID)
					if err != nil && !errors.Is(err, storage.ErrNoVerdict) {
						return err
					}
					if err == nil {
						entryTry.Verdict = v.Outcome
					}
				}
				d, err := s.cfg.Reads.TaskDecision(ctx, entryTry.TaskID)
				if err != nil && !errors.Is(err, storage.ErrNoDecision) {
					return err
				}
				if err == nil {
					entryTry.Decision = d.Action
					landing, err := s.cfg.Reads.LandingResult(ctx, d.ID)
					if err != nil && !errors.Is(err, storage.ErrNoLandingResult) {
						return err
					}
					if err == nil {
						entryTry.Landing, entryTry.Landed = landing.Outcome, landing.FinalCommit
					}
				}
				states[i].Tries = append(states[i].Tries, entryTry)
			}
		}
		action, err := s.next(ctx, p, states, landed) // lanes B (rebuild.go): a stale candidate's rebuild first, else Next
		if err != nil {
			return err
		}
		switch action.Kind {
		case Stop, Done:
			outcome, reason := "done", ""
			if action.Kind == Stop {
				outcome, reason = "stopped", action.Reason
			}
			if err := s.cfg.Store.EndPlan(ctx, p.ID, outcome, reason); err != nil {
				return err
			}
			plans[i].Ended = true
		case Wait:
			if s.cfg.Slots <= 1 {
				return nil // A-strict: an entry in flight in any lane holds the one slot until its Land
			}
			inFlight, heads[entries[0].Lane] = inFlight+1, nil // lanes B: it holds its own lane and one slot
		case Create:
			lane := entries[0].Lane
			if _, ok := heads[lane]; ok {
				continue // a lane runs its plans one at a time, oldest first
			}
			var after []string
			for _, entry := range entries {
				if entry.Label == action.Entry {
					after = entry.After
				}
			}
			wait, stop, err := s.afterState(ctx, plans, after)
			if err != nil {
				return err
			}
			if stop != "" {
				if err := s.cfg.Store.EndPlan(ctx, p.ID, "stopped", stop); err != nil {
					return err
				}
				plans[i].Ended = true
				continue
			}
			heads[lane], order = nil, append(order, lane)
			if !wait {
				heads[lane] = &candidate{p, entries, action}
			}
		}
	}
	if s.cfg.Slots > 1 && inFlight >= s.cfg.Slots {
		return nil // lanes B: every slot holds an entry until its Land
	}
	return s.create(ctx, landed, heads, order)
}
