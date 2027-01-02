-- fathom-lang SQL kit, rows version 2, engine sqlite (provisional)
-- Joins are on (path, i). Answers are exact only when rows_identity_duplicates is empty.
DROP TABLE IF EXISTS rows_raw;
CREATE TABLE rows_raw (line TEXT NOT NULL);
-- Load with the sqlite3 shell (one row per line; 0x1F never occurs unescaped in JSON):
.mode ascii
.separator "\037" "\n"
.import 'rows.jsonl' rows_raw
.mode list
-- Or insert each line of the file as one row of rows_raw from a program.
CREATE VIEW rows_file AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.error') AS "error",
  json_extract(line, '$.dialect') AS "dialect",
  json_extract(line, '$.language') AS "language",
  json_extract(line, '$.skipped') AS "skipped",
  json_extract(line, '$.level') AS "level",
  json_extract(line, '$.incomplete') AS "reader_failed",
  json_extract(line, '$.has_result') AS "has_result"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'file';
CREATE VIEW rows_symbol AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.key') AS "key",
  json_extract(line, '$.name') AS "name",
  json_extract(line, '$.package') AS "package",
  json_extract(line, '$.kind') AS "kind",
  json_extract(line, '$.canonical') AS "canonical",
  NULLIF(json_extract(line, '$.line'), 0) AS "line",
  NULLIF(json_extract(line, '$.end_line'), 0) AS "end_line",
  json_extract(line, '$.signature') AS "signature",
  json_extract(line, '$.tier') AS "tier"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'symbol';
CREATE VIEW rows_reference AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.from') AS "from",
  json_extract(line, '$.to') AS "to",
  json_extract(line, '$.to_key') AS "to_key",
  json_extract(line, '$.edge') AS "edge",
  json_extract(line, '$.raw') AS "raw",
  json_extract(line, '$.strategy') AS "strategy",
  NULLIF(json_extract(line, '$.line'), 0) AS "line",
  json_extract(line, '$.to_i') AS "to_i",
  json_extract(line, '$.from_i') AS "from_i",
  json_extract(line, '$.to_key_reason') AS "to_key_reason"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'reference';
CREATE VIEW rows_unresolved AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.from') AS "from",
  json_extract(line, '$.edge') AS "edge",
  json_extract(line, '$.raw') AS "raw",
  json_extract(line, '$.reason') AS "reason",
  NULLIF(json_extract(line, '$.line'), 0) AS "line",
  json_extract(line, '$.from_i') AS "from_i"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'unresolved';
CREATE VIEW rows_fact AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.entity') AS "entity",
  json_extract(line, '$.key') AS "key",
  json_extract(line, '$.value') AS "value",
  NULLIF(json_extract(line, '$.line'), 0) AS "line",
  json_extract(line, '$.entity_i') AS "entity_i"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'fact';
CREATE VIEW rows_note AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.note') AS "note"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'note';
CREATE VIEW rows_site AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  json_extract(line, '$.reference_i') AS "reference_i",
  NULLIF(json_extract(line, '$.line'), 0) AS "line"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'site';
CREATE VIEW rows_syntax_error AS SELECT
  json_extract(line, '$.path') AS "path",
  json_extract(line, '$.i') AS "i",
  NULLIF(json_extract(line, '$.line'), 0) AS "line",
  NULLIF(json_extract(line, '$.column'), 0) AS "column",
  NULLIF(json_extract(line, '$.end_line'), 0) AS "end_line",
  json_extract(line, '$.kind') AS "kind",
  json_extract(line, '$.expected') AS "expected"
FROM (SELECT DISTINCT line FROM rows_raw) WHERE json_extract(line, '$.row') = 'syntax_error';
-- (path, row, i) carried by more than one distinct line; answers are exact only when this view is empty
CREATE VIEW rows_identity_duplicates AS
SELECT json_extract(line, '$.path') AS path, json_extract(line, '$.row') AS "row",
  CAST(json_extract(line, '$.i') AS BIGINT) AS i, count(*) AS copies
FROM (SELECT DISTINCT line FROM rows_raw)
WHERE json_extract(line, '$.row') <> 'header'
GROUP BY 1, 2, 3 HAVING count(*) > 1;
-- SCOPE lower_bound for answers whose scope is the whole export
CREATE VIEW rows_scope AS
SELECT CASE WHEN EXISTS (SELECT 1 FROM rows_file f WHERE (f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0)) THEN 1 ELSE 0 END AS lower_bound;
-- Q8 references whose target text equals a name (E7: a text match, not resolution); filter WHERE match = ?
CREATE VIEW q8_name_match AS
SELECT r.path, r.i AS reference_i, r.from_i, r."from" AS from_key, r."to" AS "match", r.edge, r.line,
  (SELECT lower_bound FROM rows_scope) AS lower_bound
