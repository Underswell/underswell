-- +goose Up
-- People and links (users design v3, sections 4A, 4C and 4E). The accounts of before keep id, name, password, TOTP,
-- sessions and tokens: every one has the role admin and no address, and the first stays the first. Runs as uw_owner
-- with search_path = uw.

-- A person. email is the address that counts; email_verified_at says that a link mailed to it was used. password_set_at
-- NULL means as created. The database keeps credential_version: it rises when the way in changes.
ALTER TABLE accounts
    ADD COLUMN role text NOT NULL DEFAULT 'admin' CONSTRAINT accounts_role_check CHECK (role IN ('admin')),
    ADD COLUMN email text CONSTRAINT accounts_email_check CHECK (char_length(email) <= 254
        AND email ~ '^[^@[:space:][:cntrl:]]+@[^@[:space:][:cntrl:]]+$'),
    ADD COLUMN email_verified_at timestamptz,
    ADD COLUMN removed_at timestamptz,
    ADD COLUMN removed_by uuid REFERENCES accounts (id),
    ADD COLUMN password_set_at timestamptz,
    ADD COLUMN credential_version integer NOT NULL DEFAULT 1,
    ADD CONSTRAINT accounts_first_stays CHECK (NOT is_first OR removed_at IS NULL),
    ADD CONSTRAINT accounts_removed_whole CHECK (removed_by IS NULL OR removed_at IS NOT NULL),
    ADD CONSTRAINT accounts_confirmed_has_address CHECK (email_verified_at IS NULL OR email IS NOT NULL);
CREATE UNIQUE INDEX accounts_one_address ON accounts (lower(email)) WHERE removed_at IS NULL;

-- +goose StatementBegin
CREATE FUNCTION accounts_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    IF OLD.removed_at IS NOT NULL THEN
        RAISE EXCEPTION 'a removed account never changes' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.role IS DISTINCT FROM OLD.role OR NEW.username IS DISTINCT FROM OLD.username
            OR NEW.is_first IS DISTINCT FROM OLD.is_first THEN
        RAISE EXCEPTION 'the role, the name and who is first never change' USING ERRCODE = 'check_violation';
    END IF;
    NEW.credential_version := OLD.credential_version
        + CASE WHEN NEW.password_hash IS DISTINCT FROM OLD.password_hash
            OR NEW.totp_enabled IS DISTINCT FROM OLD.totp_enabled THEN 1 ELSE 0 END;
    IF NEW.email IS DISTINCT FROM OLD.email AND NEW.email_verified_at IS NOT DISTINCT FROM OLD.email_verified_at THEN
        NEW.email_verified_at := NULL;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER accounts_bind BEFORE UPDATE ON accounts FOR EACH ROW EXECUTE FUNCTION accounts_bind();

REVOKE ALL ON FUNCTION accounts_bind() FROM PUBLIC;

-- A token is made when its row is, not when the request began to wait for its account: both times move by the wait,
-- so its life is the one asked. The program still cannot write created_at.
-- +goose StatementBegin
CREATE FUNCTION bearer_tokens_made() RETURNS trigger LANGUAGE plpgsql SET search_path = uw, pg_temp AS $$
DECLARE
    waited interval := clock_timestamp() - transaction_timestamp();
BEGIN
    IF NEW.created_at = transaction_timestamp() THEN
        NEW.created_at := NEW.created_at + waited;
        NEW.expires_at := NEW.expires_at + waited;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER bearer_tokens_made BEFORE INSERT ON bearer_tokens FOR EACH ROW EXECUTE FUNCTION bearer_tokens_made();
REVOKE ALL ON FUNCTION bearer_tokens_made() FROM PUBLIC;
GRANT INSERT (email), UPDATE (password_hash, password_set_at, email, email_verified_at, removed_at, removed_by)
    ON accounts TO uw_auth;

