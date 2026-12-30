-- +goose Up
-- Bosun: a decision's route may also be the policy, with the digest of the policy that decided. The account
-- stays the owner's (owner_decisions_bind). Rows before 030 are not touched. uw_ledger's INSERT of 005 is on
-- the table and covers the new column.
ALTER TABLE owner_decisions DROP CONSTRAINT owner_decisions_via_check,
    ADD CONSTRAINT owner_decisions_via_check CHECK (via IN ('session', 'bearer', 'policy')),
    ADD COLUMN policy_digest text CHECK (policy_digest ~ '^[0-9a-f]{64}$'),
    -- a digest exactly when the policy decides (NULL-safe)
    ADD CONSTRAINT owner_decisions_policy_whole CHECK ((coalesce(via, '') = 'policy') = (policy_digest IS NOT NULL));
CREATE OR REPLACE VIEW settled_decisions AS
    SELECT id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
           target_repository, target_ref, expected_old, review_digest, action, reason, account_id, decided_at,
           via, token_kind, role, policy_digest
    FROM owner_decisions;

-- +goose Down
-- The release way back restores the backup. This Down restores 018; it fails over a policy decision.
DROP VIEW settled_decisions;
CREATE VIEW settled_decisions AS
    SELECT id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
           target_repository, target_ref, expected_old, review_digest, action, reason, account_id, decided_at,
           via, token_kind, role
    FROM owner_decisions;
REVOKE ALL ON settled_decisions FROM PUBLIC;
GRANT SELECT ON settled_decisions TO uw_reader;
ALTER TABLE owner_decisions DROP CONSTRAINT owner_decisions_policy_whole, DROP COLUMN policy_digest,
    DROP CONSTRAINT owner_decisions_via_check,
    ADD CONSTRAINT owner_decisions_via_check CHECK (via IN ('session', 'bearer'));
