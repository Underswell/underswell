-- +goose Up
-- Bosun: the end of a conversation, written with the message that asks for it. Rows are only added. A conversation is
-- the messages (and reports) above the earlier end and up to its own; none of them is written again.
CREATE TABLE bosun_chat_ends (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
request uuid NOT NULL UNIQUE,
account_id uuid NOT NULL REFERENCES accounts (id),
upto bigint NOT NULL,
report bigint NOT NULL,
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
UNIQUE (project, volume, branch, upto),
CONSTRAINT bosun_chat_ends_message FOREIGN KEY (request, project, volume, branch, account_id)
REFERENCES bosun_messages (request, project, volume, branch, account_id));
-- Under the registration's lock: the end closes up to its own message, which is the newest, and the newest report;
-- only a conversation that holds an earlier message has an end.
-- +goose StatementBegin
CREATE FUNCTION bosun_chat_end() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
SELECT id INTO NEW.upto FROM bosun_messages
WHERE request = NEW.request AND project = NEW.project AND volume = NEW.volume AND branch = NEW.branch;
IF EXISTS (SELECT 1 FROM bosun_messages WHERE project = NEW.project AND volume = NEW.volume
AND branch = NEW.branch AND id > NEW.upto) THEN
RAISE EXCEPTION 'the message is no longer the newest' USING ERRCODE = 'UW012';
END IF;
IF NOT EXISTS (SELECT 1 FROM bosun_messages WHERE project = NEW.project AND volume = NEW.volume
AND branch = NEW.branch AND id < NEW.upto AND id > coalesce((SELECT max(upto) FROM bosun_chat_ends
WHERE project = NEW.project AND volume = NEW.volume AND branch = NEW.branch), 0)) THEN
RAISE EXCEPTION 'there is no conversation to archive' USING ERRCODE = 'UW012';
END IF;
NEW.report := coalesce((SELECT max(id) FROM bosun_reports
WHERE project = NEW.project AND volume = NEW.volume AND branch = NEW.branch), 0);
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_chat_ends_made BEFORE INSERT ON bosun_chat_ends FOR EACH ROW EXECUTE FUNCTION bosun_chat_end();
CREATE TRIGGER bosun_chat_ends_immutable BEFORE UPDATE OR DELETE ON bosun_chat_ends
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER bosun_chat_ends_no_truncate BEFORE TRUNCATE ON bosun_chat_ends
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
-- The archived conversations: where each begins and ends, its first words and its two times.
CREATE VIEW settled_bosun_chats AS
SELECT e.project, e.volume, e.branch, e.id, e.after_upto, e.upto, e.after_report, e.report,
f.words, f.received_at AS first_at, l.received_at AS last_at
FROM (SELECT *, coalesce(lag(upto) OVER w, 0) AS after_upto, coalesce(lag(report) OVER w, 0) AS after_report
FROM bosun_chat_ends WINDOW w AS (PARTITION BY project, volume, branch ORDER BY upto)) e
JOIN LATERAL (SELECT words, received_at FROM bosun_messages m WHERE m.project = e.project AND m.volume = e.volume
AND m.branch = e.branch AND m.id > e.after_upto AND m.id <= e.upto ORDER BY m.id LIMIT 1) f ON true
JOIN bosun_messages l ON l.id = e.upto;
REVOKE ALL ON bosun_chat_ends, settled_bosun_chats FROM PUBLIC;
REVOKE ALL ON FUNCTION bosun_chat_end() FROM PUBLIC;
GRANT SELECT (project, volume, branch, upto) ON bosun_chat_ends TO uw_ledger;
GRANT INSERT (project, volume, branch, request, account_id) ON bosun_chat_ends TO uw_ledger;
GRANT SELECT ON settled_bosun_chats TO uw_reader;

-- +goose Down
-- The release way back restores the backup.
SELECT 1;
