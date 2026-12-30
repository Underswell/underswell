-- +goose Up
-- Bosun: why a stopped attempt ended, written by the engine with the settlement. Empty is not known, which every
-- earlier attempt has. A release before this one inserts no cause and names no such column.
ALTER TABLE attempts ADD COLUMN cause text NOT NULL DEFAULT '' CHECK (cause IN ('', 'restart', 'timeout', 'network'));
CREATE OR REPLACE VIEW settled_attempts AS
    SELECT id, task_id, ordinal, model, status, reason, final_commit, usage,
           started_at, ended_at, ledger_count, last_sequence, settled_at, cause
    FROM attempts;

-- +goose Down
SELECT 1;
