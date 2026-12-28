-- +goose Up
-- Dynamic sandbox slice 2: package sources.
CREATE TABLE package_sources (
id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
name text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
kind text NOT NULL CHECK (kind IN ('maven', 'gradle-plugins', 'nuget', 'pypi', 'npm', 'cargo', 'go', 'image')),
url text NOT NULL CHECK (url ~ '^https://[][a-z0-9.:-]+(/[!-~]*)?$' AND octet_length(url) <= 2048),
mode text NOT NULL CHECK (mode IN ('mirror', 'additional', 'scoped')),
patterns text[] NOT NULL DEFAULT '{}',
projects text[] NOT NULL DEFAULT '{}',
ca text NOT NULL DEFAULT '' CHECK (octet_length(ca) <= 65536),
private_address boolean NOT NULL DEFAULT false,
ip_literal boolean NOT NULL DEFAULT false,
enabled boolean NOT NULL DEFAULT true,
revision bigint NOT NULL DEFAULT 1,
changed_by uuid NOT NULL REFERENCES accounts (id),
changed_via text NOT NULL CHECK (changed_via IN ('session', 'host')),
created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
removed_at timestamptz,
-- Of a credential only its kind and who set it when: the value is a file of the source-secrets volume, never a
-- column, and no hash of it is kept.
credential text NOT NULL DEFAULT 'none' CHECK (credential IN ('none', 'basic', 'token')),
credential_set_at timestamptz,
credential_set_by uuid REFERENCES accounts (id),
CONSTRAINT package_sources_credential_whole CHECK ((credential = 'none') = (credential_set_at IS NULL)
    AND (credential_set_at IS NULL) = (credential_set_by IS NULL))
);
CREATE UNIQUE INDEX package_sources_one_name ON package_sources (name) WHERE removed_at IS NULL;
REVOKE ALL ON package_sources FROM PUBLIC;
GRANT SELECT ON package_sources TO uw_auth, uw_engine, uw_reader;
GRANT INSERT (name, kind, url, mode, patterns, projects, ca, private_address, ip_literal, enabled, changed_by, changed_via) ON package_sources TO uw_auth;
GRANT UPDATE (name, kind, url, mode, patterns, projects, ca, private_address, ip_literal, enabled, credential, credential_set_at, credential_set_by, changed_by, changed_via, removed_at) ON package_sources TO uw_auth;
-- The audit: one row per change, written by the database itself (package_sources_audit below), with the names
-- of the changed fields and never a value.
CREATE TABLE package_source_changes (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
source_id uuid NOT NULL REFERENCES package_sources (id),
revision bigint NOT NULL,
action text NOT NULL CHECK (action IN ('add', 'set', 'credential', 'remove')),
fields text[] NOT NULL,
account_id uuid NOT NULL REFERENCES accounts (id),
via text NOT NULL CHECK (via IN ('session', 'host')),
changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT package_source_changes_one_per_revision UNIQUE (source_id, revision)
);
REVOKE ALL ON package_source_changes FROM PUBLIC;
GRANT SELECT ON package_source_changes TO uw_auth, uw_reader;
-- The bind (as the Planner switch's, 011): only the first account changes a source (UW010); the database numbers
-- the revisions; a removed source is frozen; the id and the creation never change; a change changes something.
-- +goose StatementBegin
CREATE FUNCTION package_sources_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.changed_by AND is_first) THEN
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
-- +goose StatementEnd
CREATE TRIGGER package_sources_bind BEFORE INSERT OR UPDATE ON package_sources
FOR EACH ROW EXECUTE FUNCTION package_sources_bind();
REVOKE ALL ON FUNCTION package_sources_bind() FROM PUBLIC;
-- The audit trigger writes the change row: the action and the changed field names, computed here.
-- +goose StatementBegin
CREATE FUNCTION package_sources_audit() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
f text[] := ARRAY['name', 'kind', 'url', 'mode', 'patterns', 'projects', 'ca', 'private_address', 'ip_literal', 'enabled'];
act text := 'add';
BEGIN
IF TG_OP = 'UPDATE' THEN
f := array_remove(ARRAY[
CASE WHEN NEW.name IS DISTINCT FROM OLD.name THEN 'name' END, CASE WHEN NEW.kind IS DISTINCT FROM OLD.kind THEN 'kind' END,
CASE WHEN NEW.url IS DISTINCT FROM OLD.url THEN 'url' END, CASE WHEN NEW.mode IS DISTINCT FROM OLD.mode THEN 'mode' END,
CASE WHEN NEW.patterns IS DISTINCT FROM OLD.patterns THEN 'patterns' END,
CASE WHEN NEW.projects IS DISTINCT FROM OLD.projects THEN 'projects' END, CASE WHEN NEW.ca IS DISTINCT FROM OLD.ca THEN 'ca' END,
CASE WHEN NEW.private_address IS DISTINCT FROM OLD.private_address THEN 'private_address' END,
CASE WHEN NEW.ip_literal IS DISTINCT FROM OLD.ip_literal THEN 'ip_literal' END,
CASE WHEN NEW.enabled IS DISTINCT FROM OLD.enabled THEN 'enabled' END,
CASE WHEN (NEW.credential, NEW.credential_set_at) IS DISTINCT FROM (OLD.credential, OLD.credential_set_at) THEN 'credential' END,
CASE WHEN NEW.removed_at IS DISTINCT FROM OLD.removed_at THEN 'removed' END], NULL);
IF cardinality(f) = 0 THEN
RAISE EXCEPTION 'the change changes nothing' USING ERRCODE = 'UW010';
END IF;
act := CASE WHEN NEW.removed_at IS NOT NULL THEN 'remove' WHEN f = ARRAY['credential'] THEN 'credential' ELSE 'set' END;
END IF;
INSERT INTO package_source_changes (source_id, revision, action, fields, account_id, via)
VALUES (NEW.id, NEW.revision, act, f, NEW.changed_by, NEW.changed_via);
RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER package_sources_audit AFTER INSERT OR UPDATE ON package_sources
FOR EACH ROW EXECUTE FUNCTION package_sources_audit();
REVOKE ALL ON FUNCTION package_sources_audit() FROM PUBLIC;
-- Rows are never deleted; audit rows never change.
CREATE TRIGGER package_sources_no_delete BEFORE DELETE ON package_sources
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER package_sources_no_truncate BEFORE TRUNCATE ON package_sources
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER package_source_changes_immutable BEFORE UPDATE OR DELETE ON package_source_changes
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER package_source_changes_no_truncate BEFORE TRUNCATE ON package_source_changes
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- +goose Down
-- The release way back restores the backup. This Down drops what the Up created.
DROP TABLE package_source_changes;
DROP TABLE package_sources;
DROP FUNCTION package_sources_audit();
DROP FUNCTION package_sources_bind();
