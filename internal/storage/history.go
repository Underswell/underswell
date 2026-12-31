package storage

// The reading of who did what (users design v3, section 6): the view who_did_what of migration 035, as uw_auth.
// First the lines of the range are found and counted by their keys; only the page's own lines are then read whole.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// HistoryLines is how many lines a page holds.
const HistoryLines = 25

// HistoryMost is where the count stops; the pages go as far as that.
const HistoryMost = 10000

// historyLimit is how long the whole reading may take, the wait for its turn and for a connection included; a
// variable, so that it can be made small.
var historyLimit = 3 * time.Second

// historyAtOnce is how many readings run at a time: fewer than the pool's connections, which sign-in needs too.
const historyAtOnce = 2

var errHistoryDeadline = errors.New("the reading's deadline")

// historyPause lets something happen between the reading's first statement and its instant; in the program, nothing.
var historyPause = func() {}

// ErrHistoryTooMany is a reading that passed its limit of time: the reader chooses fewer days.
var ErrHistoryTooMany = errors.New("too many lines to read in time")

// HistoryWho chooses who did it: an account, Bosun or the machine; the zero value is everybody.
type HistoryWho struct {
	ActorID        string
	Bosun, Machine bool
}

// HistoryWord is one typed word: it is found in a name, the thing or its title, or in an act of Acts, the codes whose
// sentence holds the word in the reader's language.
type HistoryWord struct {
	Text string
	Acts []string
}

// HistoryUpto is the instant of the first page: what belongs to the list and what matches a search is judged with
// the rows up to it, on every page. The zero value reads from now.
type HistoryUpto struct {
	At time.Time
}

// HistoryQuery is what a page asks. From is included and To is not; nil is no bound. Page starts at 1.
type HistoryQuery struct {
	From, To *time.Time
	Who      HistoryWho
	Words    []HistoryWord
	Page     int
	Upto     HistoryUpto
}

// HistoryLine is one line of the view. Source is act, bosun or policy; an empty text is a value that is not there.
type HistoryLine struct {
	Source                                           string
	At                                               time.Time
	ActorID, ActorName, Via, Act, Did, Outcome       string
	Mail, SubjectID, SubjectName, ThingKind, ThingID string
	Thing, About, Title, Reason                      string
	TaskID                                           string // a decision's line: its task, for a link
}

// HistoryPage is one page, the count of the lines that match and where the reading stands. More says that there are
// more than Total, which is then HistoryMost.
type HistoryPage struct {
	Lines []HistoryLine
	Total int
	More  bool
	Upto  HistoryUpto
}

// historyWhere is the filter of a query and its arguments.
func historyWhere(q HistoryQuery, upto HistoryUpto) (string, []any) {
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	// the database keeps microseconds and the driver cuts the rest: a bound is rounded up, so that it stays itself
	bound := func(t time.Time) string {
		return arg(t.Add(time.Microsecond - time.Nanosecond).Truncate(time.Microsecond))
	}
	where = append(where, "at <= "+arg(upto.At))
	if q.From != nil {
		where = append(where, "at >= "+bound(*q.From))
	}
	if q.To != nil {
		where = append(where, "at < "+bound(*q.To))
	}
	switch {
	case q.Who.ActorID != "":
		where = append(where, "actor_id = "+arg(q.Who.ActorID)+"::uuid")
	case q.Who.Bosun:
		where = append(where, "via = 'bosun'")
	case q.Who.Machine:
		where = append(where, "via = 'host'")
	}
	for _, w := range q.Words {
		// each thing that can hold the word is matched by itself: the people, the thing, the task's title, the act
		word := "uw_fold(" + arg(w.Text) + ")"
		people := "(SELECT id FROM accounts WHERE strpos(uw_fold(username), " + word + ") > 0)"
		found := "actor_id IN " + people + " OR subject_id IN " + people + " OR strpos(thing_folded, " + word + ") > 0" +
			" OR strpos(title_folded, " + word + ") > 0" +
			" OR via = 'bosun' AND strpos('bosun', " + word + ") > 0" // the name his lines show
		if len(w.Acts) > 0 {
			found += " OR code = ANY(" + arg(w.Acts) + ")"
		}
		where = append(where, "("+found+")")
	}
	return strings.Join(where, " AND "), args
}

// History reads one page: the count and the lines are one snapshot of the database. The whole reading has one
// deadline, historyLimit, and at most historyAtOnce run at a time.
func (s *AuthStore) History(ctx context.Context, q HistoryQuery) (HistoryPage, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, historyLimit, errHistoryDeadline)
	defer cancel()
	page, err := s.history(ctx, q)
	switch {
	case err == nil:
		return page, nil
	case errors.Is(context.Cause(ctx), errHistoryDeadline):
		return HistoryPage{}, ErrHistoryTooMany
	}
	return HistoryPage{}, fmt.Errorf("read who did what: %w", err)
}

