-- +goose Up
-- Bosun: each message once and its one answer, the turns, and the holds. Rows are only added.
CREATE TABLE bosun_messages (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
request uuid NOT NULL UNIQUE,
account_id uuid NOT NULL REFERENCES accounts (id),
words text NOT NULL CHECK (octet_length(words) BETWEEN 1 AND 8192),
received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
UNIQUE (id, project, volume, branch),
UNIQUE (request, project, volume, branch, account_id));
CREATE TABLE bosun_answers (
message_id bigint PRIMARY KEY REFERENCES bosun_messages (id),
words text NOT NULL CHECK (octet_length(words) BETWEEN 1 AND 16384),
answered_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE TABLE bosun_holds (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
source text NOT NULL CHECK (source IN ('user', 'bosun')),
held boolean NOT NULL,
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
request uuid,
account_id uuid NOT NULL REFERENCES accounts (id),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CHECK ((source = 'user') = (request IS NOT NULL)),
CONSTRAINT bosun_holds_message FOREIGN KEY (request, project, volume, branch, account_id)
REFERENCES bosun_messages (request, project, volume, branch, account_id));
-- A revision is a message's: of its registration and of its account.
ALTER TABLE bosun_practices ADD CONSTRAINT bosun_practices_message FOREIGN KEY (request, project, volume, branch, account_id)
REFERENCES bosun_messages (request, project, volume, branch, account_id);
-- A turn: its number before anything is made, then one row for each of its containers, then its usage.
CREATE TABLE bosun_turns (
number bigint NOT NULL,
stage text NOT NULL CHECK (stage IN ('made', 'container', 'ended')),
role text NOT NULL CHECK (role IN ('', 'model', 'proxy', 'identity')),
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
kind text NOT NULL CHECK (kind IN ('command', 'judge', 'name')),
message_id bigint,
container_id text NOT NULL CHECK (container_id ~ '^([0-9a-f]{64})?$'),
usage jsonb,
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
PRIMARY KEY (number, stage, role),
CHECK ((stage = 'container') = (role <> '')),
CHECK ((stage = 'container') = (container_id <> '')),
FOREIGN KEY (message_id, project, volume, branch) REFERENCES bosun_messages (id, project, volume, branch));
CREATE VIEW settled_bosun_messages AS
SELECT m.id, m.project, m.volume, m.branch, m.request, m.words, m.received_at, a.words AS answer, a.answered_at
FROM bosun_messages m LEFT JOIN bosun_answers a ON a.message_id = m.id;
CREATE VIEW bosun_holds_current AS
SELECT DISTINCT ON (project, volume, branch, source) * FROM bosun_holds
ORDER BY project, volume, branch, source, id DESC;
CREATE VIEW settled_bosun_turns AS SELECT * FROM bosun_turns;
CREATE VIEW bosun_turns_open AS SELECT * FROM bosun_turns t
WHERE NOT EXISTS (SELECT 1 FROM bosun_turns e WHERE e.number = t.number AND e.stage = 'ended');
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
FOREACH t IN ARRAY ARRAY['bosun_messages', 'bosun_answers', 'bosun_holds', 'bosun_turns'] LOOP
EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION forbid_change()', t || '_immutable', t);
EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION forbid_change()', t || '_no_truncate', t);
EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
EXECUTE format('GRANT SELECT ON %I TO uw_ledger', t);
END LOOP;
END
$$;
-- +goose StatementEnd
-- IDs and times are the database's: the writer gives only these.
GRANT INSERT (project, volume, branch, request, account_id, words) ON bosun_messages TO uw_ledger;
GRANT INSERT (message_id, words) ON bosun_answers TO uw_ledger;
GRANT INSERT (project, volume, branch, source, held, reason, request, account_id) ON bosun_holds TO uw_ledger;
GRANT INSERT (number, stage, role, project, volume, branch, kind, message_id, container_id, usage)
ON bosun_turns TO uw_ledger;
-- A message and the mark of a landing take this one lock until they commit, so one of them is first. It says whether
-- a hold is there; a mark is written only in the transaction that got "false".
-- +goose StatementBegin
CREATE FUNCTION bosun_gate(p text, v text, b text) RETURNS boolean LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM pg_advisory_xact_lock(1651471214, hashtext(jsonb_build_array(p, v, b)::text));
RETURN EXISTS (SELECT 1 FROM bosun_holds_current WHERE project = p AND volume = v AND branch = b AND held);
END
$$;
CREATE FUNCTION bosun_owner_row() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF TG_TABLE_NAME = 'bosun_turns' THEN -- a later stage is of the place, kind and message of its "made" row
IF NEW.stage <> 'made' THEN
SELECT project, volume, branch, kind, message_id INTO NEW.project, NEW.volume, NEW.branch, NEW.kind, NEW.message_id
FROM bosun_turns WHERE number = NEW.number AND stage = 'made';
IF NOT FOUND THEN
RAISE EXCEPTION 'the turn has no made row' USING ERRCODE = 'UW012';
END IF;
END IF;
RETURN NEW;
END IF;
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW012';
END IF;
IF TG_TABLE_NAME = 'bosun_holds' THEN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
NEW.id := nextval(pg_get_serial_sequence('uw.bosun_holds', 'id')); -- numbered under the lock: the latest is last
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_messages_owner BEFORE INSERT ON bosun_messages FOR EACH ROW EXECUTE FUNCTION bosun_owner_row();
CREATE TRIGGER bosun_holds_owner BEFORE INSERT ON bosun_holds FOR EACH ROW EXECUTE FUNCTION bosun_owner_row();
CREATE TRIGGER bosun_turns_made BEFORE INSERT ON bosun_turns FOR EACH ROW EXECUTE FUNCTION bosun_owner_row();
REVOKE ALL ON settled_bosun_messages, bosun_holds_current, settled_bosun_turns, bosun_turns_open FROM PUBLIC;
REVOKE ALL ON FUNCTION bosun_gate(text, text, text), bosun_owner_row() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_gate(text, text, text) TO uw_engine, uw_ledger;
GRANT SELECT ON bosun_holds_current TO uw_engine;
GRANT SELECT ON settled_bosun_messages, bosun_holds_current, settled_bosun_turns, bosun_turns_open TO uw_reader;

-- +goose Down
SELECT 1;
