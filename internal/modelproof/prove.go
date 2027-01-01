package modelproof

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"underswell/internal/models"
	"underswell/internal/storage"
)

// Limit is the longest a proof's turn runs.
const Limit = 5 * time.Minute

// Store keeps the proofs (storage.ModelListWriter).
type Store interface {
	ReserveProof(context.Context, storage.ModelProof) (storage.ModelProof, bool, error)
	FinishProof(context.Context, string, storage.ProofEnd) (bool, error)
	CutOpenProofs(context.Context) ([]string, error)
}

// Turn runs one turn in its own containers, named by the proof's id, never in a session volume.
type Turn interface {
	Run(ctx context.Context, p storage.ModelProof, word string) Seen
	// Remove takes away, by identity, what the turns of these proofs left.
	Remove(ctx context.Context, ids ...string) error
}

// Prover starts proofs and ends them. Ctx is the server's own life: a turn outlives the request.
type Prover struct {
	Ctx   context.Context
	Store Store
	Turn  Turn
	// Told, when given, hears how a proof ended: whether it added the name's row, and its result.
	Told    func(ctx context.Context, p storage.ModelProof, added bool, result string)
	running sync.WaitGroup
	stuck   atomic.Value // the id of a proof whose end could not be written
}

// Start stores the request and answers at once; the same request again gives the stored proof and no turn.
func (p *Prover) Start(ctx context.Context, asked storage.ModelProof, nickname, trains string) (storage.ModelProof, error) {
	// The effort by the provider's one rule, before anything is stored or paid.
	if err := models.ValidateEntry(models.Entry{Runtime: asked.Runtime, Product: "proof", Role: "proof",
		Model: asked.Name, Effort: asked.Effort}); err != nil {
		return storage.ModelProof{}, err
	}
	if id, _ := p.stuck.Swap("").(string); id != "" {
		p.fail(ctx, id)
	}
	got, fresh, err := p.Store.ReserveProof(ctx, asked)
	if err != nil || !fresh {
		return got, err
	}
	p.running.Add(1)
	go p.run(got, storage.ProofEnd{Nickname: nickname, Trains: trains})
	return got, nil
}

func (p *Prover) run(asked storage.ModelProof, end storage.ProofEnd) {
	defer p.running.Done()
	clean := context.WithoutCancel(p.Ctx)
	if p.Turn.Remove(p.Ctx, asked.ID) != nil {
		end.Result = Failed
	} else {
		word := rand.Text()
		ctx, cancel := context.WithTimeout(p.Ctx, Limit)
		seen := p.Turn.Run(ctx, asked, word)
		cancel()
		end.Result, end.Words = Result(seen, word), Words(seen.Said)
	}
	if p.Ctx.Err() != nil {
		end.Result = Cut // the server is stopping: nothing is learnt of the model
	}
	// Containers first: a proof that stays open is cut, and they are removed, at the next start.
	_ = p.Turn.Remove(clean, asked.ID)
	added, err := p.Store.FinishProof(clean, asked.ID, end)
	if err != nil && !errors.Is(err, storage.ErrUnknown) && p.fail(clean, asked.ID) {
		end.Result, added, err = Failed, false, nil // nothing is asked again: a turn costs
	}
	if err == nil && p.Told != nil {
		p.Told(clean, asked, added, end.Result)
	}
}

// fail ends as failed a proof whose end could not be written, since an open one stops all others; one that
// cannot be ended now is ended before the next request.
func (p *Prover) fail(ctx context.Context, id string) bool {
	_, err := p.Store.FinishProof(ctx, id, storage.ProofEnd{Result: Failed, Words: "the result could not be written"})
	if err == nil || errors.Is(err, storage.ErrUnknown) {
		return err == nil
	}
	p.stuck.Store(id)
	return false
}

// Wait returns when no proof runs.
func (p *Prover) Wait() { p.running.Wait() }

// Recover ends what a dead server left and removes its containers; it is never sent again by itself. Only the
// server that holds the engine's lock calls it, before it answers requests.
func (p *Prover) Recover(ctx context.Context) error {
	ids, err := p.Store.CutOpenProofs(ctx)
	if err != nil {
		return err
	}
	return p.Turn.Remove(ctx, ids...)
}
