-- +goose Up
-- No lock key of its own for decisions. The decision trigger takes the task's row lock, the one
-- StartAttempt takes (SELECT ... FROM tasks WHERE id = ... FOR UPDATE), before its checks, so
-- the decisions of one task are serialized with each other and with the opening of an attempt
-- on that task. UNIQUE(task_id) stays the guarantee of Q1. The function is otherwise 005's,
-- unchanged.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION owner_decisions_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    a attempts%ROWTYPE;
    t tasks%ROWTYPE;
    v verdicts%ROWTYPE;
    r review_artifacts%ROWTYPE;
BEGIN
    PERFORM 1 FROM tasks WHERE id = NEW.task_id FOR UPDATE; -- the row lock StartAttempt takes (75-2)
    IF EXISTS (SELECT 1 FROM owner_decisions WHERE task_id = NEW.task_id) THEN
        RAISE EXCEPTION 'task % already has a decision', NEW.task_id USING ERRCODE = 'UW008';
    END IF;
    SELECT * INTO t FROM tasks WHERE id = NEW.task_id;
    IF NOT FOUND THEN
        RETURN NEW; -- left to the foreign key
    END IF;
    IF t.target_ref IS NULL THEN
        RAISE EXCEPTION 'task % has no landing target', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF NEW.target_repository IS DISTINCT FROM t.target_repository OR NEW.target_ref IS DISTINCT FROM t.target_ref THEN
        RAISE EXCEPTION 'the target is not the landing target of task %', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF NEW.expected_old IS DISTINCT FROM t.base_commit THEN
        RAISE EXCEPTION 'the expected old target commit is not the base commit of task %', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO a FROM attempts WHERE id = NEW.attempt_id;
    IF NOT FOUND OR a.task_id <> NEW.task_id THEN
        RAISE EXCEPTION 'attempt % is not a settled attempt of task %', NEW.attempt_id, NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF EXISTS (SELECT 1 FROM attempt_runs WHERE task_id = NEW.task_id AND ended_at IS NULL) THEN
        RAISE EXCEPTION 'task % has an open attempt: its workflow is not complete', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF EXISTS (SELECT 1 FROM attempts WHERE task_id = NEW.task_id AND ordinal > a.ordinal) THEN
        RAISE EXCEPTION 'attempt % is not the final attempt of task %', NEW.attempt_id, NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF a.status <> 'succeeded' THEN
        RAISE EXCEPTION 'attempt % did not succeed (%)', NEW.attempt_id, a.status USING ERRCODE = 'UW007';
    END IF;
    IF a.final_commit IS DISTINCT FROM NEW.final_commit THEN
        RAISE EXCEPTION 'the commit is not the final commit of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO v FROM verdicts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt % has no verdict', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.outcome <> 'pass' THEN
        RAISE EXCEPTION 'the verdict of attempt % is %, not pass', NEW.attempt_id, v.outcome USING ERRCODE = 'UW007';
    ELSIF v.revision <> NEW.verdict_revision THEN
        RAISE EXCEPTION 'the verdict revision is not the revision of the verdict of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.evidence_digest <> NEW.evidence_digest THEN
        RAISE EXCEPTION 'the evidence digest is not the one the verdict of attempt % judged', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.snapshot_digest IS NULL OR v.snapshot_digest <> NEW.snapshot_digest THEN
        RAISE EXCEPTION 'the snapshot digest is not the one the verdict of attempt % judged', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO r FROM review_artifacts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt % has no review', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF NOT r.complete THEN
        RAISE EXCEPTION 'the review of attempt % is incomplete: %', NEW.attempt_id, r.reason USING ERRCODE = 'UW007';
    ELSIF r.diff_digest <> NEW.review_digest THEN
        RAISE EXCEPTION 'the review digest is not the digest of the review of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
        RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW007';
    END IF;
    NEW.decided_at := clock_timestamp(); -- the writer cannot date its own decision
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- A decided task never runs again: opening an attempt on a task with a decision is refused with
-- UW009, under the same row lock, which the trigger takes itself so that no insert path can skip
-- it. It serializes the rows of one task only; the engine lock is unchanged.
-- +goose StatementBegin
CREATE FUNCTION attempt_runs_refuse_decided() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    PERFORM 1 FROM tasks WHERE id = NEW.task_id FOR UPDATE;
    IF EXISTS (SELECT 1 FROM owner_decisions WHERE task_id = NEW.task_id) THEN
        RAISE EXCEPTION 'task % has an owner decision: it never runs again', NEW.task_id USING ERRCODE = 'UW009';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER attempt_runs_refuse_decided BEFORE INSERT ON attempt_runs
    FOR EACH ROW EXECUTE FUNCTION attempt_runs_refuse_decided();
REVOKE ALL ON FUNCTION attempt_runs_refuse_decided() FROM PUBLIC;
