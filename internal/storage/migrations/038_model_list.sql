-- +goose Up
-- The list of models that the person keeps. added_schema: the migration that added a ready row, so that an upgrade
-- can count what a release adds. Runs as uw_owner with search_path = uw.
CREATE TABLE model_rows (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    runtime text NOT NULL CHECK (runtime IN ('claude', 'codex', 'opencode')),
    name text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9./-]{0,63}$'),
    nickname text NOT NULL CHECK (char_length(nickname) BETWEEN 1 AND 40),
    origin text NOT NULL CHECK (origin IN ('ready', 'person')),
    place integer NOT NULL,
    trains text NOT NULL DEFAULT 'unknown' CHECK (trains IN ('yes', 'no', 'unknown')),
    added_by uuid REFERENCES accounts (id),
    added_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    added_schema integer,
    removed_by uuid REFERENCES accounts (id),
    removed_at timestamptz,
    CHECK ((origin = 'ready') = (added_schema IS NOT NULL))
);
CREATE UNIQUE INDEX model_rows_one_live ON model_rows (name) WHERE removed_at IS NULL;

INSERT INTO model_rows (runtime, name, nickname, origin, place, added_schema)
SELECT runtime, name, nickname, 'ready', place, 38 FROM (VALUES
    ('claude', 'claude-haiku-5-5', 'Haiku 5.5', 1),
    ('claude', 'claude-sonnet-5-5', 'Sonnet 5.5', 2),
    ('claude', 'claude-sonnet-5-6', 'Sonnet 5.6', 3),
    ('claude', 'claude-opus-5-5', 'Opus 5.5', 4),
    ('claude', 'claude-opus-5-6', 'Opus 5.6', 5),
    ('claude', 'claude-fable-5-2', 'Fable 5.2', 6),
    ('codex', 'gpt-6.2-sol', 'GPT-6.2 Sol', 1),
    ('codex', 'gpt-6.2-astra', 'GPT-6.2 Astra', 2),
    ('codex', 'gpt-6.1-sol', 'GPT-6.1 Sol', 3),
    ('codex', 'gpt-6.1-terra', 'GPT-6.1 Terra', 4),
    ('codex', 'gpt-6-astra', 'GPT-6 Astra', 5),
    ('codex', 'gpt-6-sol', 'GPT-6 Sol', 6),
    ('codex', 'gpt-6-luna', 'GPT-6 Luna', 7),
    ('codex', 'gpt-5.6-sol', 'GPT-5.6 Sol', 8),
    ('codex', 'gpt-5.6-terra', 'GPT-5.6 Terra', 9),
    ('codex', 'gpt-5.6-luna', 'GPT-5.6 Luna', 10),
    ('codex', 'gpt-5.5', 'GPT-5.5', 11),
    ('opencode', 'opencode/claude-sonnet-5-5', 'Sonnet 5.5 (OpenCode)', 1)
) AS v (runtime, name, nickname, place);

-- A name belongs to one provider for ever, its removed rows counted.
-- +goose StatementBegin
CREATE FUNCTION model_rows_one_provider() RETURNS trigger LANGUAGE plpgsql
    SET search_path = uw, pg_temp AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM model_rows WHERE name = NEW.name AND runtime <> NEW.runtime) THEN
        RAISE EXCEPTION 'the name belongs to another provider' USING ERRCODE = 'UW038';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER model_rows_one_provider BEFORE INSERT OR UPDATE OF runtime, name ON model_rows
    FOR EACH ROW EXECUTE FUNCTION model_rows_one_provider();

REVOKE ALL ON model_rows FROM PUBLIC;
REVOKE ALL ON FUNCTION model_rows_one_provider() FROM PUBLIC;
GRANT SELECT ON model_rows TO uw_reader, uw_engine, uw_ledger;
GRANT INSERT (runtime, name, nickname, origin, place, trains, added_by), UPDATE (nickname, removed_by, removed_at)
    ON model_rows TO uw_ledger;

-- A proof of one name, asked once: its id is the request's. Its end is written once, and one proof is open at a time.
CREATE TABLE model_proofs (
    id uuid PRIMARY KEY,
    runtime text NOT NULL CHECK (runtime IN ('claude', 'codex', 'opencode')),
    name text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9./-]{0,63}$'),
    effort text NOT NULL CHECK (effort ~ '^[a-z]{0,16}$'),
    row_id bigint REFERENCES model_rows (id),
    account_id uuid NOT NULL REFERENCES accounts (id),
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    ended_at timestamptz,
    result text CHECK (result IN ('works', 'no-tool', 'other-model', 'no-such-model', 'cut', 'no-answer', 'failed')),
    words text CHECK (char_length(words) <= 300),
    CHECK ((ended_at IS NULL) = (result IS NULL))
);
CREATE UNIQUE INDEX model_proofs_one_open ON model_proofs ((true)) WHERE ended_at IS NULL;
-- +goose StatementBegin
CREATE FUNCTION model_proofs_end_once() RETURNS trigger LANGUAGE plpgsql
    SET search_path = uw, pg_temp AS $$
BEGIN
    IF OLD.ended_at IS NOT NULL THEN
        RAISE EXCEPTION 'the end of a proof is written once' USING ERRCODE = 'UW038';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER model_proofs_end_once BEFORE UPDATE ON model_proofs
    FOR EACH ROW EXECUTE FUNCTION model_proofs_end_once();

