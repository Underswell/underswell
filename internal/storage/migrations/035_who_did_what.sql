-- +goose Up
-- Who did what (users design v3, sections 4B and 6): a line for each act somebody asked for, its results as rows
-- added after it, and the reading that joins them with Bosun's own rows. Rows are only added. Runs as uw_owner with
-- search_path = uw.

-- The closed list of acts. Package did holds the same list; a database test compares the two.
CREATE FUNCTION uw_is_act(a text) RETURNS boolean LANGUAGE sql IMMUTABLE
    RETURN a IN ('list_begins', 'signed_in', 'signed_out', 'first_account_made', 'project_registered',
        'invited', 'invitation_replaced', 'invitation_cancelled', 'entered_by_invitation', 'removed',
        'password_changed', 'password_by_link', 'link_made', 'forgot_password', 'address_asked', 'address_confirmed',
        'totp_on', 'totp_off', 'token_made', 'token_revoked',
        'asked', 'decided', 'approved', 'rejected', 'landed', 'exported', 'ran_again', 'rebuilt',
        'said_to_project', 'project_stopped',
        'machine_looked_for', 'machine_added', 'machine_checked', 'machine_removed', 'machine_accepted',
        'planner_switch_set', 'models_set', 'sandbox_limits_set', 'exclusions_set', 'image_trust_set',
        'source_added', 'source_changed', 'source_removed', 'source_secret_set', 'source_checked',
        'bosun_written', 'vessel_job_made', 'vessel_job_cancelled', 'vessel_job_abandoned',
        'runner_registered', 'runner_retired', 'runner_token_made', 'runner_token_revoked',
        'mail_set', 'mail_removed', 'mail_test_sent',
        'mail_pair_made', 'mail_pair_replaced', 'mail_pair_dropped');

-- Lower case without accents, by a fixed table of letters: no extension, and no locale decides. The last seven
-- characters of the first list are combining marks, which have no partner and are dropped.
CREATE FUNCTION uw_fold(s text) RETURNS text LANGUAGE sql IMMUTABLE
    RETURN lower(translate(s,
        U&'\00C1\00C0\00C2\00C4\00C3\00C5\00E1\00E0\00E2\00E4\00E3\00E5\00C9\00C8\00CA\00CB\00E9\00E8\00EA\00EB\00CD\00CC\00CE\00CF\00ED\00EC\00EE\00EF\00D3\00D2\00D4\00D6\00D5\00F3\00F2\00F4\00F6\00F5\00DA\00D9\00DB\00DC\00FA\00F9\00FB\00FC\00D1\00F1\00C7\00E7\00DD\00FD\00FF\0178\00C6\0152\1E9E\0300\0301\0302\0303\0308\030A\0327',
        U&'aaaaaaaaaaaaeeeeeeeeiiiiiiiioooooooooouuuuuuuunnccyyyy\00E6\0153\00DF'));

-- A thing's id that is no uuid names no row, and must not stop the reading.
CREATE FUNCTION uw_uuid(s text) RETURNS uuid LANGUAGE sql IMMUTABLE
    RETURN CASE WHEN s ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN s::uuid END;

-- A task's title: the first line of its request that is not blank, as the console shows it.
CREATE FUNCTION uw_title(s text) RETURNS text LANGUAGE sql IMMUTABLE
    RETURN left(rtrim(substring(s from '[^[:space:]][^\n]*'), E' \t\r'), 80);

CREATE TABLE acts (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
at timestamptz NOT NULL,
actor_id uuid REFERENCES accounts (id),
actor_name text,
via text NOT NULL CHECK (via IN ('session', 'bearer', 'sign_in', 'link', 'host', 'open')),
token_id text CHECK (octet_length(token_id) <= 64),
act text NOT NULL CHECK (uw_is_act(act)),
place text NOT NULL DEFAULT '' CHECK (char_length(place) <= 200),
-- somebody is named exactly when she is known: a session, a token, or a password just proved
CONSTRAINT acts_actor_known CHECK ((actor_id IS NOT NULL) = (via IN ('session', 'bearer', 'sign_in'))));

