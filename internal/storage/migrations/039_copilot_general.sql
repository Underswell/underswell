-- +goose Up
-- Once for the release. Runs as uw_owner with search_path = uw. Copilot: its value and
-- its ready row. uw:adds-rows model_rows
ALTER TABLE model_rows DROP CONSTRAINT model_rows_runtime_check,
    ADD CONSTRAINT model_rows_runtime_check CHECK (runtime IN ('claude', 'codex', 'opencode', 'copilot'));
ALTER TABLE model_proofs DROP CONSTRAINT model_proofs_runtime_check,
    ADD CONSTRAINT model_proofs_runtime_check CHECK (runtime IN ('claude', 'codex', 'opencode', 'copilot'));
INSERT INTO model_rows (runtime, name, nickname, origin, place, trains, added_schema)
VALUES ('copilot', 'copilot/auto', 'Automatic (Copilot chooses)', 'ready', 1, 'yes', 39);

-- A10: the windows of refused sign-ins that are past are deleted.
GRANT DELETE ON sign_in_limits TO uw_auth;

-- A11: which model the person chose for everything, when they chose one; NULL: none, or not said.
ALTER TABLE model_assignment_revisions
    ADD COLUMN general text CHECK (general ~ '^[a-z0-9][a-z0-9./-]{0,63}$');
CREATE OR REPLACE VIEW model_assignment_current AS
SELECT id, entries, digest, reason, stored_at, general FROM model_assignment_revisions ORDER BY id DESC LIMIT 1;

-- +goose Down
DROP VIEW model_assignment_current;
CREATE VIEW model_assignment_current AS
SELECT id, entries, digest, reason, stored_at FROM model_assignment_revisions ORDER BY id DESC LIMIT 1;
REVOKE ALL ON model_assignment_current FROM PUBLIC;
GRANT SELECT ON model_assignment_current TO uw_reader, uw_engine;
ALTER TABLE model_assignment_revisions DROP COLUMN general;
REVOKE DELETE ON sign_in_limits FROM uw_auth;
DELETE FROM model_proofs WHERE runtime = 'copilot';
DELETE FROM model_rows WHERE runtime = 'copilot';
ALTER TABLE model_proofs DROP CONSTRAINT model_proofs_runtime_check,
    ADD CONSTRAINT model_proofs_runtime_check CHECK (runtime IN ('claude', 'codex', 'opencode'));
ALTER TABLE model_rows DROP CONSTRAINT model_rows_runtime_check,
    ADD CONSTRAINT model_rows_runtime_check CHECK (runtime IN ('claude', 'codex', 'opencode'));