-- A link to enter by invitation, choose a password or confirm an address. Of its key only the SHA-256 is kept. A link
-- is open until it is used or voided; its life is the database's: 24 hours to enter, 1 hour for the rest. for_version
-- and for_email are the account's credential version and address when it was made: what gave it its right.
CREATE TABLE account_links (
    id          uuid PRIMARY KEY,
    purpose     text NOT NULL CHECK (purpose IN ('invite', 'password', 'email')),
    account_id  uuid REFERENCES accounts (id),
    username    text CHECK (username ~ '^[a-z0-9._-]{1,64}$'),
    email       text CHECK (char_length(email) <= 254 AND email ~ '^[^@[:space:][:cntrl:]]+@[^@[:space:][:cntrl:]]+$'),
    key_digest  bytea NOT NULL UNIQUE CHECK (octet_length(key_digest) = 32),
    for_version integer,
    for_email   text,
    act_id      bigint NOT NULL REFERENCES acts (id),
    made_by     uuid REFERENCES accounts (id),
    made_via    text NOT NULL CHECK (made_via IN ('session', 'bearer', 'sign_in', 'link', 'host', 'open')),
    made_at     timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    voided_at   timestamptz,
    mail_state  text CHECK (mail_state IN ('waiting', 'accepted', 'refused', 'unknown', 'not_sent')),
    CONSTRAINT account_links_shape CHECK (CASE purpose
        WHEN 'invite' THEN account_id IS NULL AND username IS NOT NULL
        WHEN 'password' THEN account_id IS NOT NULL AND username IS NULL AND email IS NULL
        ELSE account_id IS NOT NULL AND username IS NULL AND email IS NOT NULL END),
    -- as in acts: somebody is named exactly when she is known
    CONSTRAINT account_links_maker CHECK ((made_by IS NOT NULL) = (made_via IN ('session', 'bearer', 'sign_in'))),
    CONSTRAINT account_links_one_end CHECK (used_at IS NULL OR voided_at IS NULL));

-- One open link. An index cannot look at the clock: who makes a link first voids the expired and the former.
CREATE UNIQUE INDEX account_links_one_invited_name ON account_links (username)
    WHERE purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL;
CREATE UNIQUE INDEX account_links_one_invited_address ON account_links (lower(email))
    WHERE purpose = 'invite' AND used_at IS NULL AND voided_at IS NULL;
CREATE UNIQUE INDEX account_links_one_of_account ON account_links (account_id, purpose)
    WHERE purpose <> 'invite' AND used_at IS NULL AND voided_at IS NULL;

-- +goose StatementBegin
CREATE FUNCTION account_links_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    a accounts%ROWTYPE;
BEGIN
    NEW.made_at := clock_timestamp();
    NEW.expires_at := NEW.made_at + CASE WHEN NEW.purpose = 'invite' THEN interval '24 hours' ELSE interval '1 hour' END;
    NEW.for_version := NULL;
    NEW.for_email := NULL;
    -- who made it is who the act says: the two never tell two stories
    SELECT actor_id, via INTO NEW.made_by, NEW.made_via FROM acts WHERE id = NEW.act_id;
    IF EXISTS (SELECT 1 FROM accounts WHERE id = NEW.made_by AND removed_at IS NOT NULL) THEN
        RAISE EXCEPTION 'a removed account makes no link' USING ERRCODE = 'check_violation';
    END IF;
    SELECT * INTO a FROM accounts WHERE id = NEW.account_id;
    IF NOT FOUND THEN
        RETURN NEW; -- an invitation; an unknown account is left to the foreign key
    END IF;
    IF a.removed_at IS NOT NULL THEN
        RAISE EXCEPTION 'a removed account gets no link' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.purpose = 'password' AND a.is_first AND NEW.made_via NOT IN ('open', 'host') THEN
        RAISE EXCEPTION 'the first account takes a password link only by mail or from the machine'
            USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.purpose = 'password' AND NEW.made_via = 'open' AND a.email_verified_at IS NULL THEN
        RAISE EXCEPTION 'a forgotten password goes to a confirmed address only' USING ERRCODE = 'check_violation';
    END IF;
    NEW.for_version := a.credential_version;
    NEW.for_email := a.email;
    RETURN NEW;
