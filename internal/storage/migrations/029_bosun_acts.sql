-- +goose Up
-- Bosun: the acts (opened before they are done), the mark "the write begins", each act's one result, and the
-- questions. Rows are only added.
CREATE TABLE bosun_acts (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
prev_id bigint UNIQUE REFERENCES bosun_acts (id),
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
item_id bigint NOT NULL,
kind text NOT NULL CHECK (kind IN ('start', 'retry', 'continue', 'land')),
task_id uuid REFERENCES tasks (id),
attempt_id uuid REFERENCES attempts (id),
step smallint NOT NULL CHECK (step BETWEEN 0 AND 1000),
final_commit text NOT NULL CHECK (final_commit ~ '^([0-9a-f]{40})?$'),
evidence_digest text NOT NULL CHECK (octet_length(evidence_digest) <= 200),
snapshot_digest text NOT NULL CHECK (octet_length(snapshot_digest) <= 200),
review_digest text NOT NULL CHECK (octet_length(review_digest) <= 200),
expected_old text NOT NULL CHECK (expected_old ~ '^([0-9a-f]{40})?$'),
policy_digest text NOT NULL CHECK (octet_length(policy_digest) <= 200),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CHECK ((kind = 'start') = (task_id IS NULL)),
CHECK ((kind = 'continue') = (step > 0)),
CHECK (CASE WHEN kind = 'land' THEN attempt_id IS NOT NULL AND '' NOT IN
(final_commit, evidence_digest, snapshot_digest, review_digest, expected_old, policy_digest)
ELSE attempt_id IS NULL AND
final_commit || evidence_digest || snapshot_digest || review_digest || expected_old || policy_digest = '' END),
UNIQUE (id, project, volume, branch),
FOREIGN KEY (item_id, project, volume, branch) REFERENCES bosun_work (id, project, volume, branch));
CREATE UNIQUE INDEX bosun_acts_one_first ON bosun_acts (item_id) WHERE prev_id IS NULL;
CREATE TABLE bosun_act_marks (
act_id bigint PRIMARY KEY,
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
FOREIGN KEY (act_id, project, volume, branch) REFERENCES bosun_acts (id, project, volume, branch));
CREATE TABLE bosun_act_results (
act_id bigint PRIMARY KEY,
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
outcome text NOT NULL CHECK (outcome IN ('done', 'held', 'moved', 'refused', 'failed', 'unresolved')),
reason text NOT NULL CHECK (octet_length(reason) <= 512),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
FOREIGN KEY (act_id, project, volume, branch) REFERENCES bosun_acts (id, project, volume, branch));
CREATE TABLE bosun_questions (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
words text NOT NULL CHECK (octet_length(words) BETWEEN 1 AND 4096),
proposal bytea NOT NULL CHECK (octet_length(proposal) BETWEEN 1 AND 8192),
digest text NOT NULL GENERATED ALWAYS AS (encode(sha256(proposal), 'hex')) STORED,
asked_at timestamptz NOT NULL DEFAULT clock_timestamp(),
UNIQUE (id, digest, project, volume, branch));
-- The question that a message answers, as the screen showed it: stored when the message arrives, for a recovery.
CREATE TABLE bosun_message_questions (
message_id bigint PRIMARY KEY,
question_id bigint NOT NULL, digest text NOT NULL,
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
UNIQUE (message_id, question_id, digest, project, volume, branch),
FOREIGN KEY (message_id, project, volume, branch) REFERENCES bosun_messages (id, project, volume, branch),
FOREIGN KEY (question_id, digest, project, volume, branch)
REFERENCES bosun_questions (id, digest, project, volume, branch));
-- A question is used once, by a message that carries this question and digest.
CREATE TABLE bosun_question_uses (
question_id bigint PRIMARY KEY,
digest text NOT NULL, project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
message_id bigint NOT NULL,
used_at timestamptz NOT NULL DEFAULT clock_timestamp(),
FOREIGN KEY (message_id, question_id, digest, project, volume, branch)
REFERENCES bosun_message_questions (message_id, question_id, digest, project, volume, branch));
CREATE VIEW settled_bosun_acts AS
SELECT a.*, m.act_id IS NOT NULL AS marked, r.outcome, r.reason
FROM bosun_acts a
LEFT JOIN bosun_act_marks m ON m.act_id = a.id
LEFT JOIN bosun_act_results r ON r.act_id = a.id;
CREATE VIEW settled_bosun_message_questions AS SELECT * FROM bosun_message_questions;
CREATE VIEW bosun_question_open AS SELECT * FROM (
SELECT DISTINCT ON (project, volume, branch) * FROM bosun_questions ORDER BY project, volume, branch, id DESC) q
WHERE NOT EXISTS (SELECT 1 FROM bosun_question_uses u WHERE u.question_id = q.id);
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
FOREACH t IN ARRAY ARRAY['bosun_acts', 'bosun_act_marks', 'bosun_act_results', 'bosun_questions',
'bosun_message_questions', 'bosun_question_uses'] LOOP
EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION forbid_change()', t || '_immutable', t);
EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION forbid_change()', t || '_no_truncate', t);
EXECUTE format('REVOKE ALL ON %I FROM PUBLIC', t);
END LOOP;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON settled_bosun_acts, settled_bosun_message_questions, bosun_question_open FROM PUBLIC;
GRANT SELECT ON settled_bosun_acts TO uw_engine, uw_reader;
GRANT SELECT (project, volume, branch, id, final_commit, marked, outcome) ON settled_bosun_acts TO uw_ledger;
GRANT SELECT ON settled_bosun_message_questions, bosun_question_open TO uw_reader;
GRANT SELECT, INSERT (message_id, question_id, digest, project, volume, branch) ON bosun_message_questions TO uw_ledger;
-- IDs, the act before and times are the database's.
GRANT SELECT (id), INSERT (project, volume, branch, item_id, kind, task_id, attempt_id, step, final_commit,
evidence_digest, snapshot_digest, review_digest, expected_old, policy_digest) ON bosun_acts TO uw_engine;
GRANT INSERT (act_id, project, volume, branch, outcome, reason) ON bosun_act_results TO uw_engine;
GRANT SELECT (id), INSERT (project, volume, branch, words, proposal) ON bosun_questions TO uw_ledger;
GRANT INSERT (question_id, digest, project, volume, branch, message_id) ON bosun_question_uses TO uw_ledger;
-- An act takes the registration's lock first. Its task is the item's, its attempt the task's, and the item's act
-- before it has its result.
-- +goose StatementBegin
CREATE FUNCTION bosun_act_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
IF EXISTS (SELECT 1 FROM bosun_work_ends WHERE item_id = NEW.item_id) THEN
RAISE EXCEPTION 'the item has ended' USING ERRCODE = 'UW012';
END IF;
IF NEW.task_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM bosun_work_tasks WHERE item_id = NEW.item_id
AND task_id = NEW.task_id AND (NEW.kind <> 'retry' OR kind = 'first')) THEN
RAISE EXCEPTION 'the task is not the item''s' USING ERRCODE = 'UW012';
END IF;
IF NEW.attempt_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM attempts WHERE id = NEW.attempt_id
AND task_id = NEW.task_id AND status = 'succeeded' AND final_commit = NEW.final_commit) THEN
RAISE EXCEPTION 'the attempt is not the task''s with this commit' USING ERRCODE = 'UW012';
END IF;
NEW.id := nextval(pg_get_serial_sequence('uw.bosun_acts', 'id'));
NEW.prev_id := (SELECT max(id) FROM bosun_acts WHERE item_id = NEW.item_id);
IF NEW.prev_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM bosun_act_results WHERE act_id = NEW.prev_id) THEN
RAISE EXCEPTION 'the act before has no result' USING ERRCODE = 'UW012';
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_acts_bind BEFORE INSERT ON bosun_acts FOR EACH ROW EXECUTE FUNCTION bosun_act_bind();
REVOKE ALL ON FUNCTION bosun_act_bind() FROM PUBLIC;
-- The mark "the write begins", for the act that holds exactly this binding: '' or why not. It takes the lock that a
-- stop takes before it reads, so one of them is first. A held registration says 'held', also for an act
-- that is marked already; only one marked act of a registration is without a result.
-- +goose StatementBegin
CREATE FUNCTION bosun_mark_write(a bigint, p text, v text, b text, attempt uuid, commit_id text, evidence text,
snapshot text, review text, repository text, ref text, from_commit text) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE held boolean;
BEGIN
held := bosun_gate(p, v, b);
IF repository <> v OR ref <> b OR NOT EXISTS (SELECT 1 FROM bosun_acts WHERE id = a AND project = p AND volume = v
AND branch = b AND kind = 'land' AND attempt_id = attempt AND final_commit = commit_id AND evidence_digest = evidence
AND snapshot_digest = snapshot AND review_digest = review AND expected_old = from_commit) THEN
RETURN 'unknown';
END IF;
IF EXISTS (SELECT 1 FROM bosun_act_results WHERE act_id = a) THEN RETURN 'closed'; END IF;
IF held THEN RETURN 'held'; END IF;
IF EXISTS (SELECT 1 FROM bosun_act_marks WHERE act_id = a) THEN RETURN ''; END IF;
IF EXISTS (SELECT 1 FROM bosun_act_marks m WHERE m.project = p AND m.volume = v AND m.branch = b
AND NOT EXISTS (SELECT 1 FROM bosun_act_results r WHERE r.act_id = m.act_id)) THEN
RETURN 'unsettled';
END IF;
INSERT INTO bosun_act_marks (act_id, project, volume, branch) VALUES (a, p, v, b);
RETURN '';
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION bosun_mark_write(bigint, text, text, text, uuid, text, text, text, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_mark_write(bigint, text, text, text, uuid, text, text, text, text, text, text, text) TO uw_engine;
-- A result, a question and its use take the registration's lock. A question is numbered under it, so the latest is
-- the last; only that one can be used.
-- +goose StatementBegin
CREATE FUNCTION bosun_locked_row() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
IF TG_TABLE_NAME = 'bosun_questions' THEN
NEW.id := nextval(pg_get_serial_sequence('uw.bosun_questions', 'id'));
ELSIF TG_TABLE_NAME = 'bosun_question_uses' THEN
IF NEW.question_id IS DISTINCT FROM (SELECT max(id) FROM bosun_questions
WHERE project = NEW.project AND volume = NEW.volume AND branch = NEW.branch) THEN
RAISE EXCEPTION 'the question was replaced' USING ERRCODE = 'UW012';
END IF;
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_act_results_locked BEFORE INSERT ON bosun_act_results FOR EACH ROW EXECUTE FUNCTION bosun_locked_row();
CREATE TRIGGER bosun_questions_locked BEFORE INSERT ON bosun_questions FOR EACH ROW EXECUTE FUNCTION bosun_locked_row();
CREATE TRIGGER bosun_question_uses_locked BEFORE INSERT ON bosun_question_uses FOR EACH ROW EXECUTE FUNCTION bosun_locked_row();
REVOKE ALL ON FUNCTION bosun_locked_row() FROM PUBLIC;

-- +goose Down
SELECT 1;
