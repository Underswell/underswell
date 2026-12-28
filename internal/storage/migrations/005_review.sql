-- +goose Up
-- Step 5 part 1: the landing target, the review artifact and the owner's decision. Runs as
-- uw_owner with search_path = uw. Error codes raised here:
--   UW006 the review artifact does not bind to the settled candidate of a targeted task
--   UW007 the decision does not bind exactly to an approvable candidate UW008 the task
--   already has a decision

-- The landing target is part of the task's immutable input: given at task start, from owner
-- configuration and a trusted ref read, or absent. The expected old target commit is the task's
-- base commit (its condition), so it is not stored twice. A task without a target creates no
-- approval or landing state.
ALTER TABLE tasks
    ADD COLUMN target_repository text CHECK (target_repository ~ '^[a-z0-9][a-z0-9_.-]{0,127}$'),
    ADD COLUMN target_ref text CHECK (
        target_ref ~ '^refs/heads/[A-Za-z0-9_][A-Za-z0-9_./-]*$'
        AND target_ref !~ '(\.\.|//|/\.|\.lock$|\.lock/|/$|\.$)'),
    ADD CONSTRAINT tasks_target_whole CHECK ((target_repository IS NULL) = (target_ref IS NULL));

-- The settled review diff of a final candidate: the bounded output of the trusted collector, or
-- the reason it is incomplete. The cap is storage.ReviewDiffCap (72a-1, 256 KiB); an incomplete
-- artifact keeps no diff and refuses approval.
CREATE TABLE review_artifacts (
    attempt_id   uuid PRIMARY KEY REFERENCES attempts (id),
    task_id      uuid NOT NULL REFERENCES tasks (id),
    base_commit  text NOT NULL CHECK (base_commit ~ '^[0-9a-f]{40}$'),
    final_commit text NOT NULL CHECK (final_commit ~ '^[0-9a-f]{40}$'),
    complete     boolean NOT NULL,
    reason       text NOT NULL DEFAULT '' CHECK (octet_length(reason) <= 4096),
    diff         bytea CHECK (octet_length(diff) <= 262144),
    diff_digest  text CHECK (diff_digest ~ '^sha256:[0-9a-f]{64}$'),
    collected_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT review_artifacts_shape CHECK (
        (complete AND diff IS NOT NULL AND diff_digest IS NOT NULL AND reason = '')
        OR (NOT complete AND diff IS NULL AND diff_digest IS NULL AND reason <> ''))
);

-- The owner's decision: approve or reject one exact candidate and target, by the one owner
-- account. Approval is the landing intent; it never says the Git write happened.
CREATE TABLE owner_decisions (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id           uuid NOT NULL REFERENCES tasks (id),
    attempt_id        uuid NOT NULL REFERENCES attempts (id),
    final_commit      text NOT NULL,
    verdict_revision  integer NOT NULL,
    evidence_digest   text NOT NULL,
    snapshot_digest   text NOT NULL,
    target_repository text NOT NULL,
    target_ref        text NOT NULL,
    expected_old      text NOT NULL,
    review_digest     text NOT NULL,
    action            text NOT NULL CHECK (action IN ('approve', 'reject')),
    reason            text NOT NULL DEFAULT '' CHECK (octet_length(reason) <= 4096),
    account_id        uuid NOT NULL REFERENCES accounts (id),
    decided_at        timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT owner_decisions_one_per_task UNIQUE (task_id)
);

CREATE TRIGGER review_artifacts_immutable BEFORE UPDATE OR DELETE ON review_artifacts
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER review_artifacts_no_truncate BEFORE TRUNCATE ON review_artifacts
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER owner_decisions_immutable BEFORE UPDATE OR DELETE ON owner_decisions
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER owner_decisions_no_truncate BEFORE TRUNCATE ON owner_decisions
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- The artifact binds to a settled attempt of a targeted task, at that attempt's final commit and
-- the task's base, and its digest is the digest of its bytes. An unsettled attempt is left to the
-- foreign key.
-- +goose StatementBegin
CREATE FUNCTION review_artifacts_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    a attempts%ROWTYPE;
    t tasks%ROWTYPE;
BEGIN
    SELECT * INTO a FROM attempts WHERE id = NEW.attempt_id;
    IF NOT FOUND THEN
        RETURN NEW;
    END IF;
    SELECT * INTO t FROM tasks WHERE id = a.task_id;
    IF a.task_id <> NEW.task_id THEN
        RAISE EXCEPTION 'attempt % is not an attempt of task %', NEW.attempt_id, NEW.task_id USING ERRCODE = 'UW006';
    ELSIF t.target_ref IS NULL THEN
        RAISE EXCEPTION 'task % has no landing target, so it has no review', NEW.task_id USING ERRCODE = 'UW006';
    ELSIF a.final_commit IS DISTINCT FROM NEW.final_commit THEN
        RAISE EXCEPTION 'the final commit of the review is not the final commit of attempt %', NEW.attempt_id USING ERRCODE = 'UW006';
    ELSIF t.base_commit <> NEW.base_commit THEN
        RAISE EXCEPTION 'the base of the review is not the base commit of task %', NEW.task_id USING ERRCODE = 'UW006';
    ELSIF NEW.complete AND NEW.diff_digest IS DISTINCT FROM 'sha256:' || encode(sha256(NEW.diff), 'hex') THEN
        RAISE EXCEPTION 'the digest of the review of attempt % is not the digest of its diff', NEW.attempt_id USING ERRCODE = 'UW006';
    END IF;
    NEW.collected_at := clock_timestamp();
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER review_artifacts_bind BEFORE INSERT ON review_artifacts
    FOR EACH ROW EXECUTE FUNCTION review_artifacts_bind();

-- The decision binds every field of the candidate and the target at the insert: the task's
-- final attempt, succeeded and settled with no open run on the task; its final commit; its
-- passing verdict's revision, evidence digest and snapshot digest; the task's target and base;
-- the complete review's digest; and the one owner account. A task with a decision refuses every
-- later one, checked under a per-task lock before the binding, so a different or wrong request
-- still gets the conflict and the original decision.
-- +goose StatementBegin
CREATE FUNCTION owner_decisions_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    a attempts%ROWTYPE;
    t tasks%ROWTYPE;
    v verdicts%ROWTYPE;
    r review_artifacts%ROWTYPE;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('owner_decisions:' || NEW.task_id::text, 0));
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
CREATE TRIGGER owner_decisions_bind BEFORE INSERT ON owner_decisions
    FOR EACH ROW EXECUTE FUNCTION owner_decisions_bind();

-- Settled reads (S1: reads go through the settled port only). Both tables hold only immutable rows
-- bound to settled attempts, so every row is settled.
CREATE VIEW settled_reviews AS
    SELECT attempt_id, task_id, base_commit, final_commit, complete, reason, diff, diff_digest, collected_at
    FROM review_artifacts;
CREATE VIEW settled_decisions AS
    SELECT id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
           target_repository, target_ref, expected_old, review_digest, action, reason, account_id, decided_at
    FROM owner_decisions;

REVOKE ALL ON review_artifacts, owner_decisions, settled_reviews, settled_decisions FROM PUBLIC;
REVOKE ALL ON FUNCTION review_artifacts_bind(), owner_decisions_bind() FROM PUBLIC;

-- uw_ledger: INSERT on the new append-only tables and nothing else (no new login).
GRANT INSERT ON review_artifacts, owner_decisions TO uw_ledger;
-- uw_reader: the settled views only.
GRANT SELECT ON settled_reviews, settled_decisions TO uw_reader;