REVOKE ALL ON model_proofs FROM PUBLIC;
REVOKE ALL ON FUNCTION model_proofs_end_once() FROM PUBLIC;
GRANT SELECT ON model_proofs TO uw_reader, uw_ledger;
GRANT INSERT (id, runtime, name, effort, row_id, account_id), UPDATE (row_id, ended_at, result, words)
    ON model_proofs TO uw_ledger;

-- M2: live, and the last clear result works; with none, ready.
CREATE FUNCTION model_can_be_chosen(rt text, n text) RETURNS boolean LANGUAGE sql STABLE
    SET search_path = uw, pg_temp AS $$
    SELECT EXISTS (SELECT 1 FROM model_rows r WHERE r.removed_at IS NULL AND r.runtime = rt AND r.name = n AND coalesce(
        (SELECT p.result = 'works' FROM model_proofs p
            WHERE p.row_id = r.id AND p.result IN ('works', 'no-tool', 'other-model', 'no-such-model')
            ORDER BY p.ended_at DESC LIMIT 1), r.origin = 'ready'))
$$;

-- A new choice can be chosen; an earlier one is carried. Runs after 012's bind trigger.
-- Lock "uwmodl" first.
-- +goose StatementBegin
CREATE FUNCTION model_assignment_revisions_choose() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(129155797574764);
    IF EXISTS (SELECT 1 FROM jsonb_array_elements(NEW.entries) e
            WHERE NOT model_can_be_chosen(e->>'runtime', e->>'model')
            AND NOT EXISTS (SELECT 1 FROM model_assignment_revisions p, jsonb_array_elements(p.entries) o
                WHERE p.id = NEW.prev_id AND o = e)
            -- the first save: the unit's choice, sent by the store, stays while its ready row lives
            AND NOT (NEW.prev_id IS NULL AND EXISTS (SELECT 1 FROM model_rows r
                WHERE r.removed_at IS NULL AND r.origin = 'ready' AND r.runtime = e->>'runtime' AND r.name = e->>'model'
                AND e - 'product' - 'role' = nullif(current_setting('uw.unit_choice', true), '')::jsonb))) THEN
        RAISE EXCEPTION 'a model that cannot be chosen' USING ERRCODE = 'UW038';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER model_assignment_revisions_choose BEFORE INSERT ON model_assignment_revisions
    FOR EACH ROW EXECUTE FUNCTION model_assignment_revisions_choose();
REVOKE ALL ON FUNCTION model_can_be_chosen(text, text), model_assignment_revisions_choose() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION model_can_be_chosen(text, text) TO uw_reader, uw_ledger;

-- M2: where a name is still bound: the assignment that holds now (task_id null) and each task bound to a revision
-- that names it, with its input, its revision's entries and its settled phases. A removal reads it under the
-- exclusive lock.
CREATE FUNCTION model_holders(n text)
    RETURNS TABLE (task_id uuid, product_input bytea, entries jsonb, phases jsonb)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = uw, pg_temp AS $$
    SELECT NULL::uuid, NULL::bytea, c.entries, '[]'::jsonb FROM model_assignment_current c
    UNION ALL
    SELECT t.id, t.product_input, r.entries,
        coalesce((SELECT jsonb_agg(jsonb_build_object('Ordinal', a.ordinal, 'Status', a.status,
                'Verdict', coalesce(v.outcome, '')) ORDER BY a.ordinal)
            FROM settled_attempts a LEFT JOIN settled_verdicts v ON v.attempt_id = a.id WHERE a.task_id = t.id), '[]')
    FROM tasks t JOIN model_assignment_revisions r ON r.id = t.model_assignment_id
    WHERE r.entries @> jsonb_build_array(jsonb_build_object('model', n))
$$;
REVOKE ALL ON FUNCTION model_holders(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION model_holders(text) TO uw_ledger;
-- the store reads the revision it replaces, to carry its choices
GRANT SELECT (id, entries) ON model_assignment_revisions TO uw_ledger;

CREATE OR REPLACE FUNCTION uw_is_act(a text) RETURNS boolean LANGUAGE sql IMMUTABLE
    RETURN a IN ('list_begins','signed_in','signed_out','first_account_made','project_registered','invited','invitation_replaced','invitation_cancelled',
'entered_by_invitation','removed','password_changed','password_by_link','link_made','forgot_password','address_asked','address_confirmed','totp_on',
'totp_off','token_made','token_revoked','asked','decided','approved','rejected','landed','exported','ran_again','rebuilt','said_to_project',
'project_stopped','machine_looked_for','machine_added','machine_checked','machine_removed','machine_accepted','planner_switch_set','models_set',
'sandbox_limits_set','exclusions_set','image_trust_set','source_added','source_changed','source_removed','source_secret_set','source_checked',
'bosun_written','vessel_job_made','vessel_job_cancelled','vessel_job_abandoned','runner_registered','runner_retired','runner_token_made',
'runner_token_revoked','mail_set','mail_removed','mail_test_sent','mail_pair_made','mail_pair_replaced','mail_pair_dropped','model_added',
'model_renamed','model_removed','model_asked','model_unproven');

-- +goose Down
DROP TRIGGER model_assignment_revisions_choose ON model_assignment_revisions;
DROP FUNCTION model_assignment_revisions_choose();
DROP FUNCTION model_can_be_chosen(text, text);
DROP FUNCTION model_holders(text);
REVOKE SELECT (id, entries) ON model_assignment_revisions FROM uw_ledger;
DROP TABLE model_proofs;
DROP TABLE model_rows;
DROP FUNCTION model_proofs_end_once();
DROP FUNCTION model_rows_one_provider();
