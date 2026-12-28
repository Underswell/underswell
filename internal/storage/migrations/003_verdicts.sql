-- +goose Up
-- The verdict store of step 3. Runs as uw_owner with search_path = uw. Error code raised here:
--   UW005 the verdict does not bind to the settled evidence (evidence digest or snapshot digest)

-- One verdict per settled attempt, at revision 1, never changed.
CREATE TABLE verdicts (
    attempt_id      uuid PRIMARY KEY REFERENCES attempts (id),
    revision        integer NOT NULL DEFAULT 1 CHECK (revision = 1),
    evidence_digest text NOT NULL CHECK (evidence_digest ~ '^sha256:[0-9a-f]{64}$'),
    snapshot_digest text CHECK (snapshot_digest ~ '^sha256:[0-9a-f]{64}$'),
    product         text NOT NULL CHECK (product <> ''),
    step            text NOT NULL CHECK (step <> ''),
    outcome         text NOT NULL CHECK (outcome IN ('pass', 'fail', 'error')),
    gates           jsonb NOT NULL,
    rerun           jsonb,
    agree           boolean,
    reason          text NOT NULL DEFAULT '',
    judged_at       timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TRIGGER verdicts_immutable BEFORE UPDATE OR DELETE ON verdicts
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER verdicts_no_truncate BEFORE TRUNCATE ON verdicts
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- Binding to the evidence: the digest of the attempt's settled ledger is recomputed here, one line
-- "sequence \t kind \t subject \t revision \t digest \n" per entry in sequence order (the same
-- formula as storage.EvidenceDigest), and the snapshot digest must be the content digest of the
-- attempt's candidate-snapshot entry, or null when it has none (63f). An attempt that is not
-- settled is left to the foreign key.
-- +goose StatementBegin
CREATE FUNCTION verdicts_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    lines    text;
    computed text;
    content  text;
    entries  integer;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM attempts WHERE id = NEW.attempt_id) THEN
        RETURN NEW;
    END IF;
    SELECT COALESCE(string_agg(sequence || E'\t' || kind || E'\t' || subject || E'\t' || revision || E'\t' || digest || E'\n',
                               '' ORDER BY sequence), '')
        INTO lines FROM ledger_entries WHERE attempt_id = NEW.attempt_id;
    computed := 'sha256:' || encode(sha256(convert_to(lines, 'UTF8')), 'hex');
    IF NEW.evidence_digest IS DISTINCT FROM computed THEN
        RAISE EXCEPTION 'the evidence digest of the verdict for attempt % is not the digest of its settled evidence', NEW.attempt_id
            USING ERRCODE = 'UW005';
    END IF;
    SELECT count(*), max(payload->>'content_digest') INTO entries, content FROM ledger_entries
        WHERE attempt_id = NEW.attempt_id AND kind = 'candidate-snapshot';
    IF entries > 1 THEN
        RAISE EXCEPTION 'attempt % has % candidate-snapshot entries, not one', NEW.attempt_id, entries
            USING ERRCODE = 'UW005';
    ELSIF entries = 1 THEN
        IF NEW.snapshot_digest IS NULL OR NEW.snapshot_digest IS DISTINCT FROM content THEN
            RAISE EXCEPTION 'the snapshot digest of the verdict for attempt % is not the content digest of its candidate-snapshot entry', NEW.attempt_id
                USING ERRCODE = 'UW005';
        END IF;
    ELSIF NEW.snapshot_digest IS NOT NULL THEN
        RAISE EXCEPTION 'attempt % has no candidate-snapshot entry, so its verdict has no snapshot digest', NEW.attempt_id
            USING ERRCODE = 'UW005';
    END IF;
    NEW.judged_at := clock_timestamp(); -- the writer cannot date its own verdict
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER verdicts_bind BEFORE INSERT ON verdicts
    FOR EACH ROW EXECUTE FUNCTION verdicts_bind();

REVOKE ALL ON verdicts FROM PUBLIC;
REVOKE ALL ON FUNCTION verdicts_bind() FROM PUBLIC;

-- uw_ledger: INSERT on the append-only tables and nothing else.
GRANT INSERT ON verdicts TO uw_ledger;
