-- +goose Up
-- Dynamic sandbox slice 2, plan UT1 (design addendum 3.4): the image trust settings, one per registry host, off by
-- default, changed only by the first account, with an audit row per change.
CREATE TABLE image_trust (
id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
host text NOT NULL CHECK (host ~ '^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:[0-9]{1,5})?$'),
level text NOT NULL CHECK (level IN ('untrusted-publisher', 'insecure-transport')),
reason text NOT NULL DEFAULT '' CHECK (octet_length(reason) <= 500 AND reason !~ '[[:cntrl:]]'),
revision bigint NOT NULL DEFAULT 1,
changed_by uuid NOT NULL REFERENCES accounts (id),
changed_via text NOT NULL CHECK (changed_via IN ('session', 'host')),
set_at timestamptz NOT NULL DEFAULT clock_timestamp(),
created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
removed_at timestamptz
);
CREATE UNIQUE INDEX image_trust_one_host ON image_trust (host) WHERE removed_at IS NULL;
REVOKE ALL ON image_trust FROM PUBLIC;
GRANT SELECT ON image_trust TO uw_auth, uw_engine, uw_reader;
GRANT INSERT (host, level, reason, changed_by, changed_via) ON image_trust TO uw_auth;
GRANT UPDATE (level, reason, changed_by, changed_via, removed_at) ON image_trust TO uw_auth;
-- The audit: one row per change, written by the database itself (image_trust_audit below): the action, the old and
-- the new level, who and when; never the reason.
CREATE TABLE image_trust_changes (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
trust_id uuid NOT NULL REFERENCES image_trust (id),
host text NOT NULL,
revision bigint NOT NULL,
action text NOT NULL CHECK (action IN ('trust', 'change', 'untrust')),
old_level text CHECK (old_level IN ('untrusted-publisher', 'insecure-transport')),
new_level text CHECK (new_level IN ('untrusted-publisher', 'insecure-transport')),
account_id uuid NOT NULL REFERENCES accounts (id),
via text NOT NULL CHECK (via IN ('session', 'host')),
changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT image_trust_changes_one_per_revision UNIQUE (trust_id, revision),
CONSTRAINT image_trust_changes_levels CHECK ((action = 'trust') = (old_level IS NULL) AND (action = 'untrust') = (new_level IS NULL))
);
REVOKE ALL ON image_trust_changes FROM PUBLIC;
GRANT SELECT ON image_trust_changes TO uw_auth, uw_reader;
-- The bind (as package_sources_bind, 020): only the first account changes a setting (UW010); the database numbers
-- the revisions and stamps set_at; a removed setting is frozen; the id, the host and the creation never change; a
-- change changes something.
-- +goose StatementBegin
CREATE FUNCTION image_trust_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.changed_by AND is_first) THEN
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
-- +goose StatementEnd
CREATE TRIGGER image_trust_bind BEFORE INSERT OR UPDATE ON image_trust
FOR EACH ROW EXECUTE FUNCTION image_trust_bind();
REVOKE ALL ON FUNCTION image_trust_bind() FROM PUBLIC;
-- The audit trigger writes the change row: trust, change or untrust, with the old and the new level.
-- +goose StatementBegin
CREATE FUNCTION image_trust_audit() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
INSERT INTO image_trust_changes (trust_id, host, revision, action, old_level, new_level, account_id, via)
VALUES (NEW.id, NEW.host, NEW.revision,
CASE WHEN TG_OP = 'INSERT' THEN 'trust' WHEN NEW.removed_at IS NOT NULL THEN 'untrust' ELSE 'change' END,
CASE WHEN TG_OP = 'UPDATE' THEN OLD.level END, CASE WHEN NEW.removed_at IS NULL THEN NEW.level END,
NEW.changed_by, NEW.changed_via);
RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER image_trust_audit AFTER INSERT OR UPDATE ON image_trust
FOR EACH ROW EXECUTE FUNCTION image_trust_audit();
REVOKE ALL ON FUNCTION image_trust_audit() FROM PUBLIC;
-- Rows are never deleted; audit rows never change.
CREATE TRIGGER image_trust_no_delete BEFORE DELETE ON image_trust
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER image_trust_no_truncate BEFORE TRUNCATE ON image_trust
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER image_trust_changes_immutable BEFORE UPDATE OR DELETE ON image_trust_changes
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER image_trust_changes_no_truncate BEFORE TRUNCATE ON image_trust_changes
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- +goose Down
-- The release way back restores the backup. This Down drops what the Up created.
DROP TABLE image_trust_changes;
DROP TABLE image_trust;
DROP FUNCTION image_trust_audit();
DROP FUNCTION image_trust_bind();
