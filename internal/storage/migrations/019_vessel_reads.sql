-- +goose Up
-- UW Vessel reads: uw_reader reads the runner registrations, each runner's latest report, its token facts and the
-- execution list through these views only. A view runs with its owner's rights, so uw_reader gets no grant on a
-- table. No view names secret_digest, a spec, a result or any bytes; token ids are the public half the runner's
-- credential command prints. No table changes.
CREATE VIEW vessel_runner_overview AS
SELECT r.id AS runner_id, r.name, r.registered_by, r.created_at AS registered_at, r.retired_at,
       p.reported_at AS last_hello_at, p.hello
FROM vessel_runners r
LEFT JOIN LATERAL (SELECT reported_at, hello FROM vessel_runner_reports
                   WHERE runner_id = r.id ORDER BY reported_at DESC LIMIT 1) p ON true;
CREATE VIEW vessel_runner_token_facts AS
SELECT id AS token_id, runner_id, created_at, expires_at, revoked_at
FROM vessel_runner_tokens;
CREATE VIEW vessel_instance_read AS
SELECT id AS server_instance_id
FROM vessel_instance;
CREATE VIEW vessel_execution_list AS
SELECT e.id AS execution_id, j.id AS job_id, j.origin_kind, j.origin_task_id, j.product, j.created_by, j.created_at,
       j.os, j.arch, j.timeout_seconds, e.runner_id, r.name AS runner_name, e.assigned_at, e.heartbeat_at,
       e.runner_phase, e.cancel_requested_at, e.settled_at
FROM vessel_jobs j JOIN vessel_executions e ON e.job_id = j.id
LEFT JOIN vessel_runners r ON r.id = e.runner_id;
REVOKE ALL ON vessel_runner_overview, vessel_runner_token_facts, vessel_instance_read, vessel_execution_list FROM PUBLIC;
GRANT SELECT ON vessel_runner_overview, vessel_runner_token_facts, vessel_instance_read, vessel_execution_list TO uw_reader;

-- +goose Down
-- The release way back restores the backup. This Down drops the four views; no table changes.
DROP VIEW vessel_execution_list;
DROP VIEW vessel_instance_read;
DROP VIEW vessel_runner_token_facts;
DROP VIEW vessel_runner_overview;
