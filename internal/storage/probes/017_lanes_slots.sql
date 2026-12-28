-- Probe of 017's ledger CHECK: once per row, in an OFFSET 0 subquery.
-- per-row: octet_length(payload::text) <= 16777216
SELECT count(*)::bigint, count(*) FILTER (WHERE NOT ok)::bigint,
    floor(extract(epoch FROM clock_timestamp() - statement_timestamp()) * 1000)::bigint
FROM (SELECT octet_length(payload::text) <= 16777216 AS ok FROM ledger_entries OFFSET 0) AS each_row
