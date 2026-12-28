-- +goose Up
-- Auth state. Runs as uw_owner with search_path = uw. Only uw_auth reaches these tables, and
-- only with the privileges the auth code needs. Each concurrency invariant is a constraint
-- here or one atomic statement in internal/storage/auth.go.

-- One row per person. The password is an argon2id hash that carries its parameters; the TOTP
-- secret is sealed with AES-256-GCM, with the account id as additional data, by a key that never
-- reaches the database. totp_last_step is the last accepted TOTP step (replay guard).
CREATE TABLE accounts (
    id             uuid PRIMARY KEY,
    username       text NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9._-]{1,64}$'),
    password_hash  text NOT NULL CHECK (password_hash LIKE '$argon2id$%'),
    totp_sealed    bytea NOT NULL CHECK (octet_length(totp_sealed) > 0),
    totp_last_step bigint,
    is_first       boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now()
);
-- One single first account.
CREATE UNIQUE INDEX accounts_one_first ON accounts (is_first) WHERE is_first;

-- Browser sessions. Only the SHA-256 digest of the session token is stored; the CSRF token is
-- kept in clear. Both clocks are the database's.
CREATE TABLE sessions (
    token_digest     bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
    account_id       uuid NOT NULL REFERENCES accounts (id),
    csrf             text NOT NULL CHECK (csrf <> ''),
    created_at       timestamptz NOT NULL DEFAULT now(),
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    revoked_at       timestamptz,
    CHECK (last_activity_at >= created_at)
);

-- CLI bearer tokens: "<id>.<secret>", only the SHA-256 of the secret is stored, one
-- kind, at most 8 hours.
CREATE TABLE bearer_tokens (
    id            text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{16}$'),
    account_id    uuid NOT NULL REFERENCES accounts (id),
    secret_digest bytea NOT NULL CHECK (octet_length(secret_digest) = 32),
    kind          text NOT NULL CHECK (kind = 'cli'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,
    CHECK (expires_at > created_at AND expires_at <= created_at + interval '8 hours')
);

-- Sign-in limit windows, one row per account name and one per source address. attempts counts the
-- attempts of the window still held: a successful sign-in gives its slot back.
CREATE TABLE sign_in_limits (
    kind         text NOT NULL CHECK (kind IN ('account', 'source')),
    key          text NOT NULL CHECK (key <> ''),
    window_start timestamptz NOT NULL,
    attempts     integer NOT NULL CHECK (attempts >= 0),
    PRIMARY KEY (kind, key)
);

-- The session lifetimes: idle 30 minutes, absolute 8 hours. Exactly 30 minutes and exactly 8
-- hours are no longer live.
CREATE FUNCTION session_live(created timestamptz, last_activity timestamptz, at timestamptz)
    RETURNS boolean LANGUAGE sql STABLE
    RETURN at < last_activity + interval '30 minutes' AND at < created + interval '8 hours';

REVOKE ALL ON accounts, sessions, bearer_tokens, sign_in_limits FROM PUBLIC;
REVOKE ALL ON FUNCTION session_live(timestamptz, timestamptz, timestamptz) FROM PUBLIC;

GRANT SELECT ON accounts TO uw_auth;
GRANT INSERT (id, username, password_hash, totp_sealed, is_first) ON accounts TO uw_auth;
GRANT UPDATE (totp_last_step) ON accounts TO uw_auth;

GRANT SELECT ON sessions TO uw_auth;
GRANT INSERT (token_digest, account_id, csrf) ON sessions TO uw_auth;
GRANT UPDATE (last_activity_at, revoked_at) ON sessions TO uw_auth;

GRANT SELECT ON bearer_tokens TO uw_auth;
GRANT INSERT (id, account_id, secret_digest, kind, expires_at) ON bearer_tokens TO uw_auth;
GRANT UPDATE (revoked_at) ON bearer_tokens TO uw_auth;

GRANT SELECT, INSERT ON sign_in_limits TO uw_auth;
GRANT UPDATE (window_start, attempts) ON sign_in_limits TO uw_auth;

GRANT EXECUTE ON FUNCTION session_live(timestamptz, timestamptz, timestamptz) TO uw_auth;
