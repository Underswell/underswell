-- +goose Up
-- Two execution slots. 001's rule "at most one open attempt" becomes "at most one open attempt per
-- slot", and a CHECK bounds the slot, so the database still holds the ceiling. The per-task index (001)
-- stays. DEFAULT 1: an insert that names no slot opens on slot 1, and every row so far ran in the one
-- slot.
ALTER TABLE attempt_runs
    ADD COLUMN slot smallint NOT NULL DEFAULT 1,
    ADD CONSTRAINT attempt_runs_slot_range CHECK (slot BETWEEN 1 AND 2);
CREATE UNIQUE INDEX attempt_runs_one_open_per_slot ON attempt_runs (slot) WHERE ended_at IS NULL;
DROP INDEX attempt_runs_one_open;

-- 001's guard, with the slot among the identity columns.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION attempt_runs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'DELETE on attempt_runs is not allowed' USING ERRCODE = 'UW001';
    END IF;
    IF OLD.ended_at IS NOT NULL THEN
        RAISE EXCEPTION 'attempt run % is closed and cannot change', OLD.id USING ERRCODE = 'UW001';
    END IF;
    IF NEW.id <> OLD.id OR NEW.task_id <> OLD.task_id
       OR NEW.engine_instance <> OLD.engine_instance OR NEW.started_at <> OLD.started_at
       OR NEW.slot <> OLD.slot THEN
        RAISE EXCEPTION 'identity columns of attempt run % cannot change', OLD.id USING ERRCODE = 'UW001';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- The progress port shows the slot (added at the end; 001's grant stays).
CREATE OR REPLACE VIEW attempt_progress AS
    SELECT id, task_id, phase, started_at, (ended_at IS NOT NULL) AS finished, slot
    FROM attempt_runs;

-- The rebuild record: a candidate gone stale after another lane landed is rebuilt as a NEW task of the same product
-- at the new head, linked here to its source's passing, completely reviewed final candidate. One immutable row per
-- rebuild task, written by uw_engine before the rebuild task's attempt (task, record, attempt in one transaction or
-- one WITH chain); two tries per (source, new base). The rebuilt candidate needs its own decision.
CREATE TABLE task_rebuilds (
    task_id             uuid PRIMARY KEY REFERENCES tasks (id),
    source_task_id      uuid NOT NULL REFERENCES tasks (id),
    source_attempt_id   uuid NOT NULL REFERENCES attempts (id),
    source_final_commit text NOT NULL CHECK (source_final_commit ~ '^[0-9a-f]{40}$'),
    old_base            text NOT NULL CHECK (old_base ~ '^[0-9a-f]{40}$'),
    new_base            text NOT NULL CHECK (new_base ~ '^[0-9a-f]{40}$'),
    try                 integer NOT NULL CHECK (try IN (1, 2)),
    created_at          timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT task_rebuilds_one_per_try UNIQUE (source_task_id, new_base, try),
    CONSTRAINT task_rebuilds_moves CHECK (old_base <> new_base),
    CONSTRAINT task_rebuilds_not_itself CHECK (task_id <> source_task_id)
);
CREATE TRIGGER task_rebuilds_immutable BEFORE UPDATE OR DELETE ON task_rebuilds
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER task_rebuilds_no_truncate BEFORE TRUNCATE ON task_rebuilds
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- UW010: the rebuild does not bind to a passing, reviewed candidate of its source and to its own task.
-- +goose StatementBegin
CREATE FUNCTION task_rebuilds_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    s tasks%ROWTYPE;
    n tasks%ROWTYPE;
    a attempts%ROWTYPE;
    v verdicts%ROWTYPE;
    r review_artifacts%ROWTYPE;