func (s *AuthStore) history(ctx context.Context, q HistoryQuery) (HistoryPage, error) {
	select {
	case s.histories <- struct{}{}:
		defer func() { <-s.histories }()
	case <-ctx.Done():
		return HistoryPage{}, ctx.Err()
	}
	page := HistoryPage{Upto: q.Upto}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		// no compiling: it costs more than a second at 200,000 lines and saves nothing here; and a plan for these words
		// and days, never a kept one, which folds each word again at every line. The database's own limit stops a
		// statement that the driver could not.
		if _, err := tx.Exec(ctx, `SELECT set_config('statement_timeout', $1, true), set_config('jit', 'off', true),
			set_config('plan_cache_mode', 'force_custom_plan', true)`,
			fmt.Sprintf("%dms", max(historyLimit.Milliseconds(), 1))); err != nil {
			return err
		}
		historyPause()
		if page.Upto.At.IsZero() {
			// the transaction's instant is before its snapshot: nothing this page cannot see is older than it
			if err := tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&page.Upto.At); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('uw.history_upto', $1, true)",
			page.Upto.At.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		keys, total, err := historyKeys(ctx, tx, q, page.Upto)
		if err != nil {
			return err
		}
		page.Total, page.More = min(total, HistoryMost), total > HistoryMost
		page.Lines, err = historyRead(ctx, tx, keys)
		return err
	})
	return page, err
}

// historyKey names a line: its source and its id there; a policy's approval has id 0 and ref.
type historyKey struct {
	source string
	id     int64
	ref    string
}

// historyKeys is one page's keys in their order, and the count of the matching lines up to one past HistoryMost.
func historyKeys(ctx context.Context, tx pgx.Tx, q HistoryQuery, upto HistoryUpto) ([]historyKey, int, error) {
	where, args := historyWhere(q, upto)
	offset := (max(q.Page, 1) - 1) * HistoryLines
	view := "who_did_keys"
	if len(q.Words) > 0 {
		view = "who_did_search"
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`WITH found AS MATERIALIZED (
			SELECT source, id, at, ref FROM %s WHERE %s)
		SELECT c.total, k.source, k.id, k.ref
		FROM (SELECT count(*) AS total FROM (SELECT FROM found LIMIT %d) l) c
		LEFT JOIN LATERAL (SELECT source, id, at, coalesce(ref::text, '') AS ref FROM found
			ORDER BY at DESC, source, id DESC, ref LIMIT %d OFFSET %d) k ON true
		ORDER BY k.at DESC, k.source, k.id DESC, k.ref`,
		view, where, HistoryMost+1, max(min(HistoryLines, HistoryMost-offset), 0), offset), args...)
	if err != nil {
		return nil, 0, err
	}
	var keys []historyKey
	var total int
	var source, ref *string
	var id *int64
	_, err = pgx.ForEachRow(rows, []any{&total, &source, &id, &ref}, func() error {
		if source != nil {
			keys = append(keys, historyKey{*source, *id, *ref})
		}
		return nil
	})
	return keys, total, err
}

// historyRead reads the lines of the keys, whole, in the keys' order.
func historyRead(ctx context.Context, tx pgx.Tx, keys []historyKey) ([]HistoryLine, error) {
	lines := make([]HistoryLine, len(keys))
	if len(keys) == 0 {
		return lines, nil
	}
	var acts, bosun []int64
	var policy []string
	place := map[historyKey]int{}
	for i, k := range keys {
		place[k] = i
		switch k.source {
		case "act":
			acts = append(acts, k.id)
		case "bosun":
			bosun = append(bosun, k.id)
		default:
			policy = append(policy, k.ref)
		}
	}
	// one query for each source: each goes to its own rows by their keys
	const read = `SELECT id, coalesce(ref::text, ''), source, at, coalesce(actor_id::text, ''),
			coalesce(actor_name, ''), via, act, did, outcome, coalesce(mail_outcome, ''), coalesce(subject_id::text, ''),
			coalesce(subject_name, ''), thing_kind, thing_id, thing, about, title, reason,
			CASE WHEN thing_kind = 'decision' THEN coalesce(task_ref::text, '') ELSE '' END
		FROM who_did_what WHERE `
	rows, err := tx.Query(ctx, read+`source = 'act' AND id = ANY($1) UNION ALL `+
		read+`source = 'bosun' AND id = ANY($2) UNION ALL `+
		read+`source = 'policy' AND ref = ANY($3::uuid[])`, acts, bosun, policy)
	if err != nil {
		return nil, err
	}
	var id int64
	var ref string
	var l HistoryLine
	_, err = pgx.ForEachRow(rows, []any{&id, &ref, &l.Source, &l.At, &l.ActorID, &l.ActorName, &l.Via, &l.Act, &l.Did,
		&l.Outcome, &l.Mail, &l.SubjectID, &l.SubjectName, &l.ThingKind, &l.ThingID, &l.Thing, &l.About, &l.Title, &l.Reason, &l.TaskID},
		func() error {
			lines[place[historyKey{l.Source, id, ref}]] = l
			return nil
		})
	return lines, err
}

// Person is one account by its id and name.
type Person struct{ ID, Name string }

// People is everybody who has or had an account, by name.
func (s *AuthStore) People(ctx context.Context) ([]Person, error) {
	ctx, cancel := BeginActWithin(ctx) // the wait for a connection included
	defer cancel()
	rows, err := s.pool.Query(ctx, `SELECT id::text, username FROM accounts ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("read the people: %w", err)
	}
	people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
	if err != nil {
		return nil, fmt.Errorf("read the people: %w", err)
	}
	return people, nil
}
