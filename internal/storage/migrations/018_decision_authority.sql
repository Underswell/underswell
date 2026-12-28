-- +goose Up
-- Console v2 S3a: each decision records its authority and each landing result its requester. Every new column is
-- nullable, so a row written before 018 reads "not recorded". The writer gives via and token_kind (the route is
-- known to the API only); the role is set here, at the insert.
ALTER TABLE owner_decisions
    ADD COLUMN via text CHECK (via IN ('session', 'bearer')),
    ADD COLUMN token_kind text CHECK (token_kind IN ('cli', 'pm', 'agent')),
    ADD COLUMN role text CHECK (role IN ('single-account-owner', 'owner')),
    -- a token kind exactly when the route is a bearer (NULL-safe: a NULL via with a kind is refused)
    ADD CONSTRAINT owner_decisions_route_whole CHECK ((coalesce(via, '') = 'bearer') = (token_kind IS NOT NULL));
ALTER TABLE landing_results ADD COLUMN requested_by uuid REFERENCES accounts (id);

-- While the installation has exactly one account, its owner decides as the single-account owner.
-- owner_decisions_bind admits the first account only; the writer cannot set the role.
-- +goose StatementBegin
CREATE FUNCTION owner_decisions_role() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    NEW.role := CASE WHEN (SELECT count(*) FROM accounts) = 1 THEN 'single-account-owner' ELSE 'owner' END;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER owner_decisions_role BEFORE INSERT ON owner_decisions
    FOR EACH ROW EXECUTE FUNCTION owner_decisions_role();
REVOKE ALL ON FUNCTION owner_decisions_role() FROM PUBLIC;

-- The settled views gain the new columns at their end (OR REPLACE keeps the grants of 005 and 008).
CREATE OR REPLACE VIEW settled_decisions AS
    SELECT id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
           target_repository, target_ref, expected_old, review_digest, action, reason, account_id, decided_at,
           via, token_kind, role
    FROM owner_decisions;
CREATE OR REPLACE VIEW settled_landings AS
    SELECT decision_id, final_commit, expected_old, outcome, already_there, observed, reason, settled_at, requested_by
    FROM landing_results;

-- +goose Down
-- The release way back restores the backup. This Down restores 005 and 008; the recorded authority and requesters
-- are dropped.
DROP VIEW settled_landings;
CREATE VIEW settled_landings AS
    SELECT decision_id, final_commit, expected_old, outcome, already_there, observed, reason, settled_at
    FROM landing_results;
DROP VIEW settled_decisions;
CREATE VIEW settled_decisions AS
    SELECT id, task_id, attempt_id, final_commit, verdict_revision, evidence_digest, snapshot_digest,
           target_repository, target_ref, expected_old, review_digest, action, reason, account_id, decided_at
    FROM owner_decisions;
REVOKE ALL ON settled_decisions, settled_landings FROM PUBLIC;
GRANT SELECT ON settled_decisions, settled_landings TO uw_reader;
DROP TRIGGER owner_decisions_role ON owner_decisions;
DROP FUNCTION owner_decisions_role();
ALTER TABLE landing_results DROP COLUMN requested_by;
ALTER TABLE owner_decisions DROP CONSTRAINT owner_decisions_route_whole,
    DROP COLUMN role, DROP COLUMN token_kind, DROP COLUMN via;
