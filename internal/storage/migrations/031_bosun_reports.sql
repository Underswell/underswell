-- +goose Up
-- Bosun: the reports that Bosun's loop stores (answer 2026-12-28-1071). Rows are only added.
CREATE TABLE bosun_reports (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
project text NOT NULL CHECK (project <> ''), volume text NOT NULL CHECK (volume <> ''),
branch text NOT NULL CHECK (branch <> ''),
report jsonb NOT NULL CHECK (jsonb_typeof(report) = 'object' AND octet_length(report::text) <= 131072),
made_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE INDEX bosun_reports_of_place ON bosun_reports (project, volume, branch, id DESC);
CREATE VIEW settled_bosun_reports AS SELECT * FROM bosun_reports;
CREATE TRIGGER bosun_reports_immutable BEFORE UPDATE OR DELETE ON bosun_reports
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER bosun_reports_no_truncate BEFORE TRUNCATE ON bosun_reports
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON bosun_reports, settled_bosun_reports FROM PUBLIC;
GRANT SELECT (id) ON bosun_reports TO uw_ledger;
-- The number and the time are the database's: the writer gives only these.
GRANT INSERT (project, volume, branch, report) ON bosun_reports TO uw_ledger;
GRANT SELECT ON settled_bosun_reports TO uw_reader;

-- +goose Down
DROP VIEW settled_bosun_reports;
DROP TABLE bosun_reports;
