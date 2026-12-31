package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Step 5 part 1: the landing target, the review artifact and the owner's decision. Data-flow
// contract rows 34 to 37.

// ReviewDiffCap is the largest review diff, in bytes (256 KiB, replacing the 64 KiB). The table's
// CHECK holds the same number; a larger diff is an incomplete review, and an incomplete review
// refuses approval.
const ReviewDiffCap = 256 * 1024

// Target is a task's landing target: the project repository and a full branch ref. The zero Target
// is "no target": such a task creates no approval or landing state. The expected old target commit
// is the task's base commit.
type Target struct{ Repository, Ref string }

var (
	// ErrReviewArtifactExists is a second review artifact for an attempt.
	ErrReviewArtifactExists = errors.New("the attempt already has a review artifact")
	// ErrReviewArtifactRefused is an artifact that does not bind to the settled candidate of a
	// targeted task (UW006), or that breaks the artifact's shape or cap.
	ErrReviewArtifactRefused = errors.New("review artifact refused")
	// ErrNoReviewArtifact is an attempt with no review artifact.
	ErrNoReviewArtifact = errors.New("the attempt has no review artifact")

	// ErrDecisionExists is a decision on a task that already has one.
	ErrDecisionExists = errors.New("the task already has a decision")
	// ErrDecisionRefused is a decision that does not bind exactly to an approvable candidate
	// (UW007) or that breaks the table's shape.
	ErrDecisionRefused = errors.New("decision refused")
	// ErrNoDecision is an unknown decision, or a task with none.
	ErrNoDecision = errors.New("no decision")
)

// ReviewArtifact is the settled review diff of a final candidate, or the reason it is incomplete.
type ReviewArtifact struct {
	AttemptID, TaskID       string
	BaseCommit, FinalCommit string
	Complete                bool
	Reason                  string // why the review is incomplete; "" when it is complete
	Diff                    []byte // nil when incomplete
	DiffDigest              string // DiffDigest(Diff); "" when incomplete
}

// StoredReviewArtifact is a review artifact as the settled side reads it back.
type StoredReviewArtifact struct {
	ReviewArtifact
	CollectedAt time.Time
}

