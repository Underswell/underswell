-- +goose Up
-- Core schema of attempts and the evidence ledger. Runs as uw_owner with search_path = uw. Error
-- codes raised here:
--   UW001 rows are append-only      UW002 the attempt is closed (ledger)
--   UW003 ledger rule broken        UW004 settle refused

CREATE TABLE tasks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project     text NOT NULL CHECK (project <> ''),
    base_commit text NOT NULL CHECK (base_commit ~ '^[0-9a-f]{40}$'),
    instruction text NOT NULL CHECK (instruction <> ''),
    created_by  text NOT NULL CHECK (created_by <> ''),
    created_at  timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- Live state of an attempt (engine only). Never an input to judging.
CREATE TABLE attempt_runs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id         uuid NOT NULL REFERENCES tasks (id),
    engine_instance text NOT NULL CHECK (engine_instance <> ''),
    phase           text NOT NULL CHECK (phase <> ''),
    heartbeat_at    timestamptz,
    started_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    ended_at        timestamptz
);
-- Step 1 rule: at most one open attempt in the whole system (it protects the CLI
-- session). The index alone holds, whatever the callers do with locks.
CREATE UNIQUE INDEX attempt_runs_one_open ON attempt_runs ((true)) WHERE ended_at IS NULL;
CREATE UNIQUE INDEX attempt_runs_one_open_per_task ON attempt_runs (task_id) WHERE ended_at IS NULL;

-- Settled record of a finished attempt, written once.
CREATE TABLE attempts (
    id            uuid PRIMARY KEY REFERENCES attempt_runs (id),
    task_id       uuid NOT NULL REFERENCES tasks (id),
    ordinal       integer NOT NULL CHECK (ordinal >= 1),
    model         text NOT NULL CHECK (model <> ''),
    status        text NOT NULL CHECK (status IN ('succeeded', 'failed', 'errored')),
    reason        text NOT NULL DEFAULT '',
    final_commit  text CHECK (final_commit ~ '^[0-9a-f]{40}$'),
    usage         jsonb NOT NULL DEFAULT '{}',
    started_at    timestamptz NOT NULL,
    ended_at      timestamptz NOT NULL,
    ledger_count  integer NOT NULL CHECK (ledger_count >= 0),
    last_sequence integer NOT NULL CHECK (last_sequence >= 0),
    settled_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (task_id, ordinal)
);

CREATE TABLE ledger_entries (
    attempt_id  uuid NOT NULL REFERENCES attempt_runs (id),
    sequence    integer NOT NULL CHECK (sequence >= 1),
    subject     text NOT NULL CHECK (subject <> ''),
    kind        text NOT NULL CHECK (kind <> ''),
    revision    integer NOT NULL CHECK (revision >= 1),
    digest      text NOT NULL CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
    payload     jsonb NOT NULL CHECK (octet_length(payload::text) <= 1048576),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (attempt_id, sequence),
    UNIQUE (attempt_id, subject, revision)
);

-- +goose StatementBegin
CREATE FUNCTION forbid_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% on % is not allowed: these rows are append-only', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'UW001';
END
$$;
-- +goose StatementEnd

CREATE TRIGGER tasks_immutable BEFORE UPDATE OR DELETE ON tasks
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER tasks_no_truncate BEFORE TRUNCATE ON tasks
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER attempts_immutable BEFORE UPDATE OR DELETE ON attempts
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER attempts_no_truncate BEFORE TRUNCATE ON attempts
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER ledger_entries_immutable BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER ledger_entries_no_truncate BEFORE TRUNCATE ON ledger_entries
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER attempt_runs_no_truncate BEFORE TRUNCATE ON attempt_runs
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- A run may change only while open, and never its identity columns.
-- +goose StatementBegin
CREATE FUNCTION attempt_runs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'DELETE on attempt_runs is not allowed' USING ERRCODE = 'UW001';
    END IF;
    IF OLD.ended_at IS NOT NULL THEN
        RAISE EXCEPTION 'attempt run % is closed and cannot change', OLD.id USING ERRCODE = 'UW001';
    END IF;
    IF NEW.id <> OLD.id OR NEW.task_id <> OLD.task_id
       OR NEW.engine_instance <> OLD.engine_instance OR NEW.started_at <> OLD.started_at THEN
        RAISE EXCEPTION 'identity columns of attempt run % cannot change', OLD.id USING ERRCODE = 'UW001';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER attempt_runs_guard BEFORE UPDATE OR DELETE ON attempt_runs
    FOR EACH ROW EXECUTE FUNCTION attempt_runs_guard();

