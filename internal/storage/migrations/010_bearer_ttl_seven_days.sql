-- +goose Up
-- At most 7 days (authstate.MaxBearerTTL); 002's CHECK, same name.
ALTER TABLE bearer_tokens DROP CONSTRAINT bearer_tokens_check, ADD CONSTRAINT bearer_tokens_check CHECK (expires_at > created_at AND expires_at <= created_at + interval '7 days');

-- +goose Down
-- Never run by a release's way back; it fails while a token lives more than 8 hours.
ALTER TABLE bearer_tokens DROP CONSTRAINT bearer_tokens_check, ADD CONSTRAINT bearer_tokens_check CHECK (expires_at > created_at AND expires_at <= created_at + interval '8 hours');
