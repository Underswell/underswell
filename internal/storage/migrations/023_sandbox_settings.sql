-- +goose Up
-- The sandbox settings' append-only revisions, in the form of 012's model assignment revisions. Only uw_ledger inserts;
-- two that replace one get 23505, no lock.
CREATE TABLE sandbox_settings_revisions (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
prev_id bigint REFERENCES sandbox_settings_revisions (id),
scratch_bytes bigint NOT NULL CHECK (scratch_bytes BETWEEN 1073741824 AND 1099511627776 AND scratch_bytes % 1048576 = 0),
source text NOT NULL CHECK (source IN ('flag', 'console')),
flag_raw text CHECK (flag_raw ~ '^[0-9a-z.]{0,16}$'),
account_id uuid REFERENCES accounts (id),
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT sandbox_settings_revisions_one_successor UNIQUE (prev_id),
CONSTRAINT sandbox_settings_revisions_flag_form CHECK ((source = 'flag') = (flag_raw IS NOT NULL)),
CONSTRAINT sandbox_settings_revisions_console_form CHECK ((source = 'console') = (account_id IS NOT NULL))
);
CREATE UNIQUE INDEX sandbox_settings_revisions_one_first ON sandbox_settings_revisions ((true)) WHERE prev_id IS NULL;

-- The bind: a console revision is the owner account's, and every revision replaces the latest one.
-- +goose StatementBegin
CREATE FUNCTION sandbox_settings_revisions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NEW.source = 'console' AND NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW011';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM sandbox_settings_revisions) THEN
RAISE EXCEPTION 'the revision does not replace the latest revision' USING ERRCODE = 'UW011';
END IF;
NEW.created_at := clock_timestamp(); -- the writer cannot date its own revision
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER sandbox_settings_revisions_bind BEFORE INSERT ON sandbox_settings_revisions
FOR EACH ROW EXECUTE FUNCTION sandbox_settings_revisions_bind();
REVOKE ALL ON FUNCTION sandbox_settings_revisions_bind() FROM PUBLIC;

CREATE TRIGGER sandbox_settings_revisions_immutable BEFORE UPDATE OR DELETE ON sandbox_settings_revisions
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER sandbox_settings_revisions_no_truncate BEFORE TRUNCATE ON sandbox_settings_revisions
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- The current settings are the latest revision; no row means that none is stored yet. latest_flag_raw is the raw start flag of the
-- latest revision with source 'flag' (null when there is none), which the server's start rule compares with its own flag.
CREATE VIEW sandbox_settings_current AS
SELECT id, scratch_bytes, source, flag_raw, account_id, reason, created_at,
(SELECT f.flag_raw FROM sandbox_settings_revisions f WHERE f.source = 'flag' ORDER BY f.id DESC LIMIT 1) AS latest_flag_raw
FROM sandbox_settings_revisions ORDER BY id DESC LIMIT 1;
REVOKE ALL ON sandbox_settings_revisions, sandbox_settings_current FROM PUBLIC;
GRANT INSERT ON sandbox_settings_revisions TO uw_ledger;
GRANT SELECT ON sandbox_settings_current TO uw_reader, uw_engine;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP VIEW sandbox_settings_current;
DROP TABLE sandbox_settings_revisions;
DROP FUNCTION sandbox_settings_revisions_bind();