// DiffDigest is the digest of a review diff's bytes.
func DiffDigest(diff []byte) string {
	sum := sha256.Sum256(diff)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ReviewArtifactWriter is the one port that writes review artifacts (uw_ledger).
type ReviewArtifactWriter struct{ pool *pgxpool.Pool }

func NewReviewArtifactWriter(pool *pgxpool.Pool) *ReviewArtifactWriter {
	return &ReviewArtifactWriter{pool: pool}
}

// Write stores the review artifact of a settled attempt.
func (w *ReviewArtifactWriter) Write(ctx context.Context, a ReviewArtifact) error {
	var diff, digest any
	if a.Complete {
		diff, digest = a.Diff, a.DiffDigest
		if a.Diff == nil {
			diff = []byte{}
		}
	} else if a.Diff != nil || a.DiffDigest != "" {
		return fmt.Errorf("%w: an incomplete review keeps no diff", ErrReviewArtifactRefused)
	}
	_, err := w.pool.Exec(ctx,
		`INSERT INTO review_artifacts (attempt_id, task_id, base_commit, final_commit, complete, reason, diff, diff_digest)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.AttemptID, a.TaskID, a.BaseCommit, a.FinalCommit, a.Complete, a.Reason, diff, digest)
	if err != nil {
		switch code, constraint := pgErrorCode(err); {
		case code == "UW006" || code == "23514":
			return fmt.Errorf("%w: %v", ErrReviewArtifactRefused, pgMessage(err))
		case code == "23505" && constraint == "review_artifacts_pkey":
			return fmt.Errorf("%w: %v", ErrReviewArtifactExists, err)
		}
		return fmt.Errorf("write review artifact: %w", err)
	}
	return nil
}

// ViaPolicy is the route of a decision that Bosun's policy made (migration 030). No principal carries it.
const ViaPolicy = "policy"

// Decision is the owner's approve or reject of one exact candidate and target. AccountID comes from
// the authenticated principal, never from the request; so do Via ("session" or "bearer") and
// TokenKind (a bearer's kind), the route of its authority (migration 018). Empty is "not recorded"
// (NULL).
type Decision struct {
	TaskID, AttemptID, FinalCommit string
	VerdictRevision                int
	EvidenceDigest, SnapshotDigest string
	Repository, Ref, ExpectedOld   string
	ReviewDigest                   string
	Action                         string // approve | reject
	Reason                         string
	AccountID                      string
	Via, TokenKind                 string
	PolicyDigest                   string     // 64 lower-case hex digits, exactly when Via is ViaPolicy
	Seen                           *BosunSeen // not stored: what a policy judged on; another pair now is ErrBosunChanged
}

// StoredDecision is a decision as the settled side reads it back. Role is the account's role the
// database recorded at the insert: "admin" (migration 036), "single-account-owner" or "owner" (018), or "" before 018.
type StoredDecision struct {
	ID string
	Decision
	DecidedAt time.Time
	Role      string
}

// DecisionWriter is the one port that writes decisions (uw_ledger): one INSERT, so one implicit
// transaction with the trigger that binds it and refuses a second decision.
type DecisionWriter struct{ pool *pgxpool.Pool }

func NewDecisionWriter(pool *pgxpool.Pool) *DecisionWriter { return &DecisionWriter{pool: pool} }

// Write stores the decision and returns its id. A task that already has a decision gives
// ErrDecisionExists, whatever the request says.
func (w *DecisionWriter) Write(ctx context.Context, d Decision) (string, error) {
	if d.Via == ViaPolicy && d.Seen == nil {
		return "", fmt.Errorf("%w: a policy's decision needs what it saw", ErrDecisionRefused)
	}
	id, err := randomUUID()
	if err != nil {
		return "", err
	}
	err = w.insert(ctx, d,
		`INSERT INTO owner_decisions (id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
		                              target_repository, target_ref, expected_old, review_digest, action, reason, account_id,
		                              via, token_kind, policy_digest)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NULLIF($15, ''), NULLIF($16, ''), NULLIF($17, ''))`,
		id, d.TaskID, d.AttemptID, d.FinalCommit, d.VerdictRevision, d.EvidenceDigest, d.SnapshotDigest,
		d.Repository, d.Ref, d.ExpectedOld, d.ReviewDigest, d.Action, d.Reason, d.AccountID, d.Via, d.TokenKind, d.PolicyDigest)
	if err != nil {
		switch code, constraint := pgErrorCode(err); {
		case errors.Is(err, ErrBosunChanged):
			return "", err
		case code == "UW008" || (code == "23505" && constraint == "owner_decisions_one_per_task"):
			return "", fmt.Errorf("%w: %v", ErrDecisionExists, pgMessage(err))
		case code == "UW007" || code == "23514" || code == "23503" || code == "22P02":
			return "", fmt.Errorf("%w: %v", ErrDecisionRefused, pgMessage(err))
		}
		return "", fmt.Errorf("write decision: %w", err)
	}
	return id, nil
}

// A decision with Seen is stored only while that pair is the newest one, in the one transaction that looks.
func (w *DecisionWriter) insert(ctx context.Context, d Decision, query string, args ...any) error {
	if d.Seen == nil {
		_, err := w.pool.Exec(ctx, query, args...)
		return err
	}
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if err := unchanged(ctx, tx, *d.Seen, `SELECT hold, practice FROM bosun_seen_of_task($1, $2, $3)`,
			d.TaskID, d.Repository, d.Ref); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, query, args...)
		return err
	})
}

// pgMessage is the server's message alone: the binding reason the triggers raise.
func pgMessage(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return err.Error()
}

func randomUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("decision id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// TaskLanding reads whether a stored task has a landing target (2A): its immutable target columns,
// both set or both null (tasks_target_whole). An unknown id, a malformed one included, is
// ErrTaskNotFound.
func (r *SettledReader) TaskLanding(ctx context.Context, taskID string) (bool, error) {
	var landing bool
	err := r.pool.QueryRow(ctx, `SELECT target_ref IS NOT NULL FROM tasks WHERE id::text = $1`, taskID).Scan(&landing)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrTaskNotFound
	}
	if err != nil {
		return false, fmt.Errorf("read the task's landing target: %w", err)
	}
	return landing, nil
}

// TaskBase reads a stored task's immutable base commit: the recorded base of a review collected at
// start. An unknown id, a malformed one included, is ErrTaskNotFound.
func (r *SettledReader) TaskBase(ctx context.Context, taskID string) (string, error) {
	var base string
	err := r.pool.QueryRow(ctx, `SELECT base_commit FROM tasks WHERE id::text = $1`, taskID).Scan(&base)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTaskNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read the task's base commit: %w", err)
	}
	return base, nil
}

// ReviewArtifact reads the review artifact of a settled attempt (settled port), or
// ErrNoReviewArtifact.
func (r *SettledReader) ReviewArtifact(ctx context.Context, attemptID string) (StoredReviewArtifact, error) {
	var a StoredReviewArtifact
	var digest *string
	err := r.pool.QueryRow(ctx,
		`SELECT attempt_id::text, task_id::text, base_commit, final_commit, complete, reason, diff, diff_digest, collected_at
		   FROM settled_reviews WHERE attempt_id::text = $1`, attemptID).
		Scan(&a.AttemptID, &a.TaskID, &a.BaseCommit, &a.FinalCommit, &a.Complete, &a.Reason, &a.Diff, &digest, &a.CollectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredReviewArtifact{}, ErrNoReviewArtifact
	}
	if err != nil {
		return StoredReviewArtifact{}, fmt.Errorf("read review artifact: %w", err)
	}
	if digest != nil {
		a.DiffDigest = *digest
	}
	return a, nil
}

const decisionColumns = `id::text, task_id::text, attempt_id::text, final_commit, verdict_revision, evidence_digest, snapshot_digest,
	target_repository, target_ref, expected_old, review_digest, action, reason, account_id::text, decided_at,
	coalesce(via, ''), coalesce(token_kind, ''), coalesce(role, ''),
	coalesce(policy_digest, '')`

func scanDecision(row pgx.Row) (StoredDecision, error) {
	var d StoredDecision
	err := row.Scan(&d.ID, &d.TaskID, &d.AttemptID, &d.FinalCommit, &d.VerdictRevision, &d.EvidenceDigest, &d.SnapshotDigest,
		&d.Repository, &d.Ref, &d.ExpectedOld, &d.ReviewDigest, &d.Action, &d.Reason, &d.AccountID, &d.DecidedAt,
		&d.Via, &d.TokenKind, &d.Role, &d.PolicyDigest)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredDecision{}, ErrNoDecision
	}
	if err != nil {
		return StoredDecision{}, fmt.Errorf("read decision: %w", err)
	}
	return d, nil
}

// Decision reads one decision by its id (settled port), or ErrNoDecision.
func (r *SettledReader) Decision(ctx context.Context, id string) (StoredDecision, error) {
	return scanDecision(r.pool.QueryRow(ctx, `SELECT `+decisionColumns+` FROM settled_decisions WHERE id::text = $1`, id))
}

// TaskDecision reads the decision of a task (there is at most one, Q1), or ErrNoDecision.
func (r *SettledReader) TaskDecision(ctx context.Context, taskID string) (StoredDecision, error) {
	return scanDecision(r.pool.QueryRow(ctx, `SELECT `+decisionColumns+` FROM settled_decisions WHERE task_id::text = $1`, taskID))
}

// DecisionDB is a pool connected as uw_ledger, checked when it is made, from which only the
// decision write port is built: how the API receives its one write login for decisions without a
// pgx handle of its own.
type DecisionDB struct{ pool *pgxpool.Pool }

// NewDecisionDB refuses a nil pool and a pool of any login other than uw_ledger.
func NewDecisionDB(ctx context.Context, pool *pgxpool.Pool) (*DecisionDB, error) {
	if err := checkLogin(ctx, pool, ledgerRole, "decision"); err != nil {
		return nil, err
	}
	return &DecisionDB{pool: pool}, nil
}

// NewDecisionWriterOf is the decision write port over d. The decision-port guard allows it only in
// the API package.
func NewDecisionWriterOf(d *DecisionDB) *DecisionWriter { return NewDecisionWriter(d.pool) }