FROM rows_reference r;
-- Q9 per symbol, same-file references whose to_i is the symbol, and their sites
CREATE VIEW q9_same_file_fan_in AS
WITH refs AS MATERIALIZED (SELECT path, i, to_i, "to" FROM rows_reference),
site_counts AS (
  SELECT path, reference_i, count(*) AS n FROM rows_site GROUP BY path, reference_i
), incoming AS (
  SELECT r.path, r.to_i, count(*) AS n, CAST(sum(coalesce(x.n, 0)) AS BIGINT) AS sites
  FROM refs r LEFT JOIN site_counts x ON x.path = r.path AND x.reference_i = r.i
  WHERE r.to_i IS NOT NULL GROUP BY r.path, r.to_i
), ambiguous AS MATERIALIZED (
  SELECT DISTINCT path, "to" AS target FROM refs WHERE to_i IS NULL
), stopped AS (SELECT DISTINCT path FROM rows_file f WHERE (f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0))
SELECT s.path, s.i, s.key, s.name, coalesce(a.n, 0) AS "references", coalesce(a.sites, 0) AS sites,
  CASE WHEN f.path IS NOT NULL OR k.path IS NOT NULL OR n.path IS NOT NULL THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s
LEFT JOIN incoming a ON a.path = s.path AND a.to_i = s.i
LEFT JOIN stopped f ON f.path = s.path
LEFT JOIN ambiguous k ON k.path = s.path AND k.target = s.key
LEFT JOIN ambiguous n ON n.path = s.path AND n.target = s.name;
-- Q10 per symbol, references it makes (from_i), bound to a same-file symbol and unbound apart
CREATE VIEW q10_same_file_fan_out AS
WITH refs AS MATERIALIZED (SELECT path, from_i, to_i, "from" FROM rows_reference),
outgoing AS (
  SELECT path, from_i, count(to_i) AS bound, count(*) - count(to_i) AS unbound
  FROM refs WHERE from_i IS NOT NULL GROUP BY path, from_i
), uncertain AS (
  SELECT path FROM rows_file f WHERE (f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0)
  UNION
  SELECT path FROM refs WHERE from_i IS NULL AND "from" <> ''
)
SELECT s.path, s.i, s.key, s.name, coalesce(a.bound, 0) AS bound, coalesce(a.unbound, 0) AS unbound,
  CASE WHEN u.path IS NOT NULL THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s
LEFT JOIN outgoing a ON a.path = s.path AND a.from_i = s.i
LEFT JOIN uncertain u ON u.path = s.path;
-- Q11 symbols by known span, largest first; unknown spans are counted per file in q11_unknown_span
CREATE VIEW q11_symbol_span AS
SELECT s.path, s.i, s.key, s.name, s.end_line - s.line + 1 AS span,
  CASE WHEN (SELECT lower_bound FROM rows_scope) = 1
    OR EXISTS (SELECT 1 FROM rows_symbol u WHERE u.line IS NULL OR u.end_line IS NULL OR u.end_line < u.line)
  THEN 1 ELSE 0 END AS lower_bound
FROM rows_symbol s WHERE s.line > 0 AND s.end_line >= s.line;
-- Q11u per file, symbols whose span is unknown
CREATE VIEW q11_unknown_span AS
SELECT u.path, count(*) AS unknown_span FROM rows_symbol u
WHERE u.line IS NULL OR u.end_line IS NULL OR u.end_line < u.line GROUP BY u.path;
-- Q12 unresolved references per reason
CREATE VIEW q12_unresolved_by_reason AS
SELECT u.reason, count(*) AS unresolved, (SELECT lower_bound FROM rows_scope) AS lower_bound
FROM rows_unresolved u GROUP BY u.reason;
-- Q13 files with a reader failure, a skip, no result, or unresolved references
CREATE VIEW q13_file_status AS
SELECT f.path, f.reader_failed, f.skipped, 1 - f.has_result AS unread,
  (SELECT count(*) FROM rows_unresolved u WHERE u.path = f.path) AS unresolved, 0 AS lower_bound
FROM rows_file f
WHERE f.reader_failed = 1 OR f.skipped <> '' OR f.has_result = 0
  OR EXISTS (SELECT 1 FROM rows_unresolved u WHERE u.path = f.path);
-- Q14 token-identical Go bodies of at least 50 normalized tokens. Judge whether to remove duplication.
CREATE VIEW q14_identical_go_bodies AS
WITH go_files AS MATERIALIZED (SELECT path FROM rows_file WHERE dialect = 'go'),
bodies AS (
  SELECT f.path, json_extract(line, '$.i') AS i, json_extract(line, '$.key') AS "key",
    json_extract(line, '$.body_fingerprint') AS body_fingerprint,
    CASE WHEN typeof(json_extract(line, '$.body_token_count')) = 'integer'
      AND json_type(line, '$.body_token_count') = 'integer'
      THEN json_extract(line, '$.body_token_count') END AS body_token_count
  FROM (SELECT DISTINCT line FROM rows_raw) r
  JOIN go_files f ON f.path = json_extract(line, '$.path')
  WHERE json_extract(line, '$.row') = 'symbol' AND json_extract(line, '$.body_fingerprint') <> ''
), grouped AS (
  SELECT *, count(*) OVER (PARTITION BY body_fingerprint, body_token_count) AS member_count
  FROM bodies WHERE body_token_count >= 50
)
SELECT path, i, "key", body_fingerprint, body_token_count, member_count,
  CASE WHEN (SELECT lower_bound FROM rows_scope) = 1
    OR EXISTS (SELECT 1 FROM bodies WHERE body_token_count IS NULL OR body_token_count <= 0)
  THEN 1 ELSE 0 END AS lower_bound
FROM grouped
WHERE member_count >= 2 AND NOT EXISTS (SELECT 1 FROM rows_identity_duplicates);