END
$$;

-- An end is set once, and the mail only goes forward: not yet, waiting, then how it ended.
CREATE FUNCTION account_links_marks() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    IF OLD.used_at IS NOT NULL AND NEW.used_at IS DISTINCT FROM OLD.used_at
            OR OLD.voided_at IS NOT NULL AND NEW.voided_at IS DISTINCT FROM OLD.voided_at THEN
        RAISE EXCEPTION 'a link ends once' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.mail_state IS DISTINCT FROM OLD.mail_state AND OLD.mail_state IS NOT NULL
            AND NOT (OLD.mail_state = 'waiting' AND coalesce(NEW.mail_state <> 'waiting', false)) THEN
        RAISE EXCEPTION 'the mail of a link only goes forward' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END
$$;

-- A new password, TOTP or address, and a removal, void every open link of the account in the same transaction; a
-- removal and a new password also the links she made (an invitation made with her stolen session). So no path of the program can forget it. (A link in use is marked used first.)
CREATE FUNCTION accounts_void_links() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    IF NEW.password_hash IS DISTINCT FROM OLD.password_hash OR NEW.totp_enabled IS DISTINCT FROM OLD.totp_enabled
            OR NEW.email IS DISTINCT FROM OLD.email OR NEW.removed_at IS DISTINCT FROM OLD.removed_at THEN
        UPDATE account_links SET voided_at = clock_timestamp()
         WHERE used_at IS NULL AND voided_at IS NULL
           AND (account_id = NEW.id OR made_by = NEW.id
                AND (NEW.removed_at IS NOT NULL OR NEW.password_hash IS DISTINCT FROM OLD.password_hash));
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER account_links_bind BEFORE INSERT ON account_links FOR EACH ROW EXECUTE FUNCTION account_links_bind();
CREATE TRIGGER account_links_marks BEFORE UPDATE ON account_links FOR EACH ROW EXECUTE FUNCTION account_links_marks();
CREATE TRIGGER accounts_void_links AFTER UPDATE ON accounts FOR EACH ROW EXECUTE FUNCTION accounts_void_links();

REVOKE ALL ON account_links FROM PUBLIC;
REVOKE ALL ON FUNCTION account_links_bind(), account_links_marks(), accounts_void_links() FROM PUBLIC;
GRANT SELECT ON account_links TO uw_auth;
GRANT INSERT (id, purpose, account_id, username, email, key_digest, act_id, mail_state)
    ON account_links TO uw_auth;
GRANT UPDATE (used_at, voided_at, mail_state) ON account_links TO uw_auth;

-- What was the first account's is now any person's who is not removed (section 5). The seven functions below are the
-- ones of before with that question, with the words of before (the program reads them); the policy's approvals stay
-- the first account's, and Bosun's triggers are untouched.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION owner_decisions_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    a attempts%ROWTYPE;
    t tasks%ROWTYPE;
    v verdicts%ROWTYPE;
    r review_artifacts%ROWTYPE;
