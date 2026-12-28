-- +goose Up
-- The landing outcome ("Landing outcome"; one row per landing). One immutable terminal result per
-- approved decision: "landed" (the target ref is at the decision's final commit, written by the
-- landing or, with already_there, found there) or "refused" (the target was anywhere else, or the
-- expected-old update failed). Appended by the engine's landing service through one port as
-- uw_ledger, bound at the insert to the decision, dated by the server; never updated, deleted or
-- truncated. No lock of its own: UNIQUE(decision_id) is the one-result guarantee, and landing
-- requests are already serialized by the existing engine exclusion.
CREATE TABLE landing_results (
    decision_id   uuid NOT NULL, -- bound by landing_results_bind, not by a foreign key (below)
    final_commit  text NOT NULL,
    expected_old  text NOT NULL,
    outcome       text NOT NULL CHECK (outcome IN ('landed', 'refused')),
    already_there boolean NOT NULL DEFAULT false,
    observed      text NOT NULL CHECK (observed ~ '^[0-9a-f]{40}$' OR (outcome = 'refused' AND observed = '')),
    reason        text NOT NULL DEFAULT '' CHECK (octet_length(reason) <= 4096),
    settled_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT landing_results_one_per_decision UNIQUE (decision_id),
    CONSTRAINT landing_results_landed_at_the_final_commit
        CHECK (outcome <> 'landed' OR (observed = final_commit AND reason = '')),
    -- A refused result may observe the final commit: another actor moved the target from the
    -- expected old commit to it before the expected-old update, a known CAS failure.
    CONSTRAINT landing_results_refused_says_why
        CHECK (outcome <> 'refused' OR (reason <> '' AND NOT already_there))
);

CREATE TRIGGER landing_results_immutable BEFORE UPDATE OR DELETE ON landing_results
    FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER landing_results_no_truncate BEFORE TRUNCATE ON landing_results
    FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- The result binds to an approved decision, at that decision's final commit and expected old
-- commit. The trigger, not a foreign key, refuses an unknown decision: a foreign key to
-- owner_decisions would change how a TRUNCATE of that table is refused (0A000 before its own
-- no-truncate trigger's UW001), and the decision table stays exactly as it is.
-- +goose StatementBegin
CREATE FUNCTION landing_results_bind() RETURNS trigger LANGUAGE plpgsql
    SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
    d owner_decisions%ROWTYPE;
BEGIN
    SELECT * INTO d FROM owner_decisions WHERE id = NEW.decision_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'decision % does not exist', NEW.decision_id USING ERRCODE = 'UW007';
    END IF;
    IF d.action <> 'approve' THEN
        RAISE EXCEPTION 'decision % is a %: nothing lands', NEW.decision_id, d.action USING ERRCODE = 'UW007';
    END IF;
    IF NEW.final_commit IS DISTINCT FROM d.final_commit THEN
        RAISE EXCEPTION 'the commit is not the approved commit of decision %', NEW.decision_id USING ERRCODE = 'UW007';
    END IF;
    IF NEW.expected_old IS DISTINCT FROM d.expected_old THEN
        RAISE EXCEPTION 'the expected old commit is not the one of decision %', NEW.decision_id USING ERRCODE = 'UW007';
    END IF;
    NEW.settled_at := clock_timestamp(); -- the writer cannot date its own result
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER landing_results_bind BEFORE INSERT ON landing_results
    FOR EACH ROW EXECUTE FUNCTION landing_results_bind();

-- Settled read: the table holds only terminal rows, so every row is settled.
CREATE VIEW settled_landings AS
    SELECT decision_id, final_commit, expected_old, outcome, already_there, observed, reason, settled_at
    FROM landing_results;

REVOKE ALL ON landing_results, settled_landings FROM PUBLIC;
REVOKE ALL ON FUNCTION landing_results_bind() FROM PUBLIC;

-- uw_ledger: INSERT on the new append-only table and nothing else (no new login).
GRANT INSERT ON landing_results TO uw_ledger;
-- uw_reader: the settled view only.
GRANT SELECT ON settled_landings TO uw_reader;