CREATE TABLE act_results (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
act_id bigint NOT NULL REFERENCES acts (id),
at timestamptz NOT NULL,
step text NOT NULL CHECK (step IN ('work', 'mail')),
did text NOT NULL DEFAULT '' CHECK (did = '' OR uw_is_act(did) AND did <> 'list_begins'),
outcome text NOT NULL CHECK (outcome IN ('done', 'already', 'accepted', 'refused', 'unknown')),
subject_id uuid REFERENCES accounts (id),
subject_name text,
thing_kind text NOT NULL DEFAULT '' CHECK (thing_kind IN ('', 'task', 'decision', 'project', 'setting', 'source',
    'machine', 'job', 'runner', 'token', 'image', 'invitation')),
thing_id text NOT NULL DEFAULT '' CHECK (char_length(thing_id) <= 200),
thing text NOT NULL DEFAULT '' CHECK (char_length(thing) <= 200),
about text NOT NULL DEFAULT '' CHECK (about ~ '^[a-z0-9_]{0,64}$'),
-- the thing as the search compares it
thing_folded text GENERATED ALWAYS AS (uw_fold(thing)) STORED);

-- The list begins once: the line below is the only one, and nothing ends it (act_results_bind).
CREATE UNIQUE INDEX acts_one_beginning ON acts (act) WHERE act = 'list_begins';
CREATE INDEX acts_newest ON acts (at DESC, id DESC);
CREATE INDEX acts_of_actor ON acts (actor_id, at DESC);
CREATE INDEX act_results_last ON act_results (act_id, step, id DESC);
-- The reading takes its range of days first, on each source.
CREATE INDEX bosun_acts_of_time ON bosun_acts (made_at);
CREATE INDEX owner_decisions_of_policy ON owner_decisions (decided_at) WHERE via = 'policy' AND action = 'approve';

-- The database writes the time and the names: the program cannot choose them.
-- +goose StatementBegin
CREATE FUNCTION acts_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    NEW.at := clock_timestamp();
    NEW.actor_name := (SELECT username FROM accounts WHERE id = NEW.actor_id);
    RETURN NEW;
END
$$;
CREATE FUNCTION act_results_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM acts WHERE id = NEW.act_id AND act = 'list_begins') THEN
        RAISE EXCEPTION 'the first line of the list takes no result' USING ERRCODE = 'check_violation';
    END IF;
    NEW.at := clock_timestamp();
    NEW.subject_name := (SELECT username FROM accounts WHERE id = NEW.subject_id);
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER acts_bind BEFORE INSERT ON acts FOR EACH ROW EXECUTE FUNCTION acts_bind();
CREATE TRIGGER act_results_bind BEFORE INSERT ON act_results FOR EACH ROW EXECUTE FUNCTION act_results_bind();
CREATE TRIGGER acts_immutable BEFORE UPDATE OR DELETE ON acts FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER acts_no_truncate BEFORE TRUNCATE ON acts FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER act_results_immutable BEFORE UPDATE OR DELETE ON act_results
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER act_results_no_truncate BEFORE TRUNCATE ON act_results
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- The list's first line; Bosun's rows older than it are left out of the reading.
INSERT INTO acts (via, act) VALUES ('host', 'list_begins');

-- The true author (section 4C): who a landing was asked as (the engine knows whether it is Bosun), and by which way
-- the exclusions were stored. NULL is a row of before: not recorded, never a guess.
ALTER TABLE landing_results ADD COLUMN requested_as text CHECK (requested_as IN ('person', 'bosun'));
CREATE OR REPLACE VIEW settled_landings AS
    SELECT decision_id, final_commit, expected_old, outcome, already_there, observed, reason, settled_at, requested_by,
           requested_as
    FROM landing_results;
ALTER TABLE project_exclusions ADD COLUMN via text CHECK (via IN ('session', 'host'));
CREATE OR REPLACE VIEW project_exclusions_current AS
SELECT DISTINCT ON (project) id, project, packages, reason, stored_at, account_id, via
FROM project_exclusions ORDER BY project, id DESC;

-- The instant of the first page of a reading (the transaction's setting); with none, everything there is.
CREATE FUNCTION uw_upto() RETURNS timestamptz LANGUAGE sql STABLE
    RETURN coalesce(nullif(current_setting('uw.history_upto', true), '')::timestamptz, 'infinity');

-- One line for each act, with the last result of its work (unknown when none is said) and of its mail; then Bosun's
-- own acts and the approvals of the policy, read from their rows, from the list's first line on. A task's title and
-- a decision's reason are read from their own rows. Held and moved acts of Bosun did nothing and are left out. A
-- landing of his reads done only when recorded as asked by him, already when by a person, else unknown. source tells whose id is: act, bosun or, for the
-- policy's approvals, none (0: thing_id is the decision).
-- The reading filters a range of days first. Without words it counts and pages the keys alone, which join nothing
-- of a line; who_did_what is read for the page's own lines, and for every line of the range only to search it.
-- ref tells the policy's approvals apart. Every column has one type in all three parts, or the database does not
-- take a filter into them and reads them all. who_did_search is what a word is looked for in; a title is folded when
-- it is searched, so that creating a task never depends on the record.
CREATE VIEW who_did_keys AS
SELECT 'act'::text AS source, a.id, a.at, a.actor_id, a.via, NULL::uuid AS ref
FROM acts a
UNION ALL
SELECT 'bosun', b.id, b.made_at, NULL::uuid, 'bosun', NULL::uuid
FROM bosun_acts b
LEFT JOIN bosun_act_results r ON r.act_id = b.id AND r.made_at <= (SELECT uw_upto())
WHERE (r.outcome IS NULL OR r.outcome NOT IN ('held', 'moved'))
    AND b.made_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1)
