-- +goose Up
-- The Planner switch (parts 1 to8): the Planner switch, one append-only flips table per project. No
-- row means OFF. Only uw_ledger inserts, bound by the trigger (UW010); two flips that replace the
-- same flip get 23505 on prev_id, with no lock.
CREATE TABLE planner_switch_flips (
id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
prev_id bigint REFERENCES planner_switch_flips (id),
project text NOT NULL CHECK (project <> ''),
state text NOT NULL CHECK (state IN ('on', 'off')),
account_id uuid NOT NULL REFERENCES accounts (id),
reason text NOT NULL CHECK (octet_length(reason) BETWEEN 1 AND 512),
flipped_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT planner_switch_flips_one_successor UNIQUE (prev_id)
);
CREATE UNIQUE INDEX planner_switch_flips_one_first ON planner_switch_flips (project) WHERE prev_id IS NULL;
CREATE TRIGGER planner_switch_flips_immutable BEFORE UPDATE OR DELETE ON planner_switch_flips
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER planner_switch_flips_no_truncate BEFORE TRUNCATE ON planner_switch_flips
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();

-- Settled reads: every row is settled at insert. The current state is the latest flip per project.
CREATE VIEW settled_planner_switch_flips AS
SELECT id, prev_id, project, state, account_id, reason, flipped_at FROM planner_switch_flips;
CREATE VIEW planner_switch_current AS
SELECT DISTINCT ON (project) id, project, state, flipped_at FROM planner_switch_flips ORDER BY project, id DESC;

REVOKE ALL ON planner_switch_flips, settled_planner_switch_flips, planner_switch_current FROM PUBLIC;
GRANT INSERT ON planner_switch_flips TO uw_ledger;
GRANT SELECT ON settled_planner_switch_flips, planner_switch_current TO uw_reader;

-- +goose StatementBegin
CREATE FUNCTION planner_switch_flips_bind() RETURNS trigger LANGUAGE plpgsql
SECURITY DEFINER SET search_path = uw, pg_temp AS $$
DECLARE
last planner_switch_flips%ROWTYPE;
BEGIN
IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND is_first) THEN
RAISE EXCEPTION 'the account is not the owner account' USING ERRCODE = 'UW010';
END IF;
SELECT * INTO last FROM planner_switch_flips WHERE project = NEW.project ORDER BY id DESC LIMIT 1;
IF NEW.prev_id IS DISTINCT FROM last.id THEN
RAISE EXCEPTION 'the flip does not replace the latest flip of the project' USING ERRCODE = 'UW010';
END IF;
IF NEW.state = coalesce(last.state, 'off') THEN
RAISE EXCEPTION 'the switch is already %', NEW.state USING ERRCODE = 'UW010';
END IF;
NEW.flipped_at := clock_timestamp(); -- the writer cannot date its own flip
RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER planner_switch_flips_bind BEFORE INSERT ON planner_switch_flips
FOR EACH ROW EXECUTE FUNCTION planner_switch_flips_bind();
REVOKE ALL ON FUNCTION planner_switch_flips_bind() FROM PUBLIC;

-- The Planner sequencer's three append-only tables: one plans row per landed plan, one
-- plan_entry_tasks row per created entry try, one plan_outcomes row per ended plan. Only uw_engine
-- inserts. Two creates of one entry try get 23505 on plan_entry_tasks_one_per_try, with no lock.
CREATE TABLE plans (
id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
project text NOT NULL CHECK (project <> ''),
decision_id uuid NOT NULL REFERENCES owner_decisions (id),
final_commit text NOT NULL CHECK (final_commit ~ '^[0-9a-f]{40}$'),
review_digest text NOT NULL CHECK (review_digest ~ '^sha256:[0-9a-f]{64}$'),
plan_path text NOT NULL CHECK (plan_path ~ '^plans/[a-z0-9][a-z0-9-]{0,31}/$'),
entries integer NOT NULL CHECK (entries BETWEEN 0 AND 12),
registered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT plans_one_per_decision UNIQUE (decision_id)
);
CREATE TABLE plan_entry_tasks (
plan_id uuid NOT NULL REFERENCES plans (id),
entry text NOT NULL CHECK (entry ~ '^[A-Za-z0-9-]{1,32}$'),
try integer NOT NULL CHECK (try IN (1, 2)),
task_id uuid NOT NULL REFERENCES tasks (id),
created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT plan_entry_tasks_one_per_try UNIQUE (plan_id, entry, try),
CONSTRAINT plan_entry_tasks_one_per_task UNIQUE (task_id)
);
CREATE TABLE plan_outcomes (
plan_id uuid NOT NULL REFERENCES plans (id),
outcome text NOT NULL CHECK (outcome IN ('done', 'stopped')),
reason text NOT NULL CHECK (octet_length(reason) <= 4096 AND (outcome = 'done' OR reason <> '')),
settled_at timestamptz NOT NULL DEFAULT clock_timestamp(),
CONSTRAINT plan_outcomes_one_per_plan UNIQUE (plan_id)
);
CREATE TRIGGER plans_immutable BEFORE UPDATE OR DELETE ON plans
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER plans_no_truncate BEFORE TRUNCATE ON plans
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER plan_entry_tasks_immutable BEFORE UPDATE OR DELETE ON plan_entry_tasks
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER plan_entry_tasks_no_truncate BEFORE TRUNCATE ON plan_entry_tasks
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
CREATE TRIGGER plan_outcomes_immutable BEFORE UPDATE OR DELETE ON plan_outcomes
FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER plan_outcomes_no_truncate BEFORE TRUNCATE ON plan_outcomes
FOR EACH STATEMENT EXECUTE FUNCTION forbid_change();
REVOKE ALL ON plans, plan_entry_tasks, plan_outcomes FROM PUBLIC;
GRANT SELECT, INSERT ON plans, plan_entry_tasks, plan_outcomes TO uw_engine;
GRANT SELECT ON plans, plan_entry_tasks, plan_outcomes TO uw_reader;
GRANT SELECT ON planner_switch_current TO uw_engine;

-- +goose Down
-- Never run by a release's way back (010:5-6): production's way back is the dump's restore.
DROP TABLE plan_outcomes, plan_entry_tasks, plans;
DROP VIEW planner_switch_current, settled_planner_switch_flips;
DROP TABLE planner_switch_flips;
DROP FUNCTION planner_switch_flips_bind();
