-- +goose Up
-- Every stored model assignment revision, read-only, so that the engine and the readers read the revision a
-- task binds after a later one is stored. The pattern of 011's settled_planner_switch_flips; nothing else
-- is granted.
CREATE VIEW settled_model_assignment_revisions AS
SELECT id, prev_id, entries, digest, account_id, reason, stored_at FROM model_assignment_revisions;
REVOKE ALL ON settled_model_assignment_revisions FROM PUBLIC;
GRANT SELECT ON settled_model_assignment_revisions TO uw_reader, uw_engine;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP VIEW settled_model_assignment_revisions;