UNION ALL
SELECT 'policy', 0::bigint, d.decided_at, NULL::uuid, 'bosun', d.id
FROM owner_decisions d
WHERE d.via = 'policy' AND d.action = 'approve'
    AND d.decided_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1);

-- What a search compares, one row for each line of the keys: the same columns, then the person it was done to, the
-- thing's name, the task's title and the act. Each is judged with the rows up to the first page's instant.
CREATE VIEW who_did_search AS
SELECT 'act'::text AS source, a.id, a.at, a.actor_id, a.via, NULL::uuid AS ref, w.subject_id,
    coalesce(w.thing_folded, '') AS thing_folded, coalesce(uw_fold(uw_title(t.instruction)), '') AS title_folded,
    coalesce(nullif(w.did, ''), a.act) AS code
FROM acts a
LEFT JOIN LATERAL (SELECT * FROM act_results r
    WHERE r.act_id = a.id AND r.step = 'work' AND r.at <= (SELECT uw_upto()) ORDER BY r.id DESC LIMIT 1) w ON true
LEFT JOIN owner_decisions d ON d.id = CASE WHEN w.thing_kind = 'decision' THEN uw_uuid(w.thing_id) END
LEFT JOIN tasks t ON t.id = coalesce(d.task_id, CASE WHEN w.thing_kind = 'task' THEN uw_uuid(w.thing_id) END)
UNION ALL
SELECT 'bosun', b.id, b.made_at, NULL::uuid, 'bosun', NULL::uuid, NULL::uuid, ''::text,
    coalesce(nullif(uw_fold(uw_title(t.instruction)), ''), uw_fold(uw_title(i.instruction)), ''),
    CASE b.kind WHEN 'start' THEN 'asked' WHEN 'land' THEN 'landed' ELSE 'ran_again' END
FROM bosun_acts b
JOIN bosun_work i ON i.id = b.item_id
LEFT JOIN bosun_act_results r ON r.act_id = b.id AND r.made_at <= (SELECT uw_upto())
LEFT JOIN tasks t ON t.id = coalesce(b.task_id, (SELECT k.task_id FROM bosun_work_tasks k
    WHERE k.item_id = b.item_id AND k.kind = 'first' AND k.made_at <= (SELECT uw_upto())))
WHERE (r.outcome IS NULL OR r.outcome NOT IN ('held', 'moved'))
    AND b.made_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1)
UNION ALL
SELECT 'policy', 0::bigint, d.decided_at, NULL::uuid, 'bosun', d.id, NULL::uuid, ''::text, coalesce(uw_fold(uw_title(t.instruction)), ''),
    'approved'
FROM owner_decisions d
LEFT JOIN tasks t ON t.id = d.task_id
WHERE d.via = 'policy' AND d.action = 'approve'
    AND d.decided_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1);

CREATE VIEW who_did_what AS
SELECT 'act'::text AS source, a.id, a.at, a.actor_id, a.actor_name, a.via, a.act, a.place,
    coalesce(w.did, '') AS did, coalesce(w.outcome, 'unknown') AS outcome, w.at AS ended_at,
    w.subject_id, w.subject_name, coalesce(w.thing_kind, '') AS thing_kind, coalesce(w.thing_id, '') AS thing_id,
    coalesce(w.thing, '') AS thing, coalesce(w.about, '') AS about,
    coalesce(uw_title(t.instruction), '') AS title, coalesce(d.reason, '') AS reason,
    (SELECT r.outcome FROM act_results r
        WHERE r.act_id = a.id AND r.step = 'mail' ORDER BY r.id DESC LIMIT 1) AS mail_outcome,
    NULL::uuid AS ref, t.id AS task_ref
FROM acts a
LEFT JOIN LATERAL (SELECT * FROM act_results r
    WHERE r.act_id = a.id AND r.step = 'work' ORDER BY r.id DESC LIMIT 1) w ON true
