-- +goose Up
-- Bosun: the work list, the tasks of each item and how an item ended. Rows are only added.
CREATE TABLE bosun_work (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
message_id bigint NOT NULL,
ord smallint NOT NULL CHECK (ord BETWEEN 0 AND 63),
words text NOT NULL CHECK (octet_length(words) BETWEEN 1 AND 8192),
instruction text NOT NULL CHECK (octet_length(instruction) BETWEEN 1 AND 4096),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
UNIQUE (message_id, ord),
UNIQUE (id, project, volume, branch),
FOREIGN KEY (message_id, project, volume, branch) REFERENCES bosun_messages (id, project, volume, branch));
-- One task for each try: the first, and at most one more.
CREATE TABLE bosun_work_tasks (
item_id bigint NOT NULL,
kind text NOT NULL CHECK (kind IN ('first', 'retry')),
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
task_id uuid NOT NULL UNIQUE REFERENCES tasks (id),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
PRIMARY KEY (item_id, kind),
FOREIGN KEY (item_id, project, volume, branch) REFERENCES bosun_work (id, project, volume, branch));
-- An item ends once, and then nothing of it starts.
CREATE TABLE bosun_work_ends (
item_id bigint PRIMARY KEY,
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
how text NOT NULL CHECK (how IN ('done', 'aside', 'withdrawn')),
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
FOREIGN KEY (item_id, project, volume, branch) REFERENCES bosun_work (id, project, volume, branch));
CREATE VIEW settled_bosun_work AS
SELECT w.id, w.project, w.volume, w.branch, w.message_id, w.ord, w.words, w.instruction,
f.task_id AS first_task, r.task_id AS retry_task, e.how, e.reason
FROM bosun_work w
LEFT JOIN bosun_work_tasks f ON f.item_id = w.id AND f.kind = 'first'
LEFT JOIN bosun_work_tasks r ON r.item_id = w.id AND r.kind = 'retry'
LEFT JOIN bosun_work_ends e ON e.item_id = w.id;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
FOREACH t IN ARRAY ARRAY['bosun_work', 'bosun_work_tasks', 'bosun_work_ends'] LOOP
EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION forbid_change()', t || '_immutable', t);
EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION forbid_change()', t || '_no_truncate', t);
EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
END LOOP;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON settled_bosun_work FROM PUBLIC;
GRANT SELECT ON settled_bosun_work TO uw_reader;
GRANT INSERT (project, volume, branch, message_id, ord, words, instruction) ON bosun_work TO uw_ledger;
GRANT INSERT (item_id, project, volume, branch, how, reason) ON bosun_work_ends TO uw_ledger;
GRANT INSERT (item_id, kind, project, volume, branch, task_id) ON bosun_work_tasks TO uw_engine;
-- Whether an item's try may start: '' or why not. It takes the registration's lock before it reads, and holds it until
-- the transaction that creates the task ends, so a stop or an end is before the task or after it.
-- +goose StatementBegin
CREATE FUNCTION bosun_work_may_start(i bigint, p text, v text, b text, k text, failed uuid, ins text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE held boolean;
BEGIN
held := bosun_gate(p, v, b);
IF NOT EXISTS (SELECT 1 FROM bosun_work WHERE id = i AND project = p AND volume = v AND branch = b AND instruction = ins) THEN
RETURN 'unknown';
END IF;
IF k = 'retry' AND NOT EXISTS (SELECT 1 FROM bosun_work_tasks WHERE item_id = i AND kind = 'first' AND task_id = failed) THEN
RETURN 'unknown';
END IF;
IF EXISTS (SELECT 1 FROM bosun_work_ends WHERE item_id = i) THEN RETURN 'ended'; END IF;
IF EXISTS (SELECT 1 FROM bosun_work_tasks WHERE item_id = i AND kind = k) THEN RETURN 'tried'; END IF;
IF held THEN RETURN 'held'; END IF;
RETURN '';
END
$$;
-- An end waits for a task that is being created; an item with a task is not withdrawn.
CREATE FUNCTION bosun_work_end_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
IF NEW.how = 'withdrawn' AND EXISTS (SELECT 1 FROM bosun_work_tasks WHERE item_id = NEW.item_id) THEN
RAISE EXCEPTION 'the item has a task already' USING ERRCODE = 'UW012';
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_work_ends_bind BEFORE INSERT ON bosun_work_ends FOR EACH ROW EXECUTE FUNCTION bosun_work_end_bind();
REVOKE ALL ON FUNCTION bosun_work_may_start(bigint, text, text, text, text, uuid, text), bosun_work_end_bind() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_work_may_start(bigint, text, text, text, text, uuid, text) TO uw_engine;

-- +goose Down
SELECT 1;