-- Settling is ONE insert: it fills the counts from the ledger, assigns the
-- ordinal, and closes the run, atomically. The engine cannot close a run any
-- other way (it has no UPDATE on ended_at).
-- +goose StatementBegin
CREATE FUNCTION attempts_settle() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    r    attempt_runs%ROWTYPE;
    n    integer;
    last integer;
BEGIN
    SELECT * INTO r FROM attempt_runs WHERE id = NEW.id FOR UPDATE;
    IF NOT FOUND OR r.ended_at IS NOT NULL OR r.task_id <> NEW.task_id THEN
        RAISE EXCEPTION 'attempt % cannot be settled: unknown, already closed, or for another task', NEW.id
            USING ERRCODE = 'UW004';
    END IF;
    SELECT count(*), COALESCE(max(sequence), 0) INTO n, last FROM ledger_entries WHERE attempt_id = NEW.id;
    NEW.ledger_count  := n;
    NEW.last_sequence := last;
    NEW.started_at    := r.started_at;
    NEW.ended_at      := clock_timestamp();
    NEW.ordinal       := COALESCE((SELECT max(ordinal) FROM attempts WHERE task_id = NEW.task_id), 0) + 1;
    UPDATE attempt_runs SET ended_at = NEW.ended_at, phase = 'settled' WHERE id = NEW.id;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER attempts_settle BEFORE INSERT ON attempts
    FOR EACH ROW EXECUTE FUNCTION attempts_settle();

-- Appending: serialized per attempt; sequence and revision are assigned here, so
-- the writer cannot skip or reuse them. Refused once the attempt is closed.
-- +goose StatementBegin
CREATE FUNCTION ledger_entries_append() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    run_found   boolean;
    run_ended   timestamptz;
    prev_rev    integer;
    prev_digest text;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.attempt_id::text, 0));
    SELECT true, ended_at INTO run_found, run_ended FROM attempt_runs WHERE id = NEW.attempt_id FOR SHARE;
    IF run_found IS TRUE AND run_ended IS NOT NULL THEN
        RAISE EXCEPTION 'attempt % is closed: its evidence set is settled', NEW.attempt_id USING ERRCODE = 'UW002';
    END IF;
    -- An unknown attempt is left to the foreign key.
    NEW.sequence := COALESCE((SELECT max(sequence) FROM ledger_entries WHERE attempt_id = NEW.attempt_id), 0) + 1;
    SELECT revision, digest INTO prev_rev, prev_digest FROM ledger_entries
        WHERE attempt_id = NEW.attempt_id AND subject = NEW.subject ORDER BY revision DESC LIMIT 1;
    IF FOUND THEN
        IF prev_digest = NEW.digest THEN
            RAISE EXCEPTION 'subject % already has this exact content as its latest revision', NEW.subject
                USING ERRCODE = 'UW003';
        END IF;
        NEW.revision := prev_rev + 1;
    ELSE
        NEW.revision := 1;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER ledger_entries_append BEFORE INSERT ON ledger_entries
    FOR EACH ROW EXECUTE FUNCTION ledger_entries_append();

-- Read ports. The reader sees only settled attempts and a progress view with no
-- result fields. Views run with the owner's rights; the reader has no grant on
-- the base tables.
CREATE VIEW settled_attempts AS
    SELECT id, task_id, ordinal, model, status, reason, final_commit, usage,
           started_at, ended_at, ledger_count, last_sequence, settled_at
    FROM attempts;
CREATE VIEW settled_ledger AS
    SELECT l.attempt_id, l.sequence, l.subject, l.kind, l.revision, l.digest, l.payload, l.recorded_at
    FROM ledger_entries l JOIN attempts a ON a.id = l.attempt_id;
CREATE VIEW attempt_progress AS
    SELECT id, task_id, phase, started_at, (ended_at IS NOT NULL) AS finished
    FROM attempt_runs;

-- Privileges. Nothing is granted to PUBLIC.
REVOKE ALL ON ALL TABLES IN SCHEMA uw FROM PUBLIC;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA uw FROM PUBLIC;

-- uw_engine: tasks, the live table, and the single settling insert.
GRANT SELECT, INSERT ON tasks TO uw_engine;
GRANT UPDATE (id) ON tasks TO uw_engine;      -- needed for SELECT ... FOR UPDATE; the trigger refuses any real update
GRANT SELECT, INSERT ON attempt_runs TO uw_engine;
GRANT UPDATE (phase, heartbeat_at) ON attempt_runs TO uw_engine;
GRANT SELECT, INSERT ON attempts TO uw_engine;

-- uw_ledger: INSERT on the ledger and nothing else.
GRANT INSERT ON ledger_entries TO uw_ledger;

-- uw_reader: tasks and the two settled views plus progress; no base tables.
GRANT SELECT ON tasks, settled_attempts, settled_ledger, attempt_progress TO uw_reader;
