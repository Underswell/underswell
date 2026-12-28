-- +goose Up
-- The settled side's read of verdicts (data-flow contract row 33: the run view and the verifier's
-- recovery read verdicts through the settled read port). Runs as uw_owner with search_path = uw. A
-- verdict exists only for a settled attempt (foreign key) and is never changed, so every row is
-- settled; uw_reader still gets no base table, only this view.
CREATE VIEW settled_verdicts AS
    SELECT attempt_id, revision, evidence_digest, snapshot_digest, product, step, outcome, gates, rerun, agree, reason, judged_at
    FROM verdicts;

REVOKE ALL ON settled_verdicts FROM PUBLIC;
GRANT SELECT ON settled_verdicts TO uw_reader;
