-- +goose Up
-- TOTP is optional per account; every existing row keeps it on. The sealed secret stays NOT
-- NULL, and uw_auth still cannot rewrite it.
ALTER TABLE accounts ADD COLUMN totp_enabled boolean NOT NULL DEFAULT true;
GRANT INSERT (totp_enabled), UPDATE (totp_enabled) ON accounts TO uw_auth;
-- Console sessions, 24 hours idle and 7 days at most (OR REPLACE keeps the grants of 002).
CREATE OR REPLACE FUNCTION session_live(created timestamptz, last_activity timestamptz, at timestamptz)
    RETURNS boolean LANGUAGE sql STABLE
    RETURN at < last_activity + interval '24 hours' AND at < created + interval '7 days';

-- +goose Down
-- The release way back restores the backup. This Down restores 002.
CREATE OR REPLACE FUNCTION session_live(created timestamptz, last_activity timestamptz, at timestamptz)
    RETURNS boolean LANGUAGE sql STABLE
    RETURN at < last_activity + interval '30 minutes' AND at < created + interval '8 hours';
-- Dropping the column makes the second factor required again for every account.
REVOKE INSERT (totp_enabled), UPDATE (totp_enabled) ON accounts FROM uw_auth;
ALTER TABLE accounts DROP COLUMN totp_enabled;
