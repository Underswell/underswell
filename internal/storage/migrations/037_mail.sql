-- +goose Up
-- Mail (users design v3, sections 4D and 7): how Underswell sends mail, one row and not a history, so that an old
-- secret does not stay behind; who changed it is in acts. fields holds nothing secret; secret_sealed is sealed under the
-- key the database never sees and bound to the revision. pair_sealed and pair_cert are a new key pair not yet in use.
-- Runs as uw_owner with search_path = uw.

CREATE TABLE mail_settings (
    one boolean PRIMARY KEY DEFAULT true CONSTRAINT mail_settings_one CHECK (one),
    kind text CONSTRAINT mail_settings_kind CHECK (kind ~ '^[a-z][a-z-]{0,31}$'),
    fields jsonb NOT NULL DEFAULT '{}' CONSTRAINT mail_settings_fields CHECK (jsonb_typeof(fields) = 'object'),
    secret_sealed bytea,
    from_address text CONSTRAINT mail_settings_from CHECK (char_length(from_address) <= 254),
    revision integer NOT NULL CONSTRAINT mail_settings_revision CHECK (revision >= 1),
    changed_by uuid NOT NULL REFERENCES accounts (id),
    changed_at timestamptz NOT NULL,
    pair_sealed bytea,
    pair_cert bytea,
    CONSTRAINT mail_settings_pair_whole CHECK ((pair_sealed IS NULL) = (pair_cert IS NULL)),
    CONSTRAINT mail_settings_whole CHECK ((kind IS NULL) = (from_address IS NULL)),
    CONSTRAINT mail_settings_secret_has_kind CHECK (kind IS NOT NULL OR secret_sealed IS NULL)
);

-- The database counts the revision and writes the time. Every save moves the revision, one that changes nothing too;
-- only a new pair alone leaves it, which the secret in use is bound to, and leaves the time of the last change too.
-- +goose StatementBegin
CREATE FUNCTION mail_settings_bind() RETURNS trigger LANGUAGE plpgsql
    SET search_path = uw, pg_temp AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.revision := 1;
    ELSIF (NEW.pair_sealed, NEW.pair_cert) IS DISTINCT FROM (OLD.pair_sealed, OLD.pair_cert)
            AND (NEW.kind, NEW.fields, NEW.secret_sealed, NEW.from_address)
            IS NOT DISTINCT FROM (OLD.kind, OLD.fields, OLD.secret_sealed, OLD.from_address) THEN
        NEW.revision := OLD.revision;
        NEW.changed_at := OLD.changed_at;
        RETURN NEW;
    ELSE
        NEW.revision := OLD.revision + 1;
    END IF;
    NEW.changed_at := clock_timestamp();
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER mail_settings_bind BEFORE INSERT OR UPDATE ON mail_settings
    FOR EACH ROW EXECUTE FUNCTION mail_settings_bind();

REVOKE ALL ON mail_settings FROM PUBLIC;
REVOKE ALL ON FUNCTION mail_settings_bind() FROM PUBLIC;
GRANT SELECT ON mail_settings TO uw_auth;
GRANT INSERT (kind, fields, secret_sealed, from_address, changed_by, pair_sealed, pair_cert),
    UPDATE (kind, fields, secret_sealed, from_address, changed_by, pair_sealed, pair_cert) ON mail_settings TO uw_auth;

-- A mail of a link is claimed before it is sent, and what was claimed is never sent again.
ALTER TABLE account_links ADD COLUMN mail_claimed_at timestamptz;
GRANT UPDATE (mail_claimed_at) ON account_links TO uw_auth;

-- What is asked often of records that only grow: the last trial of a setting, the links that wait to be mailed, and the
-- links asked from the sign-in page, of one account and of the last hour.
CREATE INDEX act_results_of_thing ON act_results (thing_id, id DESC);
CREATE INDEX account_links_waiting ON account_links ((coalesce(mail_claimed_at, made_at))) WHERE mail_state = 'waiting';
CREATE INDEX account_links_open_of ON account_links (account_id, made_at) WHERE made_via = 'open';
CREATE INDEX account_links_open_at ON account_links (made_at) WHERE made_via = 'open';
