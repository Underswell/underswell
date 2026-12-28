-- +goose Up
-- A model's name can hold a slash, as OpenCode's names do (provider/model). 012's function with that one
-- character more; its grants stay.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION model_assignment_canonical(doc jsonb) RETURNS text LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
n bigint;
keys bigint;
ok boolean;
canonical text;
BEGIN
IF jsonb_typeof(doc) IS DISTINCT FROM 'array' THEN
RETURN NULL;
END IF;
IF jsonb_array_length(doc) = 0 OR EXISTS (SELECT 1 FROM jsonb_array_elements(doc) e WHERE jsonb_typeof(e) <> 'object') THEN
RETURN NULL;
END IF;
SELECT count(*), count(DISTINCT (product, role)),
coalesce(bool_and(coalesce(runtime ~ '^[a-z0-9][a-z0-9.-]{0,63}$' AND product ~ '^[a-z0-9][a-z0-9.-]{0,63}$'
AND role ~ '^[a-z0-9][a-z0-9.-]{0,63}$' AND model ~ '^[a-z0-9][a-z0-9./-]{0,63}$' AND effort ~ '^[a-z]{0,16}$', false)), false),
'[' || string_agg(format('{"effort":"%s","model":"%s","product":"%s","role":"%s","runtime":"%s"}', effort, model, product, role, runtime),
',' ORDER BY product COLLATE "C", role COLLATE "C") || ']'
INTO n, keys, ok, canonical
FROM jsonb_to_recordset(doc) AS x (runtime text, product text, role text, model text, effort text);
IF NOT ok OR n <> keys THEN
RETURN NULL;
END IF;
IF doc <> canonical::jsonb THEN
RETURN NULL;
END IF;
RETURN canonical;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- The function stays: it takes all that 012's took. A release's way back is the dump's restore (012).
SELECT 1;
