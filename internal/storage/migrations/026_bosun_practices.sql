-- +goose Up
-- Bosun: the user's changes of practices. A row is one revision, the whole state of a practice. Rows are only added:
-- each replaces the latest one of its key in its registration, and the four fixed ones are never written.
CREATE TABLE bosun_practices (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
prev_id bigint REFERENCES bosun_practices (id),
project text NOT NULL CHECK (project <> ''),
volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
key text NOT NULL CHECK (key ~ '^[a-z0-9-]{1,32}$' AND key NOT IN ('secrets', 'loss', 'own', 'checked')),
state text NOT NULL CHECK (state IN ('on', 'off', 'paused')),
paused_until timestamptz,
value integer,
rule text CHECK (octet_length(rule) BETWEEN 1 AND 4096),
sentence text NOT NULL CHECK (octet_length(sentence) <= 1200),
held text NOT NULL CHECK (held IN ('', 'program', 'agent', 'not possible')),
grp text NOT NULL CHECK (octet_length(grp) <= 300),
words text NOT NULL CHECK (octet_length(words) BETWEEN 1 AND 8192),
request uuid NOT NULL,
account_id uuid NOT NULL REFERENCES accounts (id),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CHECK ((state = 'paused') = (paused_until IS NOT NULL)),
CONSTRAINT bosun_practices_one_successor UNIQUE (prev_id)
);
CREATE UNIQUE INDEX bosun_practices_one_first ON bosun_practices (project, volume, branch, key) WHERE prev_id IS NULL;
CREATE TRIGGER bosun_practices_immutable BEFORE UPDATE OR DELETE ON bosun_practices
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER bosun_practices_no_truncate BEFORE TRUNCATE ON bosun_practices
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE VIEW settled_bosun_practices AS SELECT * FROM bosun_practices;
REVOKE ALL ON bosun_practices, settled_bosun_practices FROM PUBLIC;
GRANT SELECT, INSERT (prev_id, project, volume, branch, key, state, paused_until, value, rule, sentence, held, grp,
words, request, account_id) ON bosun_practices TO uw_ledger;
GRANT SELECT ON settled_bosun_practices TO uw_reader;

-- +goose StatementBegin
CREATE FUNCTION bosun_practices_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW012';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM bosun_practices WHERE project = NEW.project
AND volume = NEW.volume AND branch = NEW.branch AND key = NEW.key) THEN
RAISE EXCEPTION 'the revision does not replace the latest one' USING ERRCODE = 'UW012';
END IF;
NEW.made_at := clock_timestamp();
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_practices_bind BEFORE INSERT ON bosun_practices
FOR EACH ROW EXECUTE FUNCTION bosun_practices_bind();
REVOKE ALL ON FUNCTION bosun_practices_bind() FROM PUBLIC;

-- +goose Down
SELECT 1;
