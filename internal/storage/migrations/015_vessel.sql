-- +goose Up
-- UW Vessel C1: the runner listener's registrations, token digests, reports, jobs, inputs,
-- executions, artifacts and results. Runs as uw_owner with search_path = uw. No new role: uw_auth
-- holds the runners and their tokens, uw_engine the jobs and their settlement (the attempts
-- pattern), uw_reader the settled views. Errors: UW001 append-only or changed after it was set,
-- UW004 settle refused.

-- The stable instance id the runner pins at its first hello: one row, made here.
CREATE TABLE vessel_instance (
    id  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    one boolean NOT NULL DEFAULT true UNIQUE CHECK (one)
);
INSERT INTO vessel_instance DEFAULT VALUES;
CREATE TRIGGER vessel_instance_immutable BEFORE UPDATE OR DELETE ON vessel_instance
    FOR EACH ROW EXECUTE FUNCTION forbid_change();

CREATE TABLE vessel_runners (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text NOT NULL CHECK (name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    registered_by text NOT NULL CHECK (registered_by <> ''),
    created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
    retired_at    timestamptz
);

REVOKE ALL ON vessel_instance, vessel_runners FROM PUBLIC;
GRANT SELECT ON vessel_instance TO uw_engine;
GRANT SELECT ON vessel_runners TO uw_auth;
GRANT INSERT (name, registered_by) ON vessel_runners TO uw_auth;
GRANT UPDATE (retired_at) ON vessel_runners TO uw_auth;

-- A runner token: the existing bearer shape, bound to a runner; only the digest of the secret.
CREATE TABLE vessel_runner_tokens (
    id            text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{16}$'),
    runner_id     uuid NOT NULL REFERENCES vessel_runners (id),
    secret_digest bytea NOT NULL CHECK (octet_length(secret_digest) = 32),
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    CHECK (expires_at > created_at AND expires_at <= created_at + interval '7 days')
);

CREATE TABLE vessel_runner_reports (
    runner_id   uuid NOT NULL REFERENCES vessel_runners (id),
    reported_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    hello       jsonb NOT NULL CHECK (octet_length(hello::text) <= 65536)
);

REVOKE ALL ON vessel_runner_tokens, vessel_runner_reports FROM PUBLIC;
GRANT SELECT ON vessel_runner_tokens TO uw_auth;
GRANT INSERT (id, runner_id, secret_digest, expires_at) ON vessel_runner_tokens TO uw_auth;
GRANT UPDATE (revoked_at) ON vessel_runner_tokens TO uw_auth;
GRANT SELECT, INSERT ON vessel_runner_reports TO uw_engine;

-- A job, frozen at its creation: spec is the execution as assigned, without its claim id.
CREATE TABLE vessel_jobs (
    id              uuid PRIMARY KEY,
    origin_kind     text NOT NULL CHECK (origin_kind IN ('task', 'none')),
    origin_task_id  uuid REFERENCES tasks (id),
    product         text NOT NULL CHECK (product ~ '^[a-z][a-z0-9-]{0,31}$'),
    created_by      text NOT NULL CHECK (created_by <> ''),
    os              text NOT NULL CHECK (os ~ '^[a-z0-9]{1,16}$'),
    arch            text NOT NULL CHECK (arch ~ '^[a-z0-9]{1,16}$'),
    timeout_seconds integer NOT NULL CHECK (timeout_seconds >= 1),
    spec            bytea NOT NULL CHECK (octet_length(spec) <= 1048576),
    spec_digest     text NOT NULL CHECK (spec_digest ~ '^[0-9a-f]{64}$'),
    created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((origin_kind = 'task') = (origin_task_id IS NOT NULL))
);

CREATE TABLE vessel_inputs (
    job_id         uuid NOT NULL REFERENCES vessel_jobs (id),
    name           text NOT NULL CHECK (name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    kind           text NOT NULL CHECK (kind IN ('candidate', 'file')),
    attempt_id     uuid,
    commit_id      text CHECK (commit_id ~ '^[0-9a-f]{40}$'),
    content_digest text NOT NULL DEFAULT '',
    archive_sha256 text NOT NULL CHECK (archive_sha256 ~ '^[0-9a-f]{64}$'),
    bytes          bytea NOT NULL CHECK (octet_length(bytes) <= 33554432),
    PRIMARY KEY (job_id, name),
    CHECK ((kind = 'candidate') = (attempt_id IS NOT NULL AND commit_id IS NOT NULL))
);

CREATE TRIGGER vessel_jobs_immutable BEFORE UPDATE OR DELETE ON vessel_jobs
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_jobs_no_truncate BEFORE TRUNCATE ON vessel_jobs
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_inputs_immutable BEFORE UPDATE OR DELETE ON vessel_inputs
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_inputs_no_truncate BEFORE TRUNCATE ON vessel_inputs
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON vessel_jobs, vessel_inputs FROM PUBLIC;
GRANT SELECT, INSERT ON vessel_jobs, vessel_inputs TO uw_engine;

-- One execution per job in the MVP. The assignment is set once from NULL; nothing changes after
-- settled_at, which only the settle trigger sets; a runner holds at most one unsettled execution.
CREATE TABLE vessel_executions (
    id                  uuid PRIMARY KEY,
    job_id              uuid NOT NULL UNIQUE REFERENCES vessel_jobs (id),
    runner_id           uuid REFERENCES vessel_runners (id),
    claim_id            text UNIQUE CHECK (claim_id ~ '^[0-9a-f-]{36}$'),
    assigned_at         timestamptz,
    heartbeat_at        timestamptz,
    runner_phase        text NOT NULL DEFAULT '' CHECK (runner_phase ~ '^[a-z_]{0,32}$'),
    cancel_requested_at timestamptz,
    settled_at          timestamptz,
    created_at          timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX vessel_executions_one_per_runner ON vessel_executions (runner_id)
    WHERE runner_id IS NOT NULL AND settled_at IS NULL;

REVOKE ALL ON vessel_executions FROM PUBLIC;
GRANT SELECT ON vessel_executions TO uw_engine;
GRANT INSERT (id, job_id) ON vessel_executions TO uw_engine;

-- +goose StatementBegin
CREATE FUNCTION vessel_executions_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'DELETE on vessel_executions is not allowed' USING ERRCODE = 'UW001';
    END IF;
    IF OLD.settled_at IS NOT NULL THEN
        RAISE EXCEPTION 'execution % is settled and cannot change', OLD.id USING ERRCODE = 'UW001';
    END IF;
    IF NEW.id <> OLD.id OR NEW.job_id <> OLD.job_id OR NEW.created_at <> OLD.created_at
       OR (OLD.runner_id IS NOT NULL AND NEW.runner_id IS DISTINCT FROM OLD.runner_id)
       OR (OLD.claim_id IS NOT NULL AND NEW.claim_id IS DISTINCT FROM OLD.claim_id)
       OR (OLD.assigned_at IS NOT NULL AND NEW.assigned_at IS DISTINCT FROM OLD.assigned_at)
       OR (OLD.cancel_requested_at IS NOT NULL AND NEW.cancel_requested_at IS DISTINCT FROM OLD.cancel_requested_at) THEN
        RAISE EXCEPTION 'execution % changes a column that is set once', OLD.id USING ERRCODE = 'UW001';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER vessel_executions_guard BEFORE UPDATE OR DELETE ON vessel_executions
    FOR EACH ROW EXECUTE FUNCTION vessel_executions_guard();
CREATE TRIGGER vessel_executions_no_truncate BEFORE TRUNCATE ON vessel_executions
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON FUNCTION vessel_executions_guard() FROM PUBLIC;
GRANT UPDATE (runner_id, claim_id, assigned_at, heartbeat_at, runner_phase, cancel_requested_at) ON vessel_executions TO uw_engine;

CREATE TABLE vessel_artifacts (
    execution_id uuid NOT NULL REFERENCES vessel_executions (id),
    path         text NOT NULL CHECK (path <> '' AND length(path) <= 1024),
    sha256       text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size         bigint NOT NULL CHECK (size >= 0),
    bytes        bytea NOT NULL,
    PRIMARY KEY (execution_id, path),
    CHECK (octet_length(bytes) = size)
);

-- The settled record of an execution, written once; its insert is the settlement and the ack.
CREATE TABLE vessel_results (
    execution_id      uuid PRIMARY KEY REFERENCES vessel_executions (id),
    source            text NOT NULL CHECK (source IN ('runner', 'server')),
    runner_id         uuid REFERENCES vessel_runners (id),
    outcome           text NOT NULL CHECK (outcome ~ '^[a-z_]{1,40}$'),
    reason            text NOT NULL DEFAULT '' CHECK (length(reason) <= 4096),
    evidence_complete boolean NOT NULL,
    artifact_count    integer NOT NULL CHECK (artifact_count >= 0),
    result            bytea NOT NULL CHECK (octet_length(result) <= 8388608),
    result_digest     text NOT NULL CHECK (result_digest ~ '^[0-9a-f]{64}$'),
    ack_id            uuid NOT NULL DEFAULT gen_random_uuid(),
    stored_at         timestamptz NOT NULL DEFAULT clock_timestamp()
);

REVOKE ALL ON vessel_artifacts, vessel_results FROM PUBLIC;
GRANT SELECT, INSERT ON vessel_artifacts TO uw_engine;
GRANT SELECT ON vessel_results TO uw_engine;
GRANT INSERT (execution_id, source, runner_id, outcome, reason, evidence_complete, artifact_count, result, result_digest) ON vessel_results TO uw_engine;

-- An artifact is refused once its execution is settled.
-- +goose StatementBegin
CREATE FUNCTION vessel_artifacts_open() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM vessel_executions WHERE id = NEW.execution_id AND settled_at IS NOT NULL) THEN
        RAISE EXCEPTION 'execution % is settled: no artifact is added', NEW.execution_id USING ERRCODE = 'UW004';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER vessel_artifacts_open BEFORE INSERT ON vessel_artifacts
    FOR EACH ROW EXECUTE FUNCTION vessel_artifacts_open();
CREATE TRIGGER vessel_artifacts_immutable BEFORE UPDATE OR DELETE ON vessel_artifacts
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_artifacts_no_truncate BEFORE TRUNCATE ON vessel_artifacts
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_results_immutable BEFORE UPDATE OR DELETE ON vessel_results
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER vessel_results_no_truncate BEFORE TRUNCATE ON vessel_results
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON FUNCTION vessel_artifacts_open() FROM PUBLIC;

-- Settling is ONE insert, as attempts_settle: it locks the execution, refuses an unknown or settled
-- one, a runner row from another runner, a server row other than withdrawn while unassigned or
-- abandoned_by_administrator, and a count that differs from the stored artifacts; then it closes it.
-- +goose StatementBegin
CREATE FUNCTION vessel_results_settle() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    x vessel_executions%ROWTYPE;
    n integer;
BEGIN
    SELECT * INTO x FROM vessel_executions WHERE id = NEW.execution_id FOR UPDATE;
    IF NOT FOUND OR x.settled_at IS NOT NULL THEN
        RAISE EXCEPTION 'execution % cannot be settled: unknown or already settled', NEW.execution_id USING ERRCODE = 'UW004';
    END IF;
    IF NEW.source = 'runner' AND (x.runner_id IS NULL OR NEW.runner_id IS DISTINCT FROM x.runner_id
       OR NEW.outcome IN ('withdrawn', 'abandoned_by_administrator')) THEN
        RAISE EXCEPTION 'execution % is not settled by this runner', NEW.execution_id USING ERRCODE = 'UW004';
    END IF;
    IF NEW.source = 'server' AND NOT ((NEW.outcome = 'withdrawn' AND x.runner_id IS NULL)
       OR NEW.outcome = 'abandoned_by_administrator') THEN
        RAISE EXCEPTION 'execution % cannot be settled by the server as %', NEW.execution_id, NEW.outcome USING ERRCODE = 'UW004';
    END IF;
    SELECT count(*) INTO n FROM vessel_artifacts WHERE execution_id = NEW.execution_id;
    IF n <> NEW.artifact_count THEN
        RAISE EXCEPTION 'execution % has % artifacts, the result says %', NEW.execution_id, n, NEW.artifact_count USING ERRCODE = 'UW004';
    END IF;
    NEW.stored_at := clock_timestamp();
    UPDATE vessel_executions SET settled_at = NEW.stored_at WHERE id = NEW.execution_id;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER vessel_results_settle BEFORE INSERT ON vessel_results
    FOR EACH ROW EXECUTE FUNCTION vessel_results_settle();
REVOKE ALL ON FUNCTION vessel_results_settle() FROM PUBLIC;

-- The reads (uw_reader): each job with its live progress, and its settled result and artifacts.
CREATE VIEW vessel_job_progress AS
SELECT j.id AS job_id, e.id AS execution_id, j.origin_kind, j.origin_task_id, j.product, j.created_by, j.spec,
       j.created_at, e.runner_id, e.assigned_at, e.heartbeat_at, e.runner_phase, e.cancel_requested_at, e.settled_at
FROM vessel_jobs j JOIN vessel_executions e ON e.job_id = j.id;
CREATE VIEW settled_vessel_results AS
SELECT r.execution_id, e.job_id, r.source, r.runner_id, r.outcome, r.reason, r.evidence_complete,
       r.artifact_count, r.result, r.result_digest, r.ack_id, r.stored_at
FROM vessel_results r JOIN vessel_executions e ON e.id = r.execution_id;
CREATE VIEW settled_vessel_artifacts AS
SELECT a.execution_id, a.path, a.sha256, a.size, a.bytes
FROM vessel_artifacts a JOIN vessel_results r ON r.execution_id = a.execution_id;
REVOKE ALL ON vessel_job_progress, settled_vessel_results, settled_vessel_artifacts FROM PUBLIC;
GRANT SELECT ON vessel_job_progress, settled_vessel_results, settled_vessel_artifacts TO uw_reader;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP VIEW settled_vessel_artifacts;
DROP VIEW settled_vessel_results;
DROP VIEW vessel_job_progress;
DROP TRIGGER vessel_results_settle ON vessel_results;
DROP FUNCTION vessel_results_settle();
DROP TRIGGER vessel_artifacts_open ON vessel_artifacts;
DROP FUNCTION vessel_artifacts_open();
DROP TABLE vessel_results;
DROP TABLE vessel_artifacts;
DROP TRIGGER vessel_executions_guard ON vessel_executions;
DROP FUNCTION vessel_executions_guard();
DROP TABLE vessel_executions;
DROP TABLE vessel_inputs;
DROP TABLE vessel_jobs;
DROP TABLE vessel_runner_reports;
DROP TABLE vessel_runner_tokens;
DROP TABLE vessel_runners;
DROP TABLE vessel_instance;
