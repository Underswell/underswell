-- +goose Up
-- The model assignment's append-only revisions. Only uw_ledger inserts (trigger UW011); two that replace
-- one get 23505, no lock.
CREATE TABLE model_assignment_revisions (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
prev_id bigint REFERENCES model_assignment_revisions (id),
entries jsonb NOT NULL,
digest text NOT NULL CHECK (digest ~ '^sha256:[0-9a-f]{64}$'),
account_id uuid NOT NULL REFERENCES accounts (id),
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
stored_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT model_assignment_revisions_one_successor UNIQUE (prev_id),
CONSTRAINT model_assignment_revisions_id_digest UNIQUE (id, digest)
);
CREATE UNIQUE INDEX model_assignment_revisions_one_first ON model_assignment_revisions ((true)) WHERE prev_id IS NULL;
CREATE TRIGGER model_assignment_revisions_immutable BEFORE UPDATE OR DELETE ON model_assignment_revisions
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER model_assignment_revisions_no_truncate BEFORE TRUNCATE ON model_assignment_revisions
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- The current assignment is the latest revision; no row means that none is stored yet.
CREATE VIEW model_assignment_current AS
SELECT id, entries, digest, reason, stored_at FROM model_assignment_revisions ORDER BY id DESC LIMIT 1;
REVOKE ALL ON model_assignment_revisions, model_assignment_current FROM PUBLIC;
GRANT INSERT ON model_assignment_revisions TO uw_ledger;
GRANT SELECT ON model_assignment_current TO uw_reader, uw_engine;

-- The canonical text of the entries: one object per (product, role), in byte order of product then
-- role, with exactly the five string keys; NULL when the entries are not in that form.
-- +goose StatementBegin
CREATE FUNCTION model_assignment_canonical(doc jsonb) RETURNS text LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
n bigint;
keys bigint;
ok boolean;
canonical text;
BEGIN
IF jsonb_typeof(doc) IS DISTINCT FROM 'array' THEN
RETURN NULL;
END IF;
IF jsonb_array_length(doc) = 0 OR EXISTS (SELECT 1 FROM jsonb_array_elements(doc) e WHERE jsonb_typeof(e) <> 'object') THEN
RETURN NULL;
END IF;
SELECT count(*), count(DISTINCT (product, role)),
coalesce(bool_and(coalesce(runtime ~ '^[a-z0-9][a-z0-9.-]{0,63}$' AND product ~ '^[a-z0-9][a-z0-9.-]{0,63}$'
AND role ~ '^[a-z0-9][a-z0-9.-]{0,63}$' AND model ~ '^[a-z0-9][a-z0-9.-]{0,63}$' AND effort ~ '^[a-z]{0,16}$', false)), false),
'[' || string_agg(format('{"effort":"%s","model":"%s","product":"%s","role":"%s","runtime":"%s"}', effort, model, product, role, runtime),
',' ORDER BY product COLLATE "C", role COLLATE "C") || ']'
INTO n, keys, ok, canonical
FROM jsonb_to_recordset(doc) AS x (runtime text, product text, role text, model text, effort text);
IF NOT ok OR n <> keys THEN
RETURN NULL;
END IF;
IF doc <> canonical::jsonb THEN
RETURN NULL;
END IF;
RETURN canonical;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION model_assignment_canonical(jsonb) FROM PUBLIC;

-- The bind: the owner account only, the latest revision replaced, canonical entries and their digest.
-- +goose StatementBegin
CREATE FUNCTION model_assignment_revisions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
canonical text := model_assignment_canonical(NEW.entries);
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW011';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM model_assignment_revisions) THEN
RAISE EXCEPTION 'the revision does not replace the latest revision' USING ERRCODE = 'UW011';
END IF;
IF canonical IS NULL THEN
RAISE EXCEPTION 'the entries are not one canonical entry per product and role' USING ERRCODE = 'UW011';
END IF;
IF NEW.digest <> 'sha256:' || encode(sha256(convert_to(canonical, 'UTF8')), 'hex') THEN
RAISE EXCEPTION 'the digest is not the digest of the entries' USING ERRCODE = 'UW011';
END IF;
NEW.stored_at := clock_timestamp(); -- the writer cannot date its own revision
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER model_assignment_revisions_bind BEFORE INSERT ON model_assignment_revisions
FOR EACH ROW EXECUTE FUNCTION model_assignment_revisions_bind();
REVOKE ALL ON FUNCTION model_assignment_revisions_bind() FROM PUBLIC;

-- D2 (a1): a task binds one stored revision at create, in its insert, or none (a task created before
-- this migration). tasks_immutable keeps the binding as written.
ALTER TABLE tasks ADD COLUMN model_assignment_id bigint, ADD COLUMN model_assignment_digest text,
ADD CONSTRAINT tasks_model_assignment_pair CHECK ((model_assignment_id IS NULL) = (model_assignment_digest IS NULL)),
ADD CONSTRAINT tasks_model_assignment_revision FOREIGN KEY (model_assignment_id, model_assignment_digest)
REFERENCES model_assignment_revisions (id, digest);

-- The selection an attempt runs with, written in the insert that opens it, or none (an attempt opened
-- before the engine writes it). uw_engine has no UPDATE on these columns.
ALTER TABLE attempt_runs ADD COLUMN model text, ADD COLUMN runtime text, ADD COLUMN effort text,
ADD CONSTRAINT attempt_runs_selection CHECK ((model IS NULL AND runtime IS NULL AND effort IS NULL)
OR (model IS NOT NULL AND runtime IS NOT NULL AND effort IS NOT NULL AND model <> '' AND runtime <> ''));

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
ALTER TABLE attempt_runs DROP CONSTRAINT attempt_runs_selection, DROP COLUMN effort, DROP COLUMN runtime, DROP COLUMN model;
ALTER TABLE tasks DROP CONSTRAINT tasks_model_assignment_revision, DROP CONSTRAINT tasks_model_assignment_pair,
DROP COLUMN model_assignment_digest, DROP COLUMN model_assignment_id;
DROP VIEW model_assignment_current;
DROP TABLE model_assignment_revisions;
DROP FUNCTION model_assignment_revisions_bind();
DROP FUNCTION model_assignment_canonical(jsonb);
