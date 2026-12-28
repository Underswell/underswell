-- +goose Up
-- A third fixed bearer kind, agent, with exactly the pm scopes. The one CHECK on kind is replaced
-- under its own name, as in 009; the lifetime CHECK of 010 is unchanged.
ALTER TABLE bearer_tokens
    DROP CONSTRAINT bearer_tokens_kind_check,
    ADD CONSTRAINT bearer_tokens_kind_check CHECK (kind IN ('cli', 'pm', 'agent'));

-- +goose Down
-- Never run by a release's way back (195: the way back restores the backup); it fails while an
-- agent row exists.
ALTER TABLE bearer_tokens
    DROP CONSTRAINT bearer_tokens_kind_check,
    ADD CONSTRAINT bearer_tokens_kind_check CHECK (kind IN ('cli', 'pm'));
