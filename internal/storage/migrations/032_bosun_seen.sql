-- +goose Up
-- Bosun: what a reader saw is looked at again under the registration's lock before anything is written. A
-- practice's revision takes the lock that a hold takes, and is numbered under it: the latest is the last.
-- +goose StatementBegin
CREATE FUNCTION bosun_practices_gated() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
NEW.id := nextval(pg_get_serial_sequence('uw.bosun_practices', 'id'));
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_practices_gated BEFORE INSERT ON bosun_practices FOR EACH ROW EXECUTE FUNCTION bosun_practices_gated();
-- "Seen": the newest hold and the newest practice revision of the registration.
-- +goose StatementBegin
CREATE FUNCTION bosun_seen(p text, v text, b text, OUT hold bigint, OUT practice bigint) LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(p, v, b);
hold := coalesce((SELECT max(id) FROM bosun_holds WHERE project = p AND volume = v AND branch = b), 0);
practice := coalesce((SELECT max(id) FROM bosun_practices WHERE project = p AND volume = v AND branch = b), 0);
END
$$;
-- The same for a decision: the registration is its task's project and its target.
CREATE FUNCTION bosun_seen_of_task(t uuid, v text, b text, OUT hold bigint, OUT practice bigint) LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
SELECT s.hold, s.practice INTO hold, practice
FROM bosun_seen(coalesce((SELECT project FROM tasks WHERE id = t), ''), v, b) s;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION bosun_practices_gated(), bosun_seen(text, text, text), bosun_seen_of_task(uuid, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_seen(text, text, text) TO uw_reader, uw_engine, uw_ledger;
GRANT EXECUTE ON FUNCTION bosun_seen_of_task(uuid, text, text) TO uw_ledger;
-- A question may be an item's, of a kind: the writer's columns, never read from the proposal. It ends with the item.
-- A "land-again" question is about one marked landing, which the database chooses.
ALTER TABLE bosun_questions ADD COLUMN item_id bigint, ADD COLUMN kind text NOT NULL DEFAULT ''
CHECK (octet_length(kind) <= 32),
ADD COLUMN act_id bigint REFERENCES bosun_acts (id),
ADD CONSTRAINT bosun_questions_item FOREIGN KEY (item_id, project, volume, branch)
REFERENCES bosun_work (id, project, volume, branch),
ADD CONSTRAINT bosun_questions_land_again CHECK (kind <> 'land-again' OR item_id IS NOT NULL);
-- Under the lock: a digest that was answered is not asked again (UW013), and a "land-again" question is about the
-- item's newest marked landing, or is not asked.
-- +goose StatementBegin
CREATE FUNCTION bosun_question_of() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
IF EXISTS (SELECT 1 FROM bosun_questions q JOIN bosun_question_uses u ON u.question_id = q.id
WHERE q.project = NEW.project AND q.volume = NEW.volume AND q.branch = NEW.branch
AND q.digest = encode(sha256(NEW.proposal), 'hex')) THEN
RAISE EXCEPTION 'this question was answered before' USING ERRCODE = 'UW013';
END IF;
NEW.act_id := NULL;
IF NEW.kind = 'land-again' THEN
SELECT max(a.id) INTO NEW.act_id FROM bosun_acts a JOIN bosun_act_marks m ON m.act_id = a.id
WHERE a.project = NEW.project AND a.volume = NEW.volume AND a.branch = NEW.branch
AND a.item_id = NEW.item_id AND a.kind = 'land';
IF NEW.act_id IS NULL THEN
RAISE EXCEPTION 'no landing of the item was marked' USING ERRCODE = 'UW012';
END IF;
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_questions_of BEFORE INSERT ON bosun_questions FOR EACH ROW EXECUTE FUNCTION bosun_question_of();
REVOKE ALL ON FUNCTION bosun_question_of() FROM PUBLIC;
ALTER TABLE bosun_question_uses ADD COLUMN yes boolean NOT NULL DEFAULT false;
CREATE OR REPLACE VIEW bosun_question_open AS SELECT * FROM (
SELECT DISTINCT ON (project, volume, branch) * FROM bosun_questions ORDER BY project, volume, branch, id DESC) q
WHERE NOT EXISTS (SELECT 1 FROM bosun_question_uses u WHERE u.question_id = q.id)
AND NOT EXISTS (SELECT 1 FROM bosun_work_ends e WHERE e.item_id = q.item_id);
CREATE VIEW settled_bosun_questions AS
SELECT q.project, q.volume, q.branch, q.id, q.digest, u.question_id IS NOT NULL AS used
FROM bosun_questions q LEFT JOIN bosun_question_uses u ON u.question_id = q.id;
-- +goose StatementBegin
CREATE FUNCTION bosun_use_open() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(NEW.project, NEW.volume, NEW.branch);
IF EXISTS (SELECT 1 FROM bosun_questions q JOIN bosun_work_ends e ON e.item_id = q.item_id
WHERE q.id = NEW.question_id) THEN
RAISE EXCEPTION 'the item of the question has ended' USING ERRCODE = 'UW012';
END IF;
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bosun_question_uses_open BEFORE INSERT ON bosun_question_uses
FOR EACH ROW EXECUTE FUNCTION bosun_use_open();
REVOKE ALL ON FUNCTION bosun_use_open() FROM PUBLIC;
REVOKE ALL ON settled_bosun_questions FROM PUBLIC;
GRANT SELECT ON settled_bosun_questions TO uw_reader;
GRANT INSERT (item_id, kind) ON bosun_questions TO uw_ledger;
GRANT INSERT (yes) ON bosun_question_uses TO uw_ledger;
GRANT SELECT (project, volume, branch, id, digest) ON bosun_question_open TO uw_ledger;
GRANT SELECT (project, volume, branch) ON bosun_reports TO uw_ledger;
-- One mark for one binding: the marks of this binding in the item's acts, and the person's yeses to the "land-again"
-- questions about one of those acts. STABLE: it reads with its caller's snapshot.
-- +goose StatementBegin
CREATE FUNCTION bosun_land_counts(p text, v text, b text, i bigint, attempt uuid, commit_id text, evidence text,
snapshot text, review text, from_commit text, OUT marks int, OUT yes int) LANGUAGE plpgsql STABLE
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
WITH marked AS (SELECT a.id FROM bosun_acts a JOIN bosun_act_marks m ON m.act_id = a.id
WHERE a.project = p AND a.volume = v AND a.branch = b AND a.item_id = i AND a.kind = 'land'
AND a.attempt_id = attempt AND a.final_commit = commit_id AND a.evidence_digest = evidence
AND a.snapshot_digest = snapshot AND a.review_digest = review AND a.expected_old = from_commit)
SELECT (SELECT count(*) FROM marked), (SELECT count(*) FROM bosun_questions q
JOIN bosun_question_uses u ON u.question_id = q.id JOIN marked ON marked.id = q.act_id
WHERE q.kind = 'land-again' AND u.yes) INTO marks, yes;
END
$$;
-- The mark of 029, for what its caller saw. A NULL or another target is 'unknown' before anything; an act that is
-- marked already is 'before'; another pair now is 'changed'; a binding that is used up is 'before'.
CREATE FUNCTION bosun_mark_write_seen(a bigint, p text, v text, b text, attempt uuid, commit_id text, evidence text,
snapshot text, review text, repository text, ref text, from_commit text, seen_hold bigint, seen_practice bigint)
RETURNS text LANGUAGE plpgsql SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE held boolean; i bigint; c record;
BEGIN
IF v IS NULL OR b IS NULL OR repository IS DISTINCT FROM v OR ref IS DISTINCT FROM b THEN
RETURN 'unknown';
END IF;
held := bosun_gate(p, v, b);
SELECT item_id INTO i FROM bosun_acts WHERE id = a AND project = p AND volume = v AND branch = b AND kind = 'land'
AND attempt_id = attempt AND final_commit = commit_id AND evidence_digest = evidence
AND snapshot_digest = snapshot AND review_digest = review AND expected_old = from_commit;
IF FOUND THEN
IF EXISTS (SELECT 1 FROM bosun_act_marks WHERE act_id = a) THEN
RETURN 'before';
END IF;
IF NOT held AND NOT EXISTS (SELECT 1 FROM bosun_act_results WHERE act_id = a) THEN
IF NOT EXISTS (SELECT 1 FROM bosun_seen(p, v, b) s WHERE s.hold = seen_hold AND s.practice = seen_practice) THEN
RETURN 'changed';
END IF;
SELECT * INTO c FROM bosun_land_counts(p, v, b, i, attempt, commit_id, evidence, snapshot, review, from_commit);
IF c.marks >= 1 + c.yes THEN
RETURN 'before';
END IF;
END IF;
END IF;
RETURN bosun_mark_write(a, p, v, b, attempt, commit_id, evidence, snapshot, review, repository, ref, from_commit);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION bosun_land_counts(text, text, text, bigint, uuid, text, text, text, text, text),
bosun_mark_write_seen(bigint, text, text, text, uuid, text, text, text, text, text, text, text, bigint, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_land_counts(text, text, text, bigint, uuid, text, text, text, text, text) TO uw_reader;
GRANT EXECUTE ON FUNCTION
bosun_mark_write_seen(bigint, text, text, text, uuid, text, text, text, text, text, text, text, bigint, bigint) TO uw_engine;
-- The task that an item's try has, with its newest attempt. The creation holds the same lock until it commits, so
-- "none" read here is final for every creation that had reached the database.
-- +goose StatementBegin
CREATE FUNCTION bosun_tied(i bigint, p text, v text, b text, k text, OUT task text, OUT attempt text) LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
PERFORM bosun_gate(p, v, b);
SELECT t.task_id::text, coalesce((SELECT r.id::text FROM attempt_runs r WHERE r.task_id = t.task_id
ORDER BY r.started_at DESC, r.id DESC LIMIT 1), '') INTO task, attempt FROM bosun_work_tasks t
WHERE t.item_id = i AND t.project = p AND t.volume = v AND t.branch = b AND t.kind = k;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION bosun_tied(bigint, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION bosun_tied(bigint, text, text, text, text) TO uw_engine;
-- What a message changed, beside Bosun's words, in both languages or in none.
ALTER TABLE bosun_answers ADD COLUMN done_en text NOT NULL DEFAULT '' CHECK (octet_length(done_en) <= 4096),
ADD COLUMN done_es text NOT NULL DEFAULT '' CHECK (octet_length(done_es) <= 4096),
ADD CONSTRAINT bosun_answers_done CHECK ((done_en = '') = (done_es = ''));
CREATE OR REPLACE VIEW settled_bosun_messages AS
SELECT m.id, m.project, m.volume, m.branch, m.request, m.words, m.received_at, a.words AS answer, a.answered_at,
a.done_en, a.done_es FROM bosun_messages m LEFT JOIN bosun_answers a ON a.message_id = m.id;
GRANT INSERT (done_en, done_es) ON bosun_answers TO uw_ledger;

-- +goose Down
-- The release way back restores the backup.
SELECT 1;