BEGIN
    SELECT * INTO s FROM tasks WHERE id = NEW.source_task_id;
    SELECT * INTO n FROM tasks WHERE id = NEW.task_id;
    IF s.id IS NULL OR n.id IS NULL THEN
        -- Unknown or not visible: refused, so the binding is never skipped.
        RAISE EXCEPTION 'the source task or the rebuild task is not visible: write the rebuild task before its record'
            USING ERRCODE = 'UW010';
    END IF;
    IF s.target_ref IS NULL THEN
        RAISE EXCEPTION 'source task % has no landing target: nothing to rebuild', s.id USING ERRCODE = 'UW010';
    END IF;
    IF NEW.old_base <> s.base_commit THEN
        RAISE EXCEPTION 'the old base is not the base commit of source task %', s.id USING ERRCODE = 'UW010';
    END IF;
    IF NEW.new_base <> n.base_commit THEN
        RAISE EXCEPTION 'the new base is not the base commit of rebuild task %', n.id USING ERRCODE = 'UW010';
    END IF;
    IF n.target_repository IS DISTINCT FROM s.target_repository OR n.target_ref IS DISTINCT FROM s.target_ref
       OR n.instruction <> s.instruction OR n.product_input IS DISTINCT FROM s.product_input
       OR n.project <> s.project THEN
        RAISE EXCEPTION 'rebuild task % is not its source task % at a new base', n.id, s.id USING ERRCODE = 'UW010';
    END IF;
    SELECT * INTO a FROM attempts WHERE id = NEW.source_attempt_id;
    IF NOT FOUND OR a.task_id <> s.id OR a.status <> 'succeeded' OR a.final_commit IS DISTINCT FROM NEW.source_final_commit
       OR EXISTS (SELECT 1 FROM attempts WHERE task_id = s.id AND ordinal > a.ordinal) THEN
        RAISE EXCEPTION 'attempt % is not the succeeded final attempt of source task % at that commit', NEW.source_attempt_id, s.id
            USING ERRCODE = 'UW010';
    END IF;
    SELECT * INTO v FROM verdicts WHERE attempt_id = a.id;
    IF NOT FOUND OR v.outcome <> 'pass' THEN
        RAISE EXCEPTION 'the source candidate % has no passing verdict', a.id USING ERRCODE = 'UW010';
    END IF;
    SELECT * INTO r FROM review_artifacts WHERE attempt_id = a.id;
    IF NOT FOUND OR NOT r.complete THEN
        RAISE EXCEPTION 'the source candidate % has no complete review', a.id USING ERRCODE = 'UW010';
    END IF;
    IF EXISTS (SELECT 1 FROM attempt_runs WHERE task_id = n.id) THEN
        RAISE EXCEPTION 'rebuild task % already has an attempt: the record comes first', n.id USING ERRCODE = 'UW010';
    END IF;
    NEW.created_at := clock_timestamp(); -- the writer cannot date its own record
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER task_rebuilds_bind BEFORE INSERT ON task_rebuilds
    FOR EACH ROW EXECUTE FUNCTION task_rebuilds_bind();

REVOKE ALL ON task_rebuilds FROM PUBLIC;
REVOKE ALL ON FUNCTION task_rebuilds_bind() FROM PUBLIC;
GRANT SELECT, INSERT ON task_rebuilds TO uw_engine;
GRANT SELECT ON task_rebuilds TO uw_reader;

-- One ledger entry's payload may be 16 MiB of jsonb text, not 1 MiB (001's column CHECK; a large
-- tracked tree's manifests broke it). Same name, 001 not rewritten; ADD CONSTRAINT reads every row
-- once, all of them under the old ceiling.
ALTER TABLE ledger_entries
    DROP CONSTRAINT ledger_entries_payload_check,
    ADD CONSTRAINT ledger_entries_payload_check CHECK (octet_length(payload::text) <= 16777216);

-- +goose Down
-- Never run by a release's way back (010:5-6). It fails while two attempts are open.
-- 001's 1 MiB ceiling comes back only if no entry is over it (entries are never deleted).
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM ledger_entries WHERE octet_length(payload::text) > 1048576) THEN
        RAISE EXCEPTION 'a ledger entry is over 1 MiB: 001''s payload ceiling cannot come back (017 down refused)';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE ledger_entries
    DROP CONSTRAINT ledger_entries_payload_check,
    ADD CONSTRAINT ledger_entries_payload_check CHECK (octet_length(payload::text) <= 1048576);
DROP TABLE task_rebuilds;
DROP FUNCTION task_rebuilds_bind();
DROP VIEW attempt_progress;
CREATE VIEW attempt_progress AS
    SELECT id, task_id, phase, started_at, (ended_at IS NOT NULL) AS finished
    FROM attempt_runs;
REVOKE ALL ON attempt_progress FROM PUBLIC;
GRANT SELECT ON attempt_progress TO uw_reader;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION attempt_runs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE UNIQUE INDEX attempt_runs_one_open ON attempt_runs ((true)) WHERE ended_at IS NULL;
DROP INDEX attempt_runs_one_open_per_slot;
ALTER TABLE attempt_runs DROP CONSTRAINT attempt_runs_slot_range, DROP COLUMN slot;
