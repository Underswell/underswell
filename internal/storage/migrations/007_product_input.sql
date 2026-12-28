-- +goose Up
-- The task's product input, the bytes a product takes with the task. The core stores and returns
-- them and reads nothing in them. Nullable: a task without input stores NULL, never empty bytes. At
-- most storage.MaxProductInput (16 KiB). Written in the task's creating statement and never updated:
-- tasks_immutable (001) refuses any UPDATE, and uw_engine's UPDATE grant covers only id.
ALTER TABLE tasks
    ADD COLUMN product_input bytea CHECK (octet_length(product_input) BETWEEN 1 AND 16384);
