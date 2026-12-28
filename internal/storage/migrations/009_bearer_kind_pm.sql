-- +goose Up
-- A second fixed bearer kind, pm, the PM's limited token. The one CHECK on kind (002_auth.sql,
-- named by PostgreSQL's default rule) is replaced under its own name; the 8-hour CHECK is
-- unchanged.
ALTER TABLE bearer_tokens
    DROP CONSTRAINT bearer_tokens_kind_check,
    ADD CONSTRAINT bearer_tokens_kind_check CHECK (kind IN ('cli', 'pm'));

-- +goose Down
-- Never run by a release's way back; it fails while a pm row exists.
ALTER TABLE bearer_tokens
    DROP CONSTRAINT bearer_tokens_kind_check,
    ADD CONSTRAINT bearer_tokens_kind_check CHECK (kind = 'cli');