BEGIN
    PERFORM 1 FROM tasks WHERE id = NEW.task_id FOR UPDATE; -- the row lock StartAttempt takes (75-2)
    IF EXISTS (SELECT 1 FROM owner_decisions WHERE task_id = NEW.task_id) THEN
        RAISE EXCEPTION 'task % already has a decision', NEW.task_id USING ERRCODE = 'UW008';
    END IF;
    SELECT * INTO t FROM tasks WHERE id = NEW.task_id;
    IF NOT FOUND THEN
        RETURN NEW; -- left to the foreign key
    END IF;
    IF t.target_ref IS NULL THEN
        RAISE EXCEPTION 'task % has no landing target', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF NEW.target_repository IS DISTINCT FROM t.target_repository OR NEW.target_ref IS DISTINCT FROM t.target_ref THEN
        RAISE EXCEPTION 'the target is not the landing target of task %', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF NEW.expected_old IS DISTINCT FROM t.base_commit THEN
        RAISE EXCEPTION 'the expected old target commit is not the base commit of task %', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO a FROM attempts WHERE id = NEW.attempt_id;
    IF NOT FOUND OR a.task_id <> NEW.task_id THEN
        RAISE EXCEPTION 'attempt % is not a settled attempt of task %', NEW.attempt_id, NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF EXISTS (SELECT 1 FROM attempt_runs WHERE task_id = NEW.task_id AND ended_at IS NULL) THEN
        RAISE EXCEPTION 'task % has an open attempt: its workflow is not complete', NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF EXISTS (SELECT 1 FROM attempts WHERE task_id = NEW.task_id AND ordinal > a.ordinal) THEN
        RAISE EXCEPTION 'attempt % is not the final attempt of task %', NEW.attempt_id, NEW.task_id USING ERRCODE = 'UW007';
    END IF;
    IF a.status <> 'succeeded' THEN
        RAISE EXCEPTION 'attempt % did not succeed (%)', NEW.attempt_id, a.status USING ERRCODE = 'UW007';
    END IF;
    IF a.final_commit IS DISTINCT FROM NEW.final_commit THEN
        RAISE EXCEPTION 'the commit is not the final commit of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO v FROM verdicts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt % has no verdict', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.outcome <> 'pass' THEN
        RAISE EXCEPTION 'the verdict of attempt % is %, not pass', NEW.attempt_id, v.outcome USING ERRCODE = 'UW007';
    ELSIF v.revision <> NEW.verdict_revision THEN
        RAISE EXCEPTION 'the verdict revision is not the revision of the verdict of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.evidence_digest <> NEW.evidence_digest THEN
        RAISE EXCEPTION 'the evidence digest is not the one the verdict of attempt % judged', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF v.snapshot_digest IS NULL OR v.snapshot_digest <> NEW.snapshot_digest THEN
        RAISE EXCEPTION 'the snapshot digest is not the one the verdict of attempt % judged', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    SELECT * INTO r FROM review_artifacts WHERE attempt_id = NEW.attempt_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'attempt % has no review', NEW.attempt_id USING ERRCODE = 'UW007';
    ELSIF NOT r.complete THEN
        RAISE EXCEPTION 'the review of attempt % is incomplete: %', NEW.attempt_id, r.reason USING ERRCODE = 'UW007';
    ELSIF r.diff_digest <> NEW.review_digest THEN
        RAISE EXCEPTION 'the review digest is not the digest of the review of attempt %', NEW.attempt_id USING ERRCODE = 'UW007';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND removed_at IS NULL AND (is_first OR NEW.via IS DISTINCT FROM 'policy')) THEN
        RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW007';
    END IF;
    NEW.decided_at := clock_timestamp(); -- the writer cannot date its own decision
    RETURN NEW;