LEFT JOIN owner_decisions d ON d.id = CASE WHEN w.thing_kind = 'decision' THEN uw_uuid(w.thing_id) END
LEFT JOIN tasks t ON t.id = coalesce(d.task_id, CASE WHEN w.thing_kind = 'task' THEN uw_uuid(w.thing_id) END)
UNION ALL
SELECT 'bosun'::text, b.id, b.made_at, NULL::uuid, NULL::text, 'bosun'::text,
    CASE b.kind WHEN 'start' THEN 'asked' WHEN 'land' THEN 'landed' ELSE 'ran_again' END, ''::text, ''::text,
    CASE WHEN r.outcome = 'done' AND b.kind = 'land' AND l.requested_as = 'person' THEN 'already'
        WHEN r.outcome = 'done' AND (b.kind <> 'land' OR l.requested_as = 'bosun') THEN 'done'
        WHEN r.outcome IN ('refused', 'failed') THEN 'refused'
        ELSE 'unknown' END,
    r.made_at, NULL::uuid, NULL::text, 'task'::text, coalesce(k.task_id::text, ''), ''::text, b.kind,
    coalesce(uw_title(t.instruction), uw_title(i.instruction), ''), ''::text, NULL::text,
    NULL::uuid, k.task_id
FROM bosun_acts b
JOIN bosun_work i ON i.id = b.item_id
LEFT JOIN bosun_act_results r ON r.act_id = b.id
LEFT JOIN LATERAL (SELECT coalesce(b.task_id, (SELECT f.task_id FROM bosun_work_tasks f
    WHERE f.item_id = b.item_id AND f.kind = 'first')) AS task_id) k ON true
LEFT JOIN tasks t ON t.id = k.task_id
LEFT JOIN owner_decisions d ON d.task_id = b.task_id AND b.kind = 'land'
LEFT JOIN landing_results l ON l.decision_id = d.id
WHERE NOT EXISTS (SELECT 1 FROM bosun_act_results h
        WHERE h.act_id = b.id AND h.outcome IN ('held', 'moved') AND h.made_at <= (SELECT uw_upto()))
    AND b.made_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1)
UNION ALL
SELECT 'policy'::text, 0::bigint, d.decided_at, NULL::uuid, NULL::text, 'bosun'::text, 'approved'::text, ''::text, ''::text,
    'done'::text, d.decided_at, NULL::uuid, NULL::text,
    'decision'::text, d.id::text, ''::text, ''::text, coalesce(uw_title(t.instruction), ''), d.reason, NULL::text,
    d.id, d.task_id
FROM owner_decisions d
JOIN tasks t ON t.id = d.task_id
WHERE d.via = 'policy' AND d.action = 'approve'
    AND d.decided_at >= (SELECT at FROM acts WHERE act = 'list_begins' ORDER BY id LIMIT 1);

REVOKE ALL ON acts, act_results, who_did_keys, who_did_search, who_did_what FROM PUBLIC;
REVOKE ALL ON FUNCTION uw_is_act(text), uw_fold(text), uw_uuid(text), uw_title(text), uw_upto(), acts_bind(), act_results_bind() FROM PUBLIC;
GRANT SELECT ON acts, act_results, who_did_keys, who_did_search, who_did_what TO uw_auth;
GRANT INSERT (actor_id, via, token_id, act, place) ON acts TO uw_auth;
GRANT INSERT (act_id, step, did, outcome, subject_id, thing_kind, thing_id, thing, about) ON act_results TO uw_auth;
GRANT EXECUTE ON FUNCTION uw_is_act(text), uw_fold(text), uw_uuid(text), uw_title(text), uw_upto() TO uw_auth;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP VIEW who_did_keys, who_did_search, who_did_what;
DROP INDEX bosun_acts_of_time, owner_decisions_of_policy;
DROP TABLE act_results, acts;
DROP FUNCTION acts_bind(), act_results_bind(), uw_is_act(text), uw_fold(text), uw_uuid(text), uw_title(text), uw_upto();
DROP VIEW settled_landings, project_exclusions_current;
ALTER TABLE landing_results DROP COLUMN requested_as;
ALTER TABLE project_exclusions DROP COLUMN via;
CREATE VIEW settled_landings AS
    SELECT decision_id, final_commit, expected_old, outcome, already_there, observed, reason, settled_at, requested_by
    FROM landing_results;
CREATE VIEW project_exclusions_current AS
SELECT DISTINCT ON (project) id, project, packages, reason, stored_at FROM project_exclusions ORDER BY project, id DESC;
REVOKE ALL ON settled_landings, project_exclusions_current FROM PUBLIC;
GRANT SELECT ON settled_landings TO uw_reader;
GRANT SELECT ON project_exclusions_current TO uw_reader, uw_engine;
