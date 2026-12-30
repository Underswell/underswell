-- +goose Up
-- Bosun: the place of a task's new check, a row of its item, and the item of a name turn. Additive.
CREATE TABLE bosun_work_places (
item_id bigint PRIMARY KEY,
project text NOT NULL, volume text NOT NULL, branch text NOT NULL,
place text NOT NULL CHECK (octet_length(place) BETWEEN 4 AND 1024),
made_at timestamptz NOT NULL DEFAULT clock_timestamp(),
FOREIGN KEY (item_id, project, volume, branch) REFERENCES bosun_work (id, project, volume, branch));
CREATE TRIGGER bosun_work_places_immutable BEFORE UPDATE OR DELETE ON bosun_work_places
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER bosun_work_places_no_truncate BEFORE TRUNCATE ON bosun_work_places
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON bosun_work_places FROM PUBLIC;
GRANT INSERT (item_id, project, volume, branch, place) ON bosun_work_places TO uw_ledger;
ALTER TABLE bosun_turns ADD COLUMN item_id bigint,
ADD CHECK (item_id IS NULL OR stage = 'made' AND kind = 'name'),
ADD FOREIGN KEY (item_id, project, volume, branch) REFERENCES bosun_work (id, project, volume, branch);
GRANT INSERT (item_id) ON bosun_turns TO uw_ledger;
-- the insert of an item returns its number, for its place
GRANT SELECT (id) ON bosun_work TO uw_ledger;
CREATE OR REPLACE VIEW settled_bosun_turns AS SELECT * FROM bosun_turns;
CREATE OR REPLACE VIEW settled_bosun_work AS
SELECT w.id, w.project, w.volume, w.branch, w.message_id, w.ord, w.words, w.instruction,
f.task_id AS first_task, r.task_id AS retry_task, e.how, e.reason, p.place
FROM bosun_work w
LEFT JOIN bosun_work_tasks f ON f.item_id = w.id AND f.kind = 'first'
LEFT JOIN bosun_work_tasks r ON r.item_id = w.id AND r.kind = 'retry'
LEFT JOIN bosun_work_ends e ON e.item_id = w.id
LEFT JOIN bosun_work_places p ON p.item_id = w.id;

-- +goose Down
-- The release way back restores the backup.
SELECT 1;