END
$$;
CREATE OR REPLACE FUNCTION planner_switch_flips_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
last planner_switch_flips%ROWTYPE;
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND removed_at IS NULL) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW010';
END IF;
SELECT * INTO last FROM planner_switch_flips WHERE project = NEW.project ORDER BY id DESC LIMIT 1;
IF NEW.prev_id IS DISTINCT FROM last.id THEN
RAISE EXCEPTION 'the flip does not replace the latest flip of the project' USING ERRCODE = 'UW010';
END IF;
IF NEW.state = coalesce(last.state, 'off') THEN
RAISE EXCEPTION 'the switch is already %', NEW.state USING ERRCODE = 'UW010';
END IF;
NEW.flipped_at := clock_timestamp(); -- the writer cannot date its own flip
RETURN NEW;
END
$$;
CREATE OR REPLACE FUNCTION model_assignment_revisions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
canonical text := model_assignment_canonical(NEW.entries);
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND removed_at IS NULL) THEN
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
CREATE OR REPLACE FUNCTION package_sources_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.changed_by AND removed_at IS NULL) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW010';
END IF;
IF TG_OP = 'INSERT' THEN
NEW.revision := 1;
RETURN NEW;
END IF;
IF OLD.removed_at IS NOT NULL THEN
RAISE EXCEPTION 'the source is removed' USING ERRCODE = 'UW010';
END IF;
IF NEW.id <> OLD.id OR NEW.created_at <> OLD.created_at THEN
RAISE EXCEPTION 'a source keeps its id and its creation' USING ERRCODE = 'UW010';
END IF;
NEW.revision := OLD.revision + 1;
RETURN NEW;
END
$$;
CREATE OR REPLACE FUNCTION image_trust_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.changed_by AND removed_at IS NULL) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW010';
END IF;
NEW.set_at := clock_timestamp();
IF TG_OP = 'INSERT' THEN
NEW.revision := 1;
RETURN NEW;
END IF;
IF OLD.removed_at IS NOT NULL THEN
RAISE EXCEPTION 'the setting is removed' USING ERRCODE = 'UW010';
END IF;
IF NEW.id <> OLD.id OR NEW.host <> OLD.host OR NEW.created_at <> OLD.created_at THEN
RAISE EXCEPTION 'a setting keeps its id, its host and its creation' USING ERRCODE = 'UW010';
END IF;
IF NEW.removed_at IS NULL AND NEW.level = OLD.level AND NEW.reason = OLD.reason THEN
RAISE EXCEPTION 'the change changes nothing' USING ERRCODE = 'UW010';
END IF;
NEW.revision := OLD.revision + 1;
RETURN NEW;
END
$$;
CREATE OR REPLACE FUNCTION project_exclusions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND removed_at IS NULL) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW011';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM project_exclusions WHERE project = NEW.project) THEN
RAISE EXCEPTION 'the revision does not replace the latest revision' USING ERRCODE = 'UW011';
END IF;
IF EXISTS (SELECT 1 FROM unnest(NEW.packages) p WHERE p !~ '^[a-z0-9]([a-z0-9-]{0,98}[a-z0-9])?$')
OR NEW.packages IS DISTINCT FROM (SELECT coalesce(array_agg(DISTINCT p COLLATE "C" ORDER BY p COLLATE "C"), '{}') FROM unnest(NEW.packages) p) THEN
RAISE EXCEPTION 'the packages are not sorted names without a repeat' USING ERRCODE = 'UW011';
END IF;
NEW.stored_at := clock_timestamp();
RETURN NEW;
END
$$;
CREATE OR REPLACE FUNCTION sandbox_settings_revisions_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NEW.source = 'console' AND NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND removed_at IS NULL) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW011';
END IF;
IF NEW.prev_id IS DISTINCT FROM (SELECT max(id) FROM sandbox_settings_revisions) THEN
RAISE EXCEPTION 'the revision does not replace the latest revision' USING ERRCODE = 'UW011';
END IF;
NEW.created_at := clock_timestamp(); -- the writer cannot date its own revision
RETURN NEW;
END
$$;

-- The decision records the account's role; a second account no longer changes the word.
CREATE OR REPLACE FUNCTION owner_decisions_role() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
    NEW.role := (SELECT role FROM accounts WHERE id = NEW.account_id);
    RETURN NEW;
END
$$;
-- +goose StatementEnd
ALTER TABLE owner_decisions DROP CONSTRAINT owner_decisions_role_check,
    ADD CONSTRAINT owner_decisions_role_check CHECK (role IN ('single-account-owner', 'owner', 'admin'));

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP TABLE account_links;
DROP TRIGGER bearer_tokens_made ON bearer_tokens;
DROP FUNCTION bearer_tokens_made();
DROP TRIGGER accounts_void_links ON accounts;
DROP TRIGGER accounts_bind ON accounts;
DROP FUNCTION account_links_bind(), account_links_marks(), accounts_void_links(), accounts_bind();
ALTER TABLE accounts DROP COLUMN role, DROP COLUMN email, DROP COLUMN email_verified_at, DROP COLUMN removed_at,
    DROP COLUMN removed_by, DROP COLUMN password_set_at, DROP COLUMN credential_version;
