-- +goose Up
-- Project exclusions: the packages the owner account leaves out of a project's dependency preparation. Append-only
-- revisions per project; only uw_ledger inserts.
CREATE TABLE project_exclusions (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
prev_id bigint REFERENCES project_exclusions (id) UNIQUE,
packages text[] NOT NULL CHECK (cardinality(packages) <= 64),
account_id uuid NOT NULL REFERENCES accounts (id),
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
stored_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX project_exclusions_first ON project_exclusions (project) WHERE prev_id IS NULL;
CREATE TRIGGER project_exclusions_immutable BEFORE UPDATE OR DELETE ON project_exclusions
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER project_exclusions_no_truncate BEFORE TRUNCATE ON project_exclusions
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
-- +goose StatementBegin
CREATE FUNCTION project_exclusions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW011';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM project_exclusions WHERE project = NEW.project) THEN
RAISE EXCEPTION 'the revision does not replace the latest revision' USING ERRCODE = 'UW011';
END IF;
IF EXISTS (SELECT 1 FROM unnest(NEW.packages) p WHERE p !~ '^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$')
OR NEW.packages IS DISTINCT FROM (SELECT coalesce(array_agg(DISTINCT p COLLATE "C" ORDER BY p COLLATE "C"), '{}') FROM unnest(NEW.packages) p) THEN
RAISE EXCEPTION 'the packages are not sorted names without a repeat' USING ERRCODE = 'UW011';
END IF;
NEW.stored_at := clock_timestamp();
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER project_exclusions_bind BEFORE INSERT ON project_exclusions
FOR EACH ROW EXECUTE FUNCTION project_exclusions_bind();
REVOKE ALL ON FUNCTION project_exclusions_bind() FROM PUBLIC;
CREATE VIEW project_exclusions_current AS
SELECT DISTINCT ON (project) id, project, packages, reason, stored_at FROM project_exclusions ORDER BY project, id DESC;
REVOKE ALL ON project_exclusions, project_exclusions_current FROM PUBLIC;
GRANT INSERT ON project_exclusions TO uw_ledger;
GRANT SELECT ON project_exclusions_current TO uw_reader, uw_engine;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP VIEW project_exclusions_current;
DROP TABLE project_exclusions;
DROP FUNCTION project_exclusions_bind();
